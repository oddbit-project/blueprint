// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package jwtprovider

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// customBackend hides the optional interfaces of the memory backend, as a backend written before them would
type customBackend struct{ RevocationBackend }

func newRevocationProvider(t *testing.T, backend RevocationBackend, track bool, maxSessions int) JWTProvider {
	cfg, err := NewJWTConfigWithKey([]byte("0123456789abcdef0123456789abcdef"))
	require.NoError(t, err)
	cfg.TrackUserTokens = track
	cfg.MaxUserSessions = maxSessions
	provider, err := NewProvider(cfg, WithRevocationManager(NewRevocationManager(backend)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = backend.Close() })
	return provider
}

func TestRevokeAllUserTokensRevokesUntrackedTokens(t *testing.T) {
	provider := newRevocationProvider(t, NewMemoryRevocationBackend(), false, 0)
	old, err := provider.GenerateToken("bob", nil)
	require.NoError(t, err)
	other, err := provider.GenerateToken("alice", nil)
	require.NoError(t, err)

	require.NoError(t, provider.RevokeAllUserTokens("bob"))
	_, err = provider.ParseToken(old)
	assert.ErrorIs(t, err, ErrTokenAlreadyRevoked)
	_, err = provider.Refresh(old)
	assert.ErrorIs(t, err, ErrTokenAlreadyRevoked)
	_, err = provider.ParseToken(other)
	assert.NoError(t, err, "other users are not affected")

	// a login right after, in the same second
	renewed, err := provider.GenerateToken("bob", nil)
	require.NoError(t, err)
	_, err = provider.ParseToken(renewed)
	assert.NoError(t, err)
}

func TestIsUserRevokedWithoutNanoseconds(t *testing.T) {
	provider := newRevocationProvider(t, NewMemoryRevocationBackend(), false, 0).(*jwtProvider)
	token, err := provider.GenerateToken("bob", nil)
	require.NoError(t, err)
	claims, err := provider.ParseToken(token)
	require.NoError(t, err)
	claims.IssuedAtNano = 0 // issued by an older release

	assert.False(t, provider.isUserRevoked(claims))
	require.NoError(t, provider.RevokeAllUserTokens("bob"))
	assert.True(t, provider.isUserRevoked(claims))
	claims.IssuedAt = nil
	assert.True(t, provider.isUserRevoked(claims))
}

func TestCustomRevocationBackend(t *testing.T) {
	provider := newRevocationProvider(t, customBackend{NewMemoryRevocationBackend()}, true, 1)
	token, err := provider.GenerateToken("bob", nil)
	require.NoError(t, err)
	assert.Equal(t, 1, provider.GetUserSessionCount("bob"))
	_, err = provider.GenerateToken("bob", nil)
	assert.ErrorIs(t, err, ErrMaxSessionsExceeded)

	require.NoError(t, provider.RevokeAllUserTokens("bob"))
	_, err = provider.ParseToken(token)
	assert.ErrorIs(t, err, ErrTokenAlreadyRevoked)

	untracked := newRevocationProvider(t, customBackend{NewMemoryRevocationBackend()}, false, 0)
	assert.ErrorIs(t, untracked.RevokeAllUserTokens("bob"), ErrUserRevocationUnsupported)
}

func TestMemoryBackendRevokeAllHonoursIssuedBefore(t *testing.T) {
	backend := NewMemoryRevocationBackend()
	defer func() { _ = backend.Close() }()
	backend.TrackUserToken("bob", "t1", time.Now().Add(time.Hour))
	require.NoError(t, backend.RevokeAllUserTokens("bob", time.Now().Add(-time.Minute)))
	assert.False(t, backend.IsTokenRevoked("t1"))
	require.NoError(t, backend.RevokeAllUserTokens("bob", time.Now()))
	assert.True(t, backend.IsTokenRevoked("t1"))
	assert.False(t, backend.IsUserRevoked("bob", time.Now().Add(time.Second)))
}
