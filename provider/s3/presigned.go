// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package s3

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/minio/minio-go/v7"
	"github.com/oddbit-project/blueprint/utils"
)

// PresignGetObject generates a pre-signed URL for downloading an object
func (b *Bucket) PresignGetObject(ctx context.Context, objectName string, expiry time.Duration) (string, error) {
	if !b.IsConnected() {
		return "", ErrClientNotConnected
	}

	// Generate presigned GET URL using MinIO client
	presignedURL, err := b.minioClient.PresignedGetObject(ctx, b.bucketName, objectName, expiry, url.Values{})
	if err != nil {
		return "", err
	}

	return presignedURL.String(), nil
}

// PresignPutObject generates a pre-signed URL for uploading an object without options
// It returns ErrPresignOptions if options are given; see PresignPutObjectHeaders
func (b *Bucket) PresignPutObject(ctx context.Context, objectName string, expiry time.Duration, opts ...ObjectOptions) (string, error) {
	if !b.IsConnected() {
		return "", ErrClientNotConnected
	}

	if len(opts) > 0 {
		return "", ErrPresignOptions
	}

	// Generate presigned PUT URL using MinIO client
	presignedURL, err := b.minioClient.PresignedPutObject(ctx, b.bucketName, objectName, expiry)
	if err != nil {
		return "", err
	}

	return presignedURL.String(), nil
}

// presignHeaders returns the headers for the options. minio-go validates options only when it uploads the object itself;
// its Header method drops invalid tags, and lets metadata replace the headers of other options
func presignHeaders(opts minio.PutObjectOptions) (http.Header, error) {
	if opts.Mode != "" && !opts.Mode.IsValid() {
		return nil, fmt.Errorf("%w: lock mode %q", ErrInvalidPresignOptions, opts.Mode)
	}
	if opts.LegalHold != "" && !opts.LegalHold.IsValid() {
		return nil, fmt.Errorf("%w: legal hold %q", ErrInvalidPresignOptions, opts.LegalHold)
	}

	metadata := opts.UserMetadata
	opts.UserMetadata = nil
	headers := opts.Header()
	if opts.ContentType == "" {
		headers.Del("Content-Type") // a default set by minio-go; leave the choice to the uploader
	}
	if len(opts.UserTags) > 0 && headers.Get("X-Amz-Tagging") == "" {
		return nil, fmt.Errorf("%w: tags", ErrInvalidPresignOptions)
	}

	const prefix = "X-Amz-Meta-"
	for k, v := range metadata {
		name := http.CanonicalHeaderKey(k)
		// a header name on its own, such as Content-Type or X-Amz-Acl, would not be stored as metadata
		_, reserved := (minio.PutObjectOptions{UserMetadata: map[string]string{k: v}}).Header()[name]
		if !strings.HasPrefix(name, prefix) {
			if reserved {
				return nil, fmt.Errorf("%w: metadata name %q", ErrInvalidPresignOptions, k)
			}
			name = prefix + k
		}
		if strings.ContainsFunc(k+v, unicode.IsControl) {
			return nil, fmt.Errorf("%w: metadata %q", ErrInvalidPresignOptions, k)
		}
		headers.Set(name, v)
	}
	return headers, nil
}

// PresignPutObjectHeaders generates a pre-signed URL for uploading an object with options, such as the content type,
// encryption or Object Lock settings. The options are signed as headers: the uploader must send the returned headers
// unchanged, or the server rejects the upload. With SSE-C, they include the customer key.
func (b *Bucket) PresignPutObjectHeaders(ctx context.Context, objectName string, expiry time.Duration, opts ObjectOptions) (string, http.Header, error) {
	if !b.IsConnected() {
		return "", nil, ErrClientNotConnected
	}

	var putOpts minio.PutObjectOptions
	if err := b.applyMinIOPutOptions(&putOpts, opts); err != nil {
		return "", nil, err
	}
	headers, err := presignHeaders(putOpts)
	if err != nil {
		return "", nil, err
	}
	if opts.BucketKeyEnabled != nil {
		headers.Set("X-Amz-Server-Side-Encryption-Bucket-Key-Enabled", strconv.FormatBool(*opts.BucketKeyEnabled))
	}

	presignedURL, err := b.minioClient.PresignHeader(ctx, http.MethodPut, b.bucketName, objectName, expiry, url.Values{}, headers)
	if err != nil {
		return "", nil, err
	}

	return presignedURL.String(), headers, nil
}

// PresignDeleteObject generates a pre-signed URL for deleting an object
// Note: MinIO-Go does not support presigned DELETE URLs
func (b *Bucket) PresignDeleteObject(ctx context.Context, objectName string, expiry time.Duration) (string, error) {
	if !b.IsConnected() {
		return "", ErrClientNotConnected
	}

	// MinIO-Go does not support presigned DELETE URLs
	return "", utils.Error("presigned DELETE URLs are not supported by MinIO-Go client")
}

// PresignHeadObject generates a pre-signed URL for getting object metadata
func (b *Bucket) PresignHeadObject(ctx context.Context, objectName string, expiry time.Duration) (string, error) {
	if !b.IsConnected() {
		return "", ErrClientNotConnected
	}

	// Generate presigned HEAD URL using MinIO client
	// MinIO-Go supports presigned HEAD URLs via PresignedHeadObject
	presignedURL, err := b.minioClient.PresignedHeadObject(ctx, b.bucketName, objectName, expiry, url.Values{})
	if err != nil {
		return "", err
	}

	return presignedURL.String(), nil
}

// Note: Advanced presigned URL methods (PresignGetObjectAdvanced, PresignPutObjectAdvanced, PresignPostObject)
// have been removed in the MinIO-Go conversion as they provide AWS SDK-specific details
// that are not available in MinIO-Go. Use the basic presigned methods instead.
