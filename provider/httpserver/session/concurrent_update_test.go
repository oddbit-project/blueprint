// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/provider/kv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setXXKV hides kv.AtomicSwapper of the wrapped backend
type setXXKV struct {
	kv.KV
	kv.AtomicUpdater
}

func TestConcurrentRequestDoesNotUndoChanges(t *testing.T) {
	mem := kv.NewMemoryKV()
	backends := map[string]kv.KV{
		"compare and swap": kv.NewMemoryKV(),
		"set if exists":    setXXKV{mem, mem.(kv.AtomicUpdater)},
		"plain":            plainKV{kv.NewMemoryKV()},
	}
	marshallers := map[string]Marshaller{"gob": NewGobMarshaller(), "json": NewJSONMarshaller()}
	for backendName, backend := range backends {
		for marshallerName, marshaller := range marshallers {
			t.Run(backendName+"/"+marshallerName, func(t *testing.T) {
				gin.SetMode(gin.TestMode)
				config := NewConfig()
				store, err := NewStore(config, backend, nil)
				require.NoError(t, err)
				store.WithMarshaller(marshaller)
				manager, err := NewManager(config, ManagerWithStore(store))
				require.NoError(t, err)
				t.Cleanup(manager.Shutdown)

				started, release := make(chan struct{}), make(chan struct{})
				router := gin.New()
				router.Use(manager.Middleware())
				router.GET("/login", func(c *gin.Context) {
					Get(c).SetIdentity("bob")
					Get(c).Set("theme", "light")
					Get(c).Set("count", 1)
				})
				router.GET("/slow", func(c *gin.Context) {
					close(started)
					<-release
					Get(c).Set("slow", "done")
					Get(c).Delete("count")
				})
				router.GET("/logout", func(c *gin.Context) {
					Get(c).DeleteIdentity()
					Get(c).Set("theme", "dark")
				})
				var last *SessionData
				router.GET("/read", func(c *gin.Context) { last = Get(c) })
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
				done := make(chan struct{})
				go func() {
					defer close(done)
					do("/slow", cookie)
				}()
				<-started
				do("/logout", cookie)
				close(release)
				<-done

				do("/read", cookie)
				assert.False(t, last.HasIdentity(), "the logout must not be undone")
				assert.Equal(t, map[string]any{"theme": "dark", "slow": "done"}, last.Values)
			})
		}
	}
}

func TestStoreUpdateKeepsConcurrentChanges(t *testing.T) {
	store, err := NewStore(NewConfig(), kv.NewMemoryKV(), nil)
	require.NoError(t, err)
	session, id := store.Generate()
	require.NoError(t, store.Set(id, session))

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		s, err := store.Get(id)
		require.NoError(t, err)
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Set(fmt.Sprint(i), i)
			assert.NoError(t, store.Update(id, s))
		}()
	}
	wg.Wait()

	result, err := store.Get(id)
	require.NoError(t, err)
	assert.Len(t, result.Values, 20)
}

func TestStoreUpdateTwice(t *testing.T) {
	store, err := NewStore(NewConfig(), kv.NewMemoryKV(), nil)
	require.NoError(t, err)
	session, id := store.Generate()
	session.Set("k", "a")
	require.NoError(t, store.Set(id, session))

	for _, value := range []string{"b", "a"} {
		session.Set("k", value)
		require.NoError(t, store.Update(id, session))
		stored, err := store.Get(id)
		require.NoError(t, err)
		assert.Equal(t, value, stored.Values["k"])
	}
}

func TestCookieCannotNameUnrelatedKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	config := NewConfig()
	backend := kv.NewMemoryKV()
	// a JSON object decodes as an expired session, which Get deletes
	require.NoError(t, backend.SetTTL("app:counter", []byte(`{"n":1}`), time.Hour))
	store, err := NewStore(config, backend, nil)
	require.NoError(t, err)
	store.WithMarshaller(NewJSONMarshaller())
	manager, err := NewManager(config, ManagerWithStore(store))
	require.NoError(t, err)
	t.Cleanup(manager.Shutdown)

	handlers := map[string]gin.HandlerFunc{
		"/clear": manager.Clear, "/regenerate": manager.Regenerate, "/other": func(*gin.Context) {},
	}
	with, without := gin.New(), gin.New()
	with.Use(manager.Middleware())
	for path, handler := range handlers {
		with.GET(path, handler)
		without.GET(path, handler)
	}
	for path := range handlers {
		for _, router := range []*gin.Engine{with, without} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(&http.Cookie{Name: config.CookieName, Value: "app:counter"})
			router.ServeHTTP(httptest.NewRecorder(), req)
			v, err := backend.Get("app:counter")
			require.NoError(t, err)
			assert.Equal(t, `{"n":1}`, string(v), path)
		}
	}
}

