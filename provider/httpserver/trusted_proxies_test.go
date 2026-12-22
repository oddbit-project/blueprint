// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewServerTrustedProxies(t *testing.T) {
	tests := []struct {
		name    string
		proxies []string
		want    string
	}{
		{"default trusts none", NewServerConfig().TrustedProxies, "192.0.2.10"},
		{"nil trusts none", nil, "192.0.2.10"},
		{"peer not listed", []string{"10.0.0.1"}, "192.0.2.10"},
		{"peer listed", []string{"192.0.2.10"}, "203.0.113.7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := NewServerConfig()
			cfg.TrustedProxies = tt.proxies
			server, err := NewServer(cfg, nil)
			require.NoError(t, err)
			server.Route().GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

			for _, header := range []string{"X-Forwarded-For", "X-Real-IP"} {
				req := httptest.NewRequest(http.MethodGet, "/ip", nil)
				req.RemoteAddr = "192.0.2.10:1234"
				req.Header.Set(header, "203.0.113.7")
				w := httptest.NewRecorder()
				server.Router.ServeHTTP(w, req)
				assert.Equal(t, tt.want, w.Body.String(), header)
			}
		})
	}
}
