// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package s3

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRecordingBucket returns a bucket on a fake S3 server, and a function that returns the requests that create objects
func newRecordingBucket(t *testing.T) (*Bucket, func() []*http.Request) {
	var mu sync.Mutex
	var requests []*http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if !r.URL.Query().Has("uploadId") {
			mu.Lock()
			requests = append(requests, r)
			mu.Unlock()
		}
		w.Header().Set("ETag", `"etag"`)
		switch {
		case r.Header.Get("X-Amz-Copy-Source") != "":
			_, _ = fmt.Fprint(w, `<CopyObjectResult><ETag>"etag"</ETag></CopyObjectResult>`)
		case r.URL.Query().Has("uploads"):
			_, _ = fmt.Fprint(w, `<InitiateMultipartUploadResult><UploadId>id</UploadId></InitiateMultipartUploadResult>`)
		case r.Method == http.MethodPost:
			_, _ = fmt.Fprint(w, `<CompleteMultipartUploadResult><Bucket>bucket</Bucket><Key>key</Key><ETag>"etag"</ETag></CompleteMultipartUploadResult>`)
		}
	}))
	t.Cleanup(server.Close)

	client, err := minio.New(strings.TrimPrefix(server.URL, "http://"), &minio.Options{
		Creds: credentials.NewStaticV4("access", "secret", ""), Region: "us-east-1",
	})
	require.NoError(t, err)
	c := &Client{minioClient: client, connected: true, config: NewConfig(), timeout: time.Minute, uploadTimeout: time.Minute}
	return &Bucket{Client: c, bucketName: "bucket"}, func() []*http.Request {
		mu.Lock()
		defer mu.Unlock()
		return requests
	}
}

func TestUploadAndCopyOptions(t *testing.T) {
	ctx := context.Background()
	enabled, disabled := true, false
	data := bytes.Repeat([]byte("a"), 11<<20)

	operations := map[string]func(b *Bucket, opts ObjectOptions) error{
		"put": func(b *Bucket, opts ObjectOptions) error {
			return b.PutObject(ctx, "key", strings.NewReader("data"), 4, opts)
		},
		"multipart": func(b *Bucket, opts ObjectOptions) error {
			return b.PutObjectStream(ctx, "key", bytes.NewReader(data), opts)
		},
		"copy": func(b *Bucket, opts ObjectOptions) error {
			return b.CopyObject(ctx, "source", "bucket", "key", opts)
		},
	}
	for name, run := range operations {
		t.Run(name, func(t *testing.T) {
			for _, tt := range []struct {
				opts           ObjectOptions
				bucketKey, sse string
			}{
				{ObjectOptions{ServerSideEncryption: SSEAlgorithmKMS, SSEKMSKeyId: "id", BucketKeyEnabled: &enabled}, "true", "aws:kms"},
				{ObjectOptions{ServerSideEncryption: SSEAlgorithmKMS, SSEKMSKeyId: "id", BucketKeyEnabled: &disabled}, "false", "aws:kms"},
				{ObjectOptions{BucketKeyEnabled: &enabled}, "true", ""}, // encrypted by the default of the bucket
				{ObjectOptions{ServerSideEncryption: SSEAlgorithmAES256}, "", "AES256"},
			} {
				bucket, requests := newRecordingBucket(t)
				require.NoError(t, run(bucket, tt.opts))
				require.Len(t, requests(), 1)
				header := requests()[0].Header
				assert.Equal(t, tt.bucketKey, header.Get("X-Amz-Server-Side-Encryption-Bucket-Key-Enabled"))
				assert.Equal(t, tt.sse, header.Get("X-Amz-Server-Side-Encryption"))
			}

			tooMany := map[string]string{}
			for i := range 11 {
				tooMany[fmt.Sprint(i)] = "v"
			}
			for _, tags := range []map[string]string{{"k": "a&b"}, {"": "v"}, {"k": strings.Repeat("a", 257)}, tooMany} {
				bucket, requests := newRecordingBucket(t)
				assert.ErrorIs(t, run(bucket, ObjectOptions{Tags: tags}), ErrInvalidTags)
				assert.Empty(t, requests(), "nothing must be written")
			}

			reserved := []string{
				"x-amz-acl", "X-Amz-Grant-Read", "Content-Type", "x-amz-storage-class", "X-Amz-Server-Side-Encryption",
				"x-amz-object-lock-mode", "x-amz-website-redirect-location", "x-amz-checksum-crc32", "x-minio-a",
			}
			if name == "copy" {
				reserved = append(reserved, "x-amz-meta-x-amz-acl", "X-AMZ-META-Content-Type") // minio-go removes the prefix
			}
			for _, metadata := range reserved {
				bucket, requests := newRecordingBucket(t)
				err := run(bucket, ObjectOptions{Metadata: map[string]string{metadata: "a"}})
				assert.ErrorIs(t, err, ErrInvalidMetadata, metadata)
				assert.Empty(t, requests(), "nothing must be written: %s", metadata)
			}
			for _, metadata := range []string{"owner", "x-amz-meta-owner", "X-Amz-Meta-Owner"} {
				bucket, requests := newRecordingBucket(t)
				require.NoError(t, run(bucket, ObjectOptions{ContentType: "text/plain", Metadata: map[string]string{metadata: "a"}}))
				assert.Equal(t, "a", requests()[0].Header.Get("X-Amz-Meta-Owner"), metadata)
				assert.Equal(t, "text/plain", requests()[0].Header.Get("Content-Type"))
			}

			bucket, requests := newRecordingBucket(t)
			require.NoError(t, run(bucket, ObjectOptions{Tags: map[string]string{"k": "v"}}))
			assert.Equal(t, "k=v", requests()[0].Header.Get("X-Amz-Tagging"))
		})
	}
}

