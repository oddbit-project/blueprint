// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/provider/kv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newMemoryTestRouter returns a router with sessions, where /set stores a value and /login an identity
func newMemoryTestRouter(t *testing.T, config *Config) (*gin.Engine, kv.KV) {
	gin.SetMode(gin.TestMode)
	backend := kv.NewMemoryKV()
	store, err := NewStore(config, backend, nil)
	require.NoError(t, err)
	manager, err := NewManager(config, ManagerWithStore(store))
	require.NoError(t, err)
	t.Cleanup(manager.Shutdown)

	router := gin.New()
	router.Use(manager.Middleware())
	router.GET("/", func(c *gin.Context) {})
	router.GET("/set", func(c *gin.Context) { Get(c).Set("k", "v") })
	router.GET("/login", func(c *gin.Context) { Get(c).SetIdentity("alice") })
	return router, backend
}

// request sends a request with an optional Cookie header, and returns the ID of the session it created
func request(router *gin.Engine, path, cookie string) string {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	for _, c := range w.Result().Cookies() {
		return strings.ReplaceAll(c.Value, "%3D", "=")
	}
	return ""
}

func stored(t *testing.T, backend kv.KV, ids []string) int {
	count := 0
	for _, id := range ids {
		data, err := backend.Get(id)
		require.NoError(t, err)
		if data != nil {
			count++
		}
	}
	return count
}

func TestStoredSessionDoesNotKeepCookieHeader(t *testing.T) {
	router, backend := newMemoryTestRouter(t, NewConfig())
	heap := func() uint64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}

	const sessions, size = 50, 1 << 20
	before := heap()
	var ids []string
	for range sessions {
		id := request(router, "/", "")
		ids = append(ids, id)
		assert.Empty(t, request(router, "/", DefaultSessionCookieName+"="+id+"; pad="+strings.Repeat("a", size)))
	}
	after := heap()
	assert.Equal(t, sessions, stored(t, backend, ids))
	assert.Less(t, int64(after)-int64(before), int64(sessions*size/10))
}

func TestRequestsWithoutCookieDoNotFillStore(t *testing.T) {
	router, backend := newMemoryTestRouter(t, NewConfig())
	used := request(router, "/set", "")
	user := request(router, "/login", "")
	var ids []string
	for range 10100 {
		ids = append(ids, request(router, "/", ""))
	}
	assert.LessOrEqual(t, stored(t, backend, ids), 10000)
	assert.Equal(t, 1, stored(t, backend, ids[len(ids)-1:]), "a new session must be kept")
	assert.Equal(t, 1, stored(t, backend, []string{used}), "a session with values must be kept")
	assert.Equal(t, 1, stored(t, backend, []string{user}), "a session with an identity must be kept")
}
