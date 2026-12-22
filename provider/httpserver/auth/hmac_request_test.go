// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/crypt/secure"
	"github.com/oddbit-project/blueprint/provider/hmacprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestHMACProvider(t *testing.T, opts ...hmacprovider.HMACProviderOption) *hmacprovider.HMACProvider {
	key, err := secure.GenerateKey()
	require.NoError(t, err)
	secret, err := secure.NewCredential([]byte("secret"), key, false)
	require.NoError(t, err)
	return hmacprovider.NewHmacProvider(hmacprovider.NewSingleKeyProvider("key", secret), opts...)
}

// serveHMAC sends a request to a server that echoes the body of authenticated requests
func serveHMAC(provider Provider, method, target string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(AuthMiddleware(provider))
	router.NoRoute(func(c *gin.Context) {
		data, _ := io.ReadAll(c.Request.Body)
		c.String(http.StatusOK, string(data))
	})
	req := httptest.NewRequest(method, target, body)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func hmacHeaders(hash, timestamp, nonce, version string) map[string]string {
	return map[string]string{
		HeaderHMACHash: hash, HeaderHMACTimestamp: timestamp, HeaderHMACNonce: nonce, HeaderHMACVersion: version,
	}
}

func TestHMACRequestSignatureCoversTarget(t *testing.T) {
	provider := newTestHMACProvider(t)
	const target = "/orders/a%2Fb?x=1&y=2"
	tests := map[string]struct {
		method, target, body, version string
		status                        int
	}{
		"same request":     {"POST", target, "body", HMACVersionRequest, 200},
		"other method":     {"DELETE", target, "body", HMACVersionRequest, 401},
		"other path":       {"POST", "/orders/a/b?x=1&y=2", "body", HMACVersionRequest, 401},
		"other query":      {"POST", "/orders/a%2Fb?x=2&y=2", "body", HMACVersionRequest, 401},
		"other body":       {"POST", target, "other", HMACVersionRequest, 401},
		"version stripped": {"POST", target, "body", "", 401},
		"unknown version":  {"POST", target, "body", "3", 401},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			hash, timestamp, nonce, err := provider.SignRequest256("key", "POST", target, strings.NewReader("body"))
			require.NoError(t, err)
			w := serveHMAC(NewHMACAuthProvider(provider, WithRequireSignedRequest()), tt.method, tt.target,
				strings.NewReader(tt.body), hmacHeaders(hash, timestamp, nonce, tt.version))
			if tt.version == "" { // also rejected by its MAC when unsigned targets are accepted
				w = serveHMAC(NewHMACAuthProvider(provider), tt.method, tt.target,
					strings.NewReader(tt.body), hmacHeaders(hash, timestamp, nonce, tt.version))
			}
			assert.Equal(t, tt.status, w.Code)
			if tt.status == 200 {
				assert.Equal(t, tt.body, w.Body.String(), "the handler must get the body")
			}
		})
	}
}

func TestHMACRequireSignedRequest(t *testing.T) {
	provider := newTestHMACProvider(t)
	hash, timestamp, nonce, err := provider.Sign256("key", strings.NewReader("body"))
	require.NoError(t, err)
	headers := hmacHeaders(hash, timestamp, nonce, "")
	assert.Equal(t, 401, serveHMAC(NewHMACAuthProvider(provider, WithRequireSignedRequest()), "POST", "/", strings.NewReader("body"), headers).Code)

	headers[HeaderHMACVersion] = HMACVersionRequest
	assert.Equal(t, 401, serveHMAC(NewHMACAuthProvider(provider), "POST", "/", strings.NewReader("body"), headers).Code)

	headers[HeaderHMACVersion] = ""
	w := serveHMAC(NewHMACAuthProvider(provider), "POST", "/", strings.NewReader("body"), headers)
	assert.Equal(t, 200, w.Code, "accepted by default, for clients not updated yet")
	assert.Equal(t, "body", w.Body.String())
}

type countingReader struct {
	io.Reader
	n int
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.n += n
	return n, err
}

func TestHMACDoesNotBufferUnauthenticatedBody(t *testing.T) {
	provider := newTestHMACProvider(t, hmacprovider.WithMaxInputSize(1024))
	hash, timestamp, nonce, err := provider.Sign256("key", strings.NewReader(""))
	require.NoError(t, err)

	tests := map[string]struct {
		headers map[string]string
		max     int
	}{
		"unknown key":   {hmacHeaders("other."+strings.Repeat("0", 64), timestamp, nonce, ""), 0},
		"old timestamp": {hmacHeaders(hash, "2020-01-01T00:00:00Z", nonce, ""), 0},
		"not hex":       {hmacHeaders("key.zz", timestamp, nonce, ""), 0},
		"over limit":    {hmacHeaders(hash, timestamp, nonce, ""), 1025},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			body := &countingReader{Reader: strings.NewReader(strings.Repeat("a", 1<<20))}
			assert.Equal(t, 401, serveHMAC(NewHMACAuthProvider(provider), "POST", "/", body, tt.headers).Code)
			assert.LessOrEqual(t, body.n, tt.max)
		})
	}
}

func TestHMACRejectsByteAfterMaxInput(t *testing.T) {
	provider := newTestHMACProvider(t, hmacprovider.WithMaxInputSize(4))
	for extra, status := range map[string]int{"": 200, "x": 401} {
		hash, timestamp, nonce, err := provider.Sign256("key", strings.NewReader("body"))
		require.NoError(t, err)
		// like net/http, return the last byte together with io.EOF
		body := iotest.DataErrReader(strings.NewReader("body" + extra))
		w := serveHMAC(NewHMACAuthProvider(provider), "POST", "/", body, hmacHeaders(hash, timestamp, nonce, ""))
		assert.Equal(t, status, w.Code)
	}
}
