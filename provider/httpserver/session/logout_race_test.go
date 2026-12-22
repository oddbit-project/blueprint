// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/provider/kv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// plainKV hides the optional interfaces of the wrapped backend
type plainKV struct{ kv.KV }

// deleteAfterGetKV deletes a key right after it is read, as a concurrent logout would
type deleteAfterGetKV struct{ kv.KV }

func (d *deleteAfterGetKV) Get(k string) ([]byte, error) {
	v, err := d.KV.Get(k)
	_ = d.KV.Delete(k)
	return v, err
}

func (d *deleteAfterGetKV) SetXX(k string, v []byte, ttl time.Duration) (bool, error) {
	return d.KV.(kv.AtomicUpdater).SetXX(k, v, ttl)
}

func TestDeletedSessionIsNotRestored(t *testing.T) {
	backends := map[string]func() kv.KV{
		"atomic backend": kv.NewMemoryKV,
		"plain backend":  func() kv.KV { return plainKV{kv.NewMemoryKV()} },
	}
	for name, backend := range backends {
		for _, action := range []string{"/logout", "/regenerate"} {
			t.Run(name+action, func(t *testing.T) {
				gin.SetMode(gin.TestMode)
				config := NewConfig()
				store, err := NewStore(config, backend(), nil)
				require.NoError(t, err)
				manager, err := NewManager(config, ManagerWithStore(store))
				require.NoError(t, err)
				t.Cleanup(manager.Shutdown)

				started, release := make(chan struct{}), make(chan struct{})
				router := gin.New()
				router.Use(manager.Middleware())
				router.GET("/login", func(c *gin.Context) { Get(c).Set("user", "bob") })
				router.GET("/slow", func(c *gin.Context) {
					close(started)
					<-release
				})
				router.GET("/logout", manager.Clear)
				router.GET("/regenerate", manager.Regenerate)
				router.GET("/user", func(c *gin.Context) {
					user, _ := Get(c).GetString("user")
					c.String(http.StatusOK, user)
				})
				do := func(path string, cookie *http.Cookie) *httptest.ResponseRecorder {
					req := httptest.NewRequest(http.MethodGet, path, nil)
					if cookie != nil {
						req.AddCookie(cookie)
					}
					w := httptest.NewRecorder()
					router.ServeHTTP(w, req)
					return w
				}

				cookie := do("/login", nil).Result().Cookies()[0]
				require.Equal(t, "bob", do("/user", cookie).Body.String())

				done := make(chan struct{})
				go func() {
					defer close(done)
					do("/slow", cookie)
				}()
				<-started
				do(action, cookie)
				close(release)
				<-done

				assert.Empty(t, do("/user", cookie).Body.String(), "the old cookie must not work")
			})
		}
	}
}

func TestStoreGetDoesNotRestoreDeletedSession(t *testing.T) {
	backend := kv.NewMemoryKV()
	store, err := NewStore(NewConfig(), &deleteAfterGetKV{backend}, nil)
	require.NoError(t, err)

	session, id := store.Generate()
	require.NoError(t, store.Set(id, session))
	_, err = store.Get(id)
	assert.ErrorIs(t, err, ErrSessionNotFound)
	v, err := backend.Get(id)
	require.NoError(t, err)
	assert.Nil(t, v)
}
