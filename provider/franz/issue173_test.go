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

func oauthConfig173(tokenURL string) BaseConfig {
	cfg := DefaultBaseConfig()
	cfg.Brokers = "localhost:9092"
	cfg.AuthType = AuthTypeOAuth
	cfg.TLSEnable = true
	cfg.OAuthTokenURL = tokenURL
	cfg.OAuthClientID = "client"
	cfg.OAuthSecret = secure.DefaultCredentialConfig{Password: "s3cret"}
	return cfg
}

func TestIssue173_TokenURLMustBeHTTPS(t *testing.T) {
	for _, u := range []string{"http://auth.example.com/token", "auth.example.com/token", "https://", "https:///token", "://"} {
		cfg := oauthConfig173(u)
		assert.Error(t, cfg.Validate(), u)
		_, err := NewProducer(&ProducerConfig{BaseConfig: cfg}, nil)
		assert.Error(t, err, u)
	}
}

// Guards: URLs next to the rejected ones, and other auth types, are still accepted
func TestIssue173_GuardAccepted(t *testing.T) {
	for _, u := range []string{"https://auth.example.com/token", "HTTPS://auth.example.com:8443/token"} {
		cfg := oauthConfig173(u)
		assert.NoError(t, cfg.Validate(), u)
	}
	cfg := oauthConfig173("http://unused.example.com")
	cfg.AuthType = AuthTypeScram256
	assert.NoError(t, cfg.Validate())
}

func TestIssue173_NoRedirectToHTTP(t *testing.T) {
	var insecure atomic.Int32
	plainServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		insecure.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"the-token","token_type":"Bearer"}`))
	}))
	defer plainServer.Close()
	redirect := httptest.NewServer(http.RedirectHandler(plainServer.URL, http.StatusTemporaryRedirect))
	defer redirect.Close()

	cfg := oauthConfig173(redirect.URL)
	mechanism, err := createOAuthMechanism(&cfg)
	require.NoError(t, err)
	_, _, err = mechanism.Authenticate(context.Background(), "broker")
	assert.Error(t, err)
	assert.Zero(t, insecure.Load(), "the client secret was sent to an http URL")
}

func TestIssue173_RedirectCheck(t *testing.T) {
	redirect := func(target string, followed int) error {
		return checkOAuthRedirect(httptest.NewRequest(http.MethodPost, target, nil), make([]*http.Request, followed))
	}
	assert.NoError(t, redirect("https://auth2.example.com/token", 1))
	assert.ErrorIs(t, redirect("http://auth.example.com/token", 1), ErrOAuthInsecureTokenURL)
	assert.Error(t, redirect("https://auth.example.com/token", oauthMaxRedirects))
}
