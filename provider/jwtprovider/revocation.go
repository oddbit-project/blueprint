// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package jwtprovider

import (
	"hash/maphash"
	"sync"
	"time"

	"github.com/oddbit-project/blueprint/utils"
)

const (
	// Revocation-related errors
	ErrTokenAlreadyRevoked = utils.Error("token is already revoked")
	ErrInvalidTokenID      = utils.Error("invalid token ID")
	ErrRevocationFailed    = utils.Error("token revocation failed")

	// ErrUserRevocationUnsupported is returned by RevokeAllUserTokens if it would have no effect
	ErrUserRevocationUnsupported = utils.Error("revoking all user tokens requires TrackUserTokens or a backend that implements UserRevocationBackend")
)

// RevocationBackend defines the interface for token revocation storage
type RevocationBackend interface {
	// RevokeToken revokes a token by its ID with an optional expiration time. It must check and revoke the token in one
	// atomic operation, and return ErrTokenAlreadyRevoked if it was already revoked: Refresh relies on it to accept
	// a token only once
	RevokeToken(tokenID string, expiresAt time.Time) error

	// IsTokenRevoked checks if a token is revoked
	IsTokenRevoked(tokenID string) bool

	// RevokeAllUserTokens revokes all tokens for a specific user
	RevokeAllUserTokens(userID string, issuedBefore time.Time) error

	// GetRevokedTokens returns all revoked tokens (for admin purposes)
	GetRevokedTokens() ([]RevokedToken, error)

	// CleanupExpired removes expired revocation entries
	CleanupExpired() error

	// Close closes the backend and releases resources
	Close() error

	// TrackUserToken associates a token with a user
	TrackUserToken(userID, tokenID string, expiresAt time.Time)

	// GetUserTokens returns all active tokens for a user
	GetUserTokens(userID string) []string
}

// UserRevocationBackend is implemented by revocation backends whose RevokeAllUserTokens covers every token of the
// user, tracked or not
type UserRevocationBackend interface {
	// IsUserRevoked returns true if RevokeAllUserTokens was called for the user with an issuedBefore equal to or
	// after issuedAt
	IsUserRevoked(userID string, issuedAt time.Time) bool
}

// SessionLimitBackend is implemented by revocation backends that can enforce MaxUserSessions atomically. With other
// backends, processes that share the backend can together exceed the limit
type SessionLimitBackend interface {
	// TrackUserTokenLimit tracks the token like TrackUserToken, unless the user already has maxTokens active tokens.
	// It must count and track in one atomic operation, and returns false if the token was not tracked
	TrackUserTokenLimit(userID, tokenID string, expiresAt time.Time, maxTokens int) (bool, error)
}

// RevokedToken represents a revoked token
type RevokedToken struct {
	TokenID   string    `json:"tokenId"`
	UserID    string    `json:"userId,omitempty"`
	RevokedAt time.Time `json:"revokedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// TokenMetadata represents metadata for an active token
type TokenMetadata struct {
	TokenID   string    `json:"tokenId"`
	UserID    string    `json:"userId"`
	IssuedAt  time.Time `json:"issuedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	ClientIP  string    `json:"clientIP,omitempty"`  // For security audit
	UserAgent string    `json:"userAgent,omitempty"` // For device tracking
}

// RevocationManager manages token revocation
type RevocationManager struct {
	backend RevocationBackend
	locks   [64]sync.Mutex // serialize check-then-write sequences for backends that are not atomic; see lock
}

var lockSeed = maphash.MakeSeed()

// lock returns the mutex for a token or user ID
func (rm *RevocationManager) lock(id string) *sync.Mutex {
	return &rm.locks[maphash.String(lockSeed, id)%uint64(len(rm.locks))]
}

// NewRevocationManager creates a new revocation manager
func NewRevocationManager(backend RevocationBackend) *RevocationManager {
	if backend == nil {
		backend = NewMemoryRevocationBackend()
	}
	return &RevocationManager{
		backend: backend,
	}
}

// RevokeToken revokes a specific token
func (rm *RevocationManager) RevokeToken(tokenID string, expiresAt time.Time) error {
	if tokenID == "" {
		return ErrInvalidTokenID
	}

	mutex := rm.lock(tokenID)
	mutex.Lock()
	defer mutex.Unlock()

	// Check if already revoked; atomic backends do it again in RevokeToken
	if rm.backend.IsTokenRevoked(tokenID) {
		return ErrTokenAlreadyRevoked
	}

	return rm.backend.RevokeToken(tokenID, expiresAt)
}

// trackUserTokenLimit tracks a token unless the user already has maxTokens active tokens
func (rm *RevocationManager) trackUserTokenLimit(userID, tokenID string, expiresAt time.Time, maxTokens int) (bool, error) {
	if backend, ok := rm.backend.(SessionLimitBackend); ok {
		return backend.TrackUserTokenLimit(userID, tokenID, expiresAt, maxTokens)
	}

	mutex := rm.lock(userID)
	mutex.Lock()
	defer mutex.Unlock()
	if len(rm.backend.GetUserTokens(userID)) >= maxTokens {
		return false, nil
	}
	rm.backend.TrackUserToken(userID, tokenID, expiresAt)
	return true, nil
}

// IsTokenRevoked checks if a token is revoked
func (rm *RevocationManager) IsTokenRevoked(tokenID string) bool {
	if tokenID == "" {
		return false
	}
	return rm.backend.IsTokenRevoked(tokenID)
}

// RevokeAllUserTokens revokes all tokens for a user issued before a specific time
func (rm *RevocationManager) RevokeAllUserTokens(userID string, issuedBefore time.Time) error {
	if userID == "" {
		return ErrInvalidTokenID
	}
	return rm.backend.RevokeAllUserTokens(userID, issuedBefore)
}

// IsUserRevoked checks if a token issued to a user at issuedAt was revoked by RevokeAllUserTokens
// Always false if the backend does not implement UserRevocationBackend
func (rm *RevocationManager) IsUserRevoked(userID string, issuedAt time.Time) bool {
	backend, ok := rm.backend.(UserRevocationBackend)
	return ok && userID != "" && backend.IsUserRevoked(userID, issuedAt)
}

// CleanupExpired removes expired revocation entries
func (rm *RevocationManager) CleanupExpired() error {
	return rm.backend.CleanupExpired()
}

// GetRevokedTokens returns all revoked tokens for admin purposes
func (rm *RevocationManager) GetRevokedTokens() ([]RevokedToken, error) {
	return rm.backend.GetRevokedTokens()
}

// Close closes the revocation manager and backend
func (rm *RevocationManager) Close() error {
	if rm.backend != nil {
		return rm.backend.Close()
	}
	return nil
}
