// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/provider/kv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loginKV logs a user in before or after the first read of a session, or before its deletion
type loginKV struct {
	kv.KV
	kv.AtomicSwapper
	afterGet, beforeDelete func()
}

func (l *loginKV) Get(id string) ([]byte, error) {
	data, err := l.KV.Get(id)
	if login := l.afterGet; login != nil {
		l.afterGet = nil
		login()
	}
	return data, err
}

func (l *loginKV) Delete(id string) error {
	if login := l.beforeDelete; login != nil {
		l.beforeDelete = nil
		login()
	}
	return l.KV.Delete(id)
}

func newLimitedStore(t *testing.T, backend kv.KV, max int) *Store {
	config := NewConfig()
	config.MaxAnonymousSessions = max
	store, err := NewStore(config, backend, nil)
	require.NoError(t, err)
	return store
}

func newStoredSession(t *testing.T, store *Store, values map[string]any) (*SessionData, string) {
	// as in the middleware: the session is saved empty, then with the values set by the handler
	session, id := store.Generate()
	require.NoError(t, store.Set(id, session))
	for k, v := range values {
		session.Set(k, v)
	}
	require.NoError(t, store.Update(id, session))
	return session, id
}

func kept(t *testing.T, backend kv.KV, ids []string) []bool {
	var result []bool
	for _, id := range ids {
		data, err := backend.Get(id)
		require.NoError(t, err)
		result = append(result, data != nil)
	}
	return result
}

func TestAnonymousSessionLimits(t *testing.T) {
	assert.Equal(t, DefaultMaxAnonymousSessions, newLimitedStore(t, nil, 0).anonymous.maxUsed)
	assert.Equal(t, maxEmptySessions, newLimitedStore(t, nil, 0).anonymous.maxEmpty)

	values := map[string]any{"k": "v"}
	tests := map[string]struct {
		max      int
		values   map[string]any
		expected []bool
	}{
		"empty":     {3, nil, []bool{false, false, false, true, true}},
		"values":    {3, values, []bool{false, false, true, true, true}},
		"unlimited": {-1, values, []bool{true, true, true, true, true}},
		"identity":  {3, map[string]any{SessionIdentityKey: "alice"}, []bool{true, true, true, true, true}},
	}
	for name, tt := range tests {
		for backendName, backend := range map[string]kv.KV{"atomic": kv.NewMemoryKV(), "plain": plainKV{kv.NewMemoryKV()}} {
			t.Run(name+"/"+backendName, func(t *testing.T) {
				store := newLimitedStore(t, backend, tt.max)
				store.anonymous.maxEmpty = 2
				var ids []string
				for range tt.expected {
					_, id := newStoredSession(t, store, tt.values)
					ids = append(ids, id)
				}
				assert.Equal(t, tt.expected, kept(t, backend, ids))
			})
		}
	}
}

func TestAnonymousSessionsInOrderOfUse(t *testing.T) {
	values := map[string]any{"k": "v"}
	tests := map[string]struct {
		use      func(t *testing.T, store *Store, session *SessionData, id string)
		expected []bool
	}{
		"loaded": {func(t *testing.T, store *Store, _ *SessionData, id string) {
			_, err := store.Get(id)
			require.NoError(t, err)
		}, []bool{true, false}},
		"set": {func(t *testing.T, store *Store, session *SessionData, id string) {
			require.NoError(t, store.Set(id, session))
		}, []bool{true, false}},
		"not used": {func(*testing.T, *Store, *SessionData, string) {}, []bool{false, true}},
		"used by another store": {func(t *testing.T, store *Store, _ *SessionData, id string) {
			_, err := newLimitedStore(t, store.backend, 2).Get(id)
			require.NoError(t, err)
		}, []bool{true, true}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			backend := kv.NewMemoryKV()
			store := newLimitedStore(t, backend, 2)
			first, firstID := newStoredSession(t, store, values)
			_, secondID := newStoredSession(t, store, values)
			for range 3 {
				tt.use(t, store, first, firstID)
			}
			newStoredSession(t, store, values)
			assert.Equal(t, tt.expected, kept(t, backend, []string{firstID, secondID}))
		})
	}
}