func TestCopyHeaderOptions(t *testing.T) {
	copyHeader := func(opts ObjectOptions) http.Header {
		bucket, requests := newRecordingBucket(t)
		require.NoError(t, bucket.CopyObject(context.Background(), "source", "bucket", "key", opts))
		require.Len(t, requests(), 1)
		return requests()[0].Header
	}

	for name, opts := range map[string]ObjectOptions{
		"Content-Type":        {ContentType: "value"},
		"Cache-Control":       {CacheControl: "value"},
		"Content-Disposition": {ContentDisposition: "value"},
		"Content-Encoding":    {ContentEncoding: "value"},
		"Content-Language":    {ContentLanguage: "value"},
	} {
		header := copyHeader(opts)
		assert.Equal(t, "value", header.Get(name))
		assert.Equal(t, "REPLACE", header.Get("X-Amz-Metadata-Directive"), name) // ignored by S3 without it
	}

	enabled := true
	header := copyHeader(ObjectOptions{StorageClass: "STANDARD_IA", ServerSideEncryption: SSEAlgorithmKMS, SSEKMSKeyId: "id", BucketKeyEnabled: &enabled})
	assert.Equal(t, "STANDARD_IA", header.Get("X-Amz-Storage-Class"))
	assert.Equal(t, "aws:kms", header.Get("X-Amz-Server-Side-Encryption"))
	assert.Equal(t, "true", header.Get("X-Amz-Server-Side-Encryption-Bucket-Key-Enabled"))
	assert.Empty(t, header.Get("X-Amz-Metadata-Directive"), "the metadata of the source must be kept")
}

func TestIntegrationCopyHeaderOptions(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}
	ctx := context.Background()
	container, cleanup := setupMinIOContainer(ctx, t)
	defer cleanup()
	client := createTestClientWithContainer(t, container)
	defer func() { _ = client.Close() }()
	name := generateTestBucketName()
	bucket, err := client.Bucket(name)
	require.NoError(t, err)
	require.NoError(t, bucket.Create(ctx))
	require.NoError(t, bucket.PutObject(ctx, "source", strings.NewReader("data"), 4,
		ObjectOptions{ContentType: "text/plain", Metadata: map[string]string{"owner": "alice"}}))

	require.NoError(t, bucket.CopyObject(ctx, "source", name, "class", ObjectOptions{StorageClass: "REDUCED_REDUNDANCY"}))
	info, err := client.minioClient.StatObject(ctx, name, "class", minio.StatObjectOptions{})
	require.NoError(t, err)
	assert.Equal(t, "REDUCED_REDUNDANCY", info.Metadata.Get("X-Amz-Storage-Class"))
	assert.Equal(t, "text/plain", info.ContentType)
	assert.Equal(t, "alice", info.UserMetadata["Owner"])

	require.NoError(t, bucket.CopyObject(ctx, "source", name, "headers", ObjectOptions{ContentType: "text/html",
		CacheControl: "no-store", ContentDisposition: "attachment", ContentLanguage: "pt", ContentEncoding: "br"}))
	info, err = client.minioClient.StatObject(ctx, name, "headers", minio.StatObjectOptions{})
	require.NoError(t, err)
	assert.Equal(t, "text/html", info.ContentType)
	assert.Equal(t, "no-store", info.Metadata.Get("Cache-Control"))
	assert.Equal(t, "attachment", info.Metadata.Get("Content-Disposition"))
	assert.Equal(t, "pt", info.Metadata.Get("Content-Language"))
	assert.Equal(t, "br", info.Metadata.Get("Content-Encoding"))
	assert.Empty(t, info.UserMetadata, "replaced")
}
