// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oddbit-project/blueprint/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestServer(t *testing.T) (*http.Server, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	provider, err := createHMACProvider(log.New("test").WithOutput(buf))
	require.NoError(t, err)
	server, err := createServer(provider, log.New("test"))
	require.NoError(t, err)
	return server, buf
}

func TestIssue177_ServerHasTimeouts(t *testing.T) {
	server, _ := newTestServer(t)
	assert.Positive(t, server.ReadTimeout)
	assert.Positive(t, server.WriteTimeout)
	assert.Positive(t, server.IdleTimeout)
}

func TestIssue181_InfoRouteHasNoSecret(t *testing.T) {
	server, _ := newTestServer(t)
	w := httptest.NewRecorder()
	server.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/public/info", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "endpoints")
	assert.NotContains(t, w.Body.String(), HMACSecret[:8])
}

func TestIssue181_SecretIsNotLogged(t *testing.T) {
	_, buf := newTestServer(t)
	assert.Contains(t, buf.String(), "HMAC provider initialized")
	assert.NotContains(t, buf.String(), HMACSecret[:8])
}