func TestLogoutWinsOverRunningRequest(t *testing.T) {
	marshallers := map[string]Marshaller{"gob": NewGobMarshaller(), "json": NewJSONMarshaller()}
	for name, marshaller := range marshallers {
		for _, logout := range []string{"DeleteIdentity", "Clear"} {
			for _, action := range []string{"SetIdentity", "Regenerate"} {
				t.Run(name+"/"+logout+"/"+action, func(t *testing.T) {
					gin.SetMode(gin.TestMode)
					store, err := NewStore(NewConfig(), kv.NewMemoryKV(), nil)
					require.NoError(t, err)
					store.WithMarshaller(marshaller)
					manager, err := NewManager(NewConfig(), ManagerWithStore(store))
					require.NoError(t, err)
					t.Cleanup(manager.Shutdown)

					session, id := store.Generate()
					session.SetIdentity("bob")
					require.NoError(t, store.Set(id, session))

					serve := func(id string, handler gin.HandlerFunc) *http.Cookie {
						router := gin.New()
						router.Use(manager.Middleware())
						router.GET("/", handler)
						req := httptest.NewRequest(http.MethodGet, "/", nil)
						req.AddCookie(&http.Cookie{Name: NewConfig().CookieName, Value: id})
						w := httptest.NewRecorder()
						router.ServeHTTP(w, req)
						if cookies := w.Result().Cookies(); len(cookies) > 0 {
							return cookies[len(cookies)-1]
						}
						return nil
					}
					cookie := serve(id, func(c *gin.Context) {
						serve(id, func(c *gin.Context) {
							if logout == "Clear" {
								manager.Clear(c)
							} else {
								Get(c).DeleteIdentity()
							}
						})
						if action == "Regenerate" {
							manager.Regenerate(c)
						} else {
							Get(c).SetIdentity("bob, seen now")
						}
					})
					if cookie != nil {
						id = cookie.Value
					}
					serve(id, func(c *gin.Context) {
						assert.False(t, Get(c).HasIdentity())
					})
				})
			}
		}
	}
}

func TestStoreUpdateSavesCreated(t *testing.T) {
	store, err := NewStore(NewConfig(), kv.NewMemoryKV(), nil)
	require.NoError(t, err)
	session, id := store.Generate()
	require.NoError(t, store.Set(id, session))
	created := time.Now().Add(time.Minute)
	session.Created = created
	require.NoError(t, store.Update(id, session))
	stored, err := store.Get(id)
	require.NoError(t, err)
	assert.True(t, created.Equal(stored.Created))
}

// deleteRecorder is a custom session store without the ID check of Store
type deleteRecorder struct {
	SessionStore
	deleted []string
}

func (d *deleteRecorder) Delete(id string) error {
	d.deleted = append(d.deleted, id)
	return d.SessionStore.Delete(id)
}

func TestManagerDeletesOnlyLoadedSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, err := NewStore(NewConfig(), kv.NewMemoryKV(), nil)
	require.NoError(t, err)
	recorder := &deleteRecorder{SessionStore: store}
	manager, err := NewManager(NewConfig(), ManagerWithStore(recorder))
	require.NoError(t, err)
	t.Cleanup(manager.Shutdown)
	for _, handler := range []gin.HandlerFunc{manager.Clear, manager.Regenerate} {
		router := gin.New()
		router.Use(manager.Middleware())
		router.GET("/", handler)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: NewConfig().CookieName, Value: "app:counter"})
		router.ServeHTTP(httptest.NewRecorder(), req)
	}
	assert.NotEmpty(t, recorder.deleted)
	assert.NotContains(t, recorder.deleted, "app:counter")
}

// hookKV runs before for every CompareAndSwap
type hookKV struct {
	kv.KV
	before func() error
}