func TestAnonymousSessionsAfterLogoutAndDelete(t *testing.T) {
	backend := kv.NewMemoryKV()
	store := newLimitedStore(t, backend, 1)

	session, id := newStoredSession(t, store, map[string]any{"k": "v", SessionIdentityKey: "alice"})
	assert.Empty(t, store.anonymous.sessions)
	session.DeleteIdentity()
	require.NoError(t, store.Update(id, session))
	assert.Len(t, store.anonymous.sessions, 1)

	newStoredSession(t, store, map[string]any{"k": "v"})
	assert.Equal(t, []bool{false}, kept(t, backend, []string{id}))

	_, id = newStoredSession(t, store, nil)
	require.NoError(t, store.Delete(id))
	assert.NotContains(t, store.anonymous.sessions, id)
	assert.Zero(t, store.anonymous.empty.Len())
}

func TestEvictConcurrentLogin(t *testing.T) {
	for name, afterGet := range map[string]bool{"after the read": true, "before the deletion": false} {
		t.Run(name, func(t *testing.T) {
			memory := kv.NewMemoryKV()
			backend := &loginKV{KV: memory, AtomicSwapper: memory.(kv.AtomicSwapper)}
			store := newLimitedStore(t, backend, 0)
			session, id := newStoredSession(t, store, nil)
			oldest := store.anonymous.remove(id)

			var loginErr error
			login := func() {
				session.SetIdentity("alice")
				loginErr = store.Update(id, session)
			}
			if afterGet {
				backend.afterGet = login
			} else {
				backend.beforeDelete = login
			}
			require.NoError(t, store.evict(oldest))

			// a login is either kept, or reported as not saved
			assert.Equal(t, afterGet, loginErr == nil)
			assert.Equal(t, []bool{loginErr == nil}, kept(t, memory, []string{id}))
			if !afterGet {
				assert.ErrorIs(t, loginErr, ErrSessionNotFound)
			}
		})
	}
}

// evictDuringGetKV starts to evict a session right after it is read
type evictDuringGetKV struct {
	kv.KV
	kv.AtomicSwapper
}

func (e *evictDuringGetKV) Get(id string) ([]byte, error) {
	data, err := e.KV.Get(id)
	if data != nil {
		_, _ = e.CompareAndSwap(id, data, evicted, time.Minute)
	}
	return data, err
}

func TestSessionLoadedDuringEviction(t *testing.T) {
	memory := kv.NewMemoryKV()
	store := newLimitedStore(t, &evictDuringGetKV{KV: memory, AtomicSwapper: memory.(kv.AtomicSwapper)}, 0)
	session, id := newStoredSession(t, store, nil)

	for range 2 { // while the session is replaced, and after
		_, err := store.Get(id)
		assert.ErrorIs(t, err, ErrSessionNotFound)
	}
	assert.ErrorIs(t, store.consume(id, session), ErrSessionNotFound)
	for _, marshaller := range []Marshaller{NewGobMarshaller(), NewJSONMarshaller()} {
		_, err := marshaller.UnmarshalSession(evicted)
		assert.Error(t, err)
	}
}

func TestLoginDuringManyRequests(t *testing.T) {
	config := NewConfig()
	store := newLimitedStore(t, nil, 0)
	store.anonymous.maxEmpty = 10
	manager, err := NewManager(config, ManagerWithStore(store))
	require.NoError(t, err)
	t.Cleanup(manager.Shutdown)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(manager.Middleware())
	router.GET("/", func(c *gin.Context) {})
	visits := func(n int) {
		for range n {
			request(router, "/", "")
		}
	}
	router.GET("/login", func(c *gin.Context) {
		visits(5) // while the password is checked
		Get(c).SetIdentity("alice")
		manager.Regenerate(c)
	})
	router.GET("/user", func(c *gin.Context) {
		if !Get(c).HasIdentity() {
			c.Status(http.StatusUnauthorized)
			return
		}
		c.Header("X-User", "alice")
	})

	cookie := func(id string) string { return strings.Join([]string{DefaultSessionCookieName, id}, "=") }
	id := request(router, "/", "")
	visits(9)
	id = request(router, "/login", cookie(id))
	require.NotEmpty(t, id)
	assert.Empty(t, request(router, "/user", cookie(id)), "the session must exist")
	session, err := store.Get(id)
	require.NoError(t, err)
	assert.True(t, session.HasIdentity())
}

func TestAnonymousSessionsKeepLatestUse(t *testing.T) {
	now := time.Now()
	sessions := newAnonymousSessions(0)
	// concurrent requests can register in any order
	sessions.touch("id", &SessionData{LastAccessed: now, Values: map[string]any{"k": "v"}})
	sessions.touch("id", &SessionData{LastAccessed: now.Add(-time.Second)})
	assert.Zero(t, sessions.empty.Len())
	assert.Equal(t, now, sessions.remove("id").lastUsed)
}
