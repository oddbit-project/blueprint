// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bytes"
	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/log"
	"github.com/oddbit-project/blueprint/provider/hmacprovider"
	httplog "github.com/oddbit-project/blueprint/provider/httpserver/log"
	"io"
)

const (
	HeaderHMACHash      = "X-HMAC-Hash"
	HeaderHMACTimestamp = "X-HMAC-Timestamp"
	HeaderHMACNonce     = "X-HMAC-Nonce"
	// HeaderHMACVersion selects the signature scheme: HMACVersionRequest, or empty for a signature that covers
	// only the timestamp, nonce and body
	HeaderHMACVersion = "X-HMAC-Version"

	// HMACVersionRequest is the scheme of HMACProvider.SignRequest256, which also covers the method, path and query
	HMACVersionRequest = "2"

	HMACKeyId     = "HMACKeyId"
	HMACTimestamp = "HMACTimestamp"
	HMACNonce     = "HMACNonce"
	DefaultKeyId  = "authenticated"
)

type hmacAuthProvider struct {
	provider             *hmacprovider.HMACProvider
	requireSignedRequest bool
}

// HMACAuthOption configures the provider returned by NewHMACAuthProvider
type HMACAuthOption func(*hmacAuthProvider)

// WithRequireSignedRequest rejects signatures that do not cover the method, path and query. Without it they are
// still accepted, and one captured in transit is valid for any route; use it once every client signs with
// HMACProvider.SignRequest256 and sends HeaderHMACVersion
func WithRequireSignedRequest() HMACAuthOption {
	return func(h *hmacAuthProvider) {
		h.requireSignedRequest = true
	}
}

func NewHMACAuthProvider(provider *hmacprovider.HMACProvider, opts ...HMACAuthOption) Provider {
	h := &hmacAuthProvider{
		provider: provider,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

func (h *hmacAuthProvider) CanAccess(c *gin.Context) bool {

	logger := httplog.GetRequestLogger(c)

	// Extract HMAC signature components from headers
	hash := c.GetHeader(HeaderHMACHash)
	timestamp := c.GetHeader(HeaderHMACTimestamp)
	nonce := c.GetHeader(HeaderHMACNonce)

	// Validate required headers
	if hash == "" || timestamp == "" || nonce == "" {
		logger.Warn("HMAC authentication failed: missing headers", log.KV{
			"clientIp": c.ClientIP(),
			"path":     c.Request.URL.Path,
			"method":   c.Request.Method,
		})

		return false
	}

	version := c.GetHeader(HeaderHMACVersion)
	if (version != "" && version != HMACVersionRequest) || (version == "" && h.requireSignedRequest) {
		logger.Warn("HMAC authentication failed: signature version not accepted", log.KV{
			"clientIp": c.ClientIP(),
			"path":     c.Request.URL.Path,
			"method":   c.Request.Method,
		})
		return false
	}

	// Keep what is read for downstream handlers. The provider reads the body only after checking the key,
	// timestamp and hash format, and limits its size
	var buf bytes.Buffer
	body := c.Request.Body
	bodyReader := io.TeeReader(body, &buf)

	// Verify HMAC signature
	var keyId string
	var valid bool
	var err error
	if version == HMACVersionRequest {
		keyId, valid, err = h.provider.VerifyRequest256(c.Request.Method, c.Request.URL.RequestURI(), bodyReader, hash, timestamp, nonce)
	} else {
		keyId, valid, err = h.provider.Verify256(bodyReader, hash, timestamp, nonce)
	}

	// Restore body for downstream handlers
	c.Request.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(&buf, body), body}

	if err != nil {

		logger.Warn("HMAC verification error", log.KV{
			"error":     err.Error(),
			"clientIp":  c.ClientIP(),
			"path":      c.Request.URL.Path,
			"method":    c.Request.Method,
			"timestamp": timestamp,
		})

		return false
	}

	if !valid {

		logger.Info("HMAC verification failed - invalid signature", log.KV{
			"clientIp":  c.ClientIP(),
			"path":      c.Request.URL.Path,
			"method":    c.Request.Method,
			"timestamp": timestamp,
		})

		return false
	}

	// Authentication successful
	logger.Debug("HMAC authentication successful", log.KV{
		"keyId":    keyId,
		"clientIp": c.ClientIP(),
		"path":     c.Request.URL.Path,
		"method":   c.Request.Method,
	})

	// Store authentication info in context for downstream handlers
	if keyId == "" {
		keyId = DefaultKeyId
	}
	c.Set(HMACKeyId, keyId)
	c.Set(HMACTimestamp, timestamp)
	c.Set(HMACNonce, nonce)
	c.Set(ContextAuthIdentity, &AuthIdentity{
		Method: "hmac",
		ID:     keyId,
		Extra: map[string]string{
			"timestamp": timestamp,
			"nonce":     nonce,
		},
	})

	return true
}

// GetHMACIdentity fetch hmac keyId
func GetHMACIdentity(c *gin.Context) (string, bool) {
	keyId, exists := c.Get(HMACKeyId)
	if !exists {
		return "", false
	}
	s, ok := keyId.(string)
	if !ok {
		return "", false
	}
	return s, true
}

// GetHMACDetails fetch hmac details
// returns keyId, timestamp, nonce, true if success
func GetHMACDetails(c *gin.Context) (string, string, string, bool) {
	keyId, exists := c.Get(HMACKeyId)
	if !exists {
		return "", "", "", false
	}
	ts, exists := c.Get(HMACTimestamp)
	if !exists {
		return "", "", "", false
	}
	nonce, exists := c.Get(HMACNonce)
	if !exists {
		return "", "", "", false
	}
	k, ok := keyId.(string)
	if !ok {
		return "", "", "", false
	}
	t, ok := ts.(string)
	if !ok {
		return "", "", "", false
	}
	n, ok := nonce.(string)
	if !ok {
		return "", "", "", false
	}
	return k, t, n, true
}
