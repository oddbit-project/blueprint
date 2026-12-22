// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateJSONBodyLimit(t *testing.T) {
	handler := func(c *gin.Context) {
		var req struct {
			Name string `json:"name"`
		}
		if ValidateJSON(c, &req) {
			c.Status(http.StatusOK)
		}
	}
	post := func(h http.Handler, path string, size int) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"name":"`+strings.Repeat("a", size)+`"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}

	cfg := NewServerConfig()
	server, err := NewServer(cfg, nil)
	require.NoError(t, err)
	server.Route().POST("/", handler)
	assert.Equal(t, http.StatusOK, post(server.Router, "/", 1000))
	assert.Equal(t, http.StatusRequestEntityTooLarge, post(server.Router, "/", DefaultMaxJSONBodySize))

	cfg = NewServerConfig()
	cfg.MaxJSONBodySize = 100
	server, err = NewServer(cfg, nil)
	require.NoError(t, err)
	server.Route().POST("/", handler)
	server.Route().POST("/upload", MaxJSONBodySize(-1), handler)
	assert.Equal(t, http.StatusOK, post(server.Router, "/", 50))
	assert.Equal(t, http.StatusRequestEntityTooLarge, post(server.Router, "/", 100))
	assert.Equal(t, http.StatusOK, post(server.Router, "/upload", DefaultMaxJSONBodySize))
}