func (h *hookKV) CompareAndSwap(k string, old, v []byte, ttl time.Duration) (bool, error) {
	if err := h.before(); err != nil {
		return false, err
	}
	return h.KV.(kv.AtomicSwapper).CompareAndSwap(k, old, v, ttl)
}

func TestRegenerateDoesNotKeepStaleIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	regenerate := func(t *testing.T, prepare func(store *Store, id string) func() error) (*SessionData, *Store, string) {
		backend := &hookKV{KV: kv.NewMemoryKV(), before: func() error { return nil }}
		store, err := NewStore(NewConfig(), backend, nil)
		require.NoError(t, err)
		manager, err := NewManager(NewConfig(), ManagerWithStore(store))
		require.NoError(t, err)
		t.Cleanup(manager.Shutdown)
		session, id := store.Generate()
		session.SetIdentity("bob")
		require.NoError(t, store.Set(id, session))
		session, err = store.Get(id)
		require.NoError(t, err)

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		c.Set(ContextSessionKey, session)
		c.Set(ContextSessionIDKey, id)
		backend.before = prepare(store, id)
		manager.Regenerate(c)
		backend.before = func() error { return nil }
		assert.NotEqual(t, id, c.GetString(ContextSessionIDKey))
		result, err := store.Get(c.GetString(ContextSessionIDKey))
		require.NoError(t, err)
		return result, store, id
	}

	t.Run("no concurrent change", func(t *testing.T) {
		result, store, id := regenerate(t, func(*Store, string) func() error { return func() error { return nil } })
		assert.True(t, result.HasIdentity())
		_, err := store.Get(id)
		assert.ErrorIs(t, err, ErrSessionNotFound, "the old session is deleted")
	})
	t.Run("logout before swap", func(t *testing.T) {
		result, _, _ := regenerate(t, func(store *Store, id string) func() error {
			done := false
			return func() error {
				if !done {
					done = true
					s, err := store.Get(id)
					require.NoError(t, err)
					s.DeleteIdentity()
					require.NoError(t, store.Update(id, s))
				}
				return nil
			}
		})
		assert.False(t, result.HasIdentity())
	})
	t.Run("backend failure", func(t *testing.T) {
		result, store, id := regenerate(t, func(*Store, string) func() error {
			return func() error { return errors.New("backend unavailable") }
		})
		assert.False(t, result.HasIdentity())
		_, err := store.Get(id)
		assert.ErrorIs(t, err, ErrSessionNotFound, "the old session is deleted")
	})
}

// writeRecorderKV records every value written
type writeRecorderKV struct {
	kv.KV
	written map[string][]string
}

func (w *writeRecorderKV) SetTTL(k string, v []byte, ttl time.Duration) error {
	w.written[k] = append(w.written[k], string(v))
	return w.KV.SetTTL(k, v, ttl)
}

func (w *writeRecorderKV) CompareAndSwap(k string, old, v []byte, ttl time.Duration) (bool, error) {
	w.written[k] = append(w.written[k], string(v))
	return w.KV.(kv.AtomicSwapper).CompareAndSwap(k, old, v, ttl)
}

// A login that sets the identity before Regenerate must not store it under the old, possibly fixated, ID
func TestRegenerateDoesNotSaveIdentityUnderOldID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	backend := &writeRecorderKV{KV: kv.NewMemoryKV(), written: map[string][]string{}}
	store, err := NewStore(NewConfig(), backend, nil)
	require.NoError(t, err)
	manager, err := NewManager(NewConfig(), ManagerWithStore(store))
	require.NoError(t, err)
	t.Cleanup(manager.Shutdown)

	var oldID, newID string
	router := gin.New()
	router.Use(manager.Middleware())
	router.GET("/", func(c *gin.Context) {
		oldID = c.GetString(ContextSessionIDKey)
		Get(c).SetIdentity("bob@example.com")
		manager.Regenerate(c)
		newID = c.GetString(ContextSessionIDKey)
	})
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	for _, data := range backend.written[oldID] {
		assert.NotContains(t, data, "bob@example.com") // "@" cannot occur in the session ID
	}
	session, err := store.Get(newID)
	require.NoError(t, err)
	assert.True(t, session.HasIdentity())
	_, err = store.Get(oldID)
	assert.ErrorIs(t, err, ErrSessionNotFound)
}
