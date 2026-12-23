// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package s3

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPresignHeaders(t *testing.T) {
	headers, err := presignHeaders(minio.PutObjectOptions{
		UserMetadata: map[string]string{"owner": "alice", "x-amz-meta-team": "a"},
		UserTags:     map[string]string{"k": "v"},
	})
	require.NoError(t, err)
	assert.Equal(t, http.Header{
		"X-Amz-Meta-Owner": {"alice"},
		"X-Amz-Meta-Team":  {"a"},
		"X-Amz-Tagging":    {"k=v"},
	}, headers)

	for name, opts := range map[string]minio.PutObjectOptions{
		"lock mode":      {Mode: "invalid"},
		"legal hold":     {LegalHold: "invalid"},
		"tags":           {UserTags: map[string]string{"k": strings.Repeat("a", 300)}},
		"content type":   {ContentType: "text/plain", UserMetadata: map[string]string{"content-type": "text/html"}},
		"encryption":     {UserMetadata: map[string]string{"X-Amz-Server-Side-Encryption": "aws:kms"}},
		"object lock":    {UserMetadata: map[string]string{"x-amz-object-lock-mode": "GOVERNANCE"}},
		"storage class":  {UserMetadata: map[string]string{"x-amz-storage-class": "GLACIER"}},
		"metadata value": {UserMetadata: map[string]string{"owner": "a\nb"}},
	} {
		_, err := presignHeaders(opts)
		assert.ErrorIs(t, err, ErrInvalidPresignOptions, name)
	}
}

func TestPresignPutObjectHeadersInvalidTags(t *testing.T) {
	bucket, _ := newRecordingBucket(t)
	_, _, err := bucket.PresignPutObjectHeaders(context.Background(), "key", time.Minute, ObjectOptions{Tags: map[string]string{"k": "a&b"}})
	assert.ErrorIs(t, err, ErrInvalidPresignOptions)
	assert.ErrorIs(t, err, ErrInvalidTags)
}

func TestPresignPutObjectHeadersInvalidMetadata(t *testing.T) {
	bucket, _ := newRecordingBucket(t)
	_, _, err := bucket.PresignPutObjectHeaders(context.Background(), "key", time.Minute, ObjectOptions{Metadata: map[string]string{"x-amz-acl": "public-read"}})
	assert.ErrorIs(t, err, ErrInvalidPresignOptions)
	assert.ErrorIs(t, err, ErrInvalidMetadata)
}
