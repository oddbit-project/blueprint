// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package franz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/oddbit-project/blueprint/crypt/secure"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOAuthSendsAccessTokenNotSecret(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		id, secret, _ := r.BasicAuth()
		if id != "client" || secret != "s3cret" || r.FormValue("grant_type") != "client_credentials" || r.FormValue("scope") != "read write" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"the-token","token_type":"Bearer","expires_in":3600}`))
	}))
	defer server.Close()

	cfg := &BaseConfig{
		AuthType:              AuthTypeOAuth,
		OAuthTokenURL:         server.URL,
		OAuthScope:            "read write",
		OAuthCredentialConfig: OAuthCredentialConfig{OAuthSecret: secure.DefaultCredentialConfig{Password: "s3cret"}},
	}
	_, err := createOAuthMechanism(cfg)
	assert.ErrorIs(t, err, ErrMissingOAuthClientID)

	cfg.OAuthClientID = "client"
	mechanism, err := createOAuthMechanism(cfg)
	require.NoError(t, err)
	for i := 0; i < 2; i++ {
		_, message, err := mechanism.Authenticate(context.Background(), "broker")
		require.NoError(t, err)
		assert.Contains(t, string(message), "auth=Bearer the-token")
		assert.NotContains(t, string(message), "s3cret")
	}
	assert.EqualValues(t, 1, requests.Load(), "the token is cached")

	cfg.OAuthSecret.Password = "wrong"
	mechanism, err = createOAuthMechanism(cfg)
	require.NoError(t, err)
	_, _, err = mechanism.Authenticate(context.Background(), "broker")
	assert.Error(t, err)
}
