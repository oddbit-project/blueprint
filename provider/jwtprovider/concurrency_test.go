// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package jwtprovider

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// plainBackend hides the optional interfaces of the memory backend, and widens the gap between check and write
type plainBackend struct{ RevocationBackend }

func (b plainBackend) IsTokenRevoked(tokenID string) bool {
	defer time.Sleep(time.Millisecond)
	return b.RevocationBackend.IsTokenRevoked(tokenID)
}

func (b plainBackend) GetUserTokens(userID string) []string {
	defer time.Sleep(time.Millisecond)
	return b.RevocationBackend.GetUserTokens(userID)
}

// RevokeToken overwrites without reporting it, like the custom backend in older documentation
func (b plainBackend) RevokeToken(tokenID string, expiresAt time.Time) error {
	_ = b.RevocationBackend.RevokeToken(tokenID, expiresAt)
	return nil
}

func concurrently(n int, f func() error) int {
	var (
		wg        sync.WaitGroup
		succeeded atomic.Int32
		start     = make(chan struct{})
	)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if f() == nil {
				succeeded.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	return int(succeeded.Load())
}

func concurrencyBackends(t *testing.T) map[string]RevocationBackend {
	memory, wrapped := NewMemoryRevocationBackend(), NewMemoryRevocationBackend()
	t.Cleanup(func() { _ = memory.Close(); _ = wrapped.Close() })
	return map[string]RevocationBackend{"memory": memory, "plain": plainBackend{wrapped}}
}

func newConcurrencyProvider(t *testing.T, backend RevocationBackend, maxSessions int) JWTProvider {
	cfg, err := NewJWTConfigWithKey([]byte("0123456789abcdef0123456789abcdef"))
	require.NoError(t, err)
	cfg.TrackUserTokens = true
	cfg.MaxUserSessions = maxSessions
	p, err := NewProvider(cfg, WithRevocationManager(NewRevocationManager(backend)))
	require.NoError(t, err)
	return p
}

func TestMaxUserSessionsWithConcurrentLogins(t *testing.T) {
	for name, backend := range concurrencyBackends(t) {
		t.Run(name, func(t *testing.T) {
			p := newConcurrencyProvider(t, backend, 2)
			for i := 0; i < 100; i++ {
				user := "user" + time.Now().String()
				n := concurrently(8, func() error {
					_, err := p.GenerateToken(user, nil)
					return err
				})
				require.Equal(t, 2, n)
				require.Equal(t, 2, p.GetUserSessionCount(user))
			}
		})
	}
}

func TestRefreshIsSingleUse(t *testing.T) {
	for name, backend := range concurrencyBackends(t) {
		t.Run(name, func(t *testing.T) {
			p := newConcurrencyProvider(t, backend, 0)
			for i := 0; i < 100; i++ {
				token, err := p.GenerateToken("user", nil)
				require.NoError(t, err)
				require.Equal(t, 1, concurrently(8, func() error {
					_, err := p.Refresh(token)
					return err
				}))
			}
		})
	}
}

func TestMemoryBackendReportsRevokedToken(t *testing.T) {
	backend := NewMemoryRevocationBackend()
	t.Cleanup(func() { _ = backend.Close() })
	expiresAt := time.Now().Add(time.Hour)
	require.NoError(t, backend.RevokeToken("id", expiresAt))
	assert.ErrorIs(t, backend.RevokeToken("id", expiresAt), ErrTokenAlreadyRevoked)
}

func TestFailedSigningReleasesSession(t *testing.T) {
	backend := NewMemoryRevocationBackend()
	t.Cleanup(func() { _ = backend.Close() })
	p := newConcurrencyProvider(t, backend, 1)

	alg := p.(*jwtProvider).cfg.SigningAlgorithm
	p.(*jwtProvider).cfg.SigningAlgorithm = "invalid"
	_, err := p.GenerateToken("user", nil)
	require.ErrorIs(t, err, ErrInvalidSigningAlgorithm)

	p.(*jwtProvider).cfg.SigningAlgorithm = alg
	_, err = p.GenerateToken("user", nil)
	require.NoError(t, err)
}
