// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"errors"
	"github.com/oddbit-project/blueprint/crypt/secure"
	"github.com/oddbit-project/blueprint/log"
	"github.com/oddbit-project/blueprint/provider/kv"
	"sync"
	"time"
)

// SessionStore defines the interface for session storage backends.
// Implement this interface to provide custom session storage (e.g. Redis, SQL).
type SessionStore interface {
	Get(id string) (*SessionData, error)
	Set(id string, session *SessionData) error
	Delete(id string) error
	Generate() (*SessionData, string)
	StartCleanup()
	Close()
}

// SessionUpdater is implemented by session stores that can save a session only if it still exists.
// With a store that does not implement it, a request in flight can restore a session deleted by a logout.
type SessionUpdater interface {
	// Update saves an existing session; returns ErrSessionNotFound if it does not exist
	Update(id string, session *SessionData) error
}

type Store struct {
	backend        kv.KV
	config         *Config
	stopCleanup    chan bool
	cleanupTicker  *time.Ticker
	cleanupMutex   sync.Mutex
	cleanupRunning bool
	logger         *log.Logger
	crypt          secure.AES256GCM
	marshaller     Marshaller
}

// NewStore creates session store
// if no backend is specified, a memory KV is used
func NewStore(config *Config, backend kv.KV, logger *log.Logger) (*Store, error) {
	if config == nil {
		config = NewConfig()
	}

	if err := config.Validate(); err != nil {
		return nil, err
	}

	if backend == nil {
		backend = kv.NewMemoryKV()
	}

	if logger == nil {
		logger = log.New("session-store")
	}

	// if key exists, activate encryption
	var enc secure.AES256GCM
	if !config.EncryptionKey.IsEmpty() {
		secret, err := config.EncryptionKey.Fetch()
		if err != nil {
			return nil, err
		}

		enc, err = secure.NewAES256GCM([]byte(secret))
		if err != nil {
			return nil, err
		}
	}

	return &Store{
		backend:      backend,
		config:       config,
		stopCleanup:  make(chan bool, 1),
		logger:       logger,
		cleanupMutex: sync.Mutex{},
		crypt:        enc,
		marshaller:   NewGobMarshaller(), // by default, use gob marshaller
	}, nil
}

// WithMarshaller uses a custom marshaller
func (s *Store) WithMarshaller(marshaller Marshaller) *Store {
	s.marshaller = marshaller
	return s
}

// Get retrieves a session from Client
func (s *Store) Get(id string) (*SessionData, error) {
	data, err := s.backend.Get(id)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, ErrSessionNotFound
	}

	// Decrypt the data, if necessary
	if s.crypt != nil {
		data, err = s.crypt.Decrypt(data)
		if err != nil {
			return nil, err
		}
	}

	// Deserialize the session
	var session *SessionData
	if session, err = s.marshaller.UnmarshalSession(data); err != nil {
		return nil, err
	}

	// Check if the session has expired
	now := time.Now()
	if now.Sub(session.Created) > time.Duration(s.config.ExpirationSeconds)*time.Second {
		_ = s.backend.Delete(id)
		return nil, ErrSessionExpired
	}

	// Check idle timeout
	if now.Sub(session.LastAccessed) > time.Duration(s.config.IdleTimeoutSeconds)*time.Second {
		_ = s.backend.Delete(id)
		return nil, ErrSessionExpired
	}

	// Update last accessed time
	err = s.Update(id, session)
	if errors.Is(err, ErrSessionNotFound) {
		// deleted since it was read, e.g. by a concurrent logout
		return nil, err
	}
	if err != nil {
		// Log the error but return the session anyway
		if s.logger != nil {
			s.logger.Error(err, "Failed to update session last accessed time")
		}
	}

	return session, nil
}

// Set saves a session, creating it if it does not exist
// To save a session that was loaded before, use Update
func (s *Store) Set(id string, session *SessionData) error {
	data, expiration, err := s.encode(session)
	if err != nil {
		return err
	}

	// Save with expiration
	return s.backend.SetTTL(id, data, expiration)
}

// Update saves a session only if it still exists, and returns ErrSessionNotFound otherwise, so a request
// that is still running cannot restore a session deleted by a logout
// The check is atomic if the backend implements kv.AtomicUpdater; with other backends, a session deleted
// between the check and the write is restored
func (s *Store) Update(id string, session *SessionData) error {
	data, expiration, err := s.encode(session)
	if err != nil {
		return err
	}

	if updater, ok := s.backend.(kv.AtomicUpdater); ok {
		updated, err := updater.SetXX(id, data, expiration)
		if err != nil {
			return err
		}
		if !updated {
			return ErrSessionNotFound
		}
		return nil
	}

	existing, err := s.backend.Get(id)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrSessionNotFound
	}
	return s.backend.SetTTL(id, data, expiration)
}

// encode updates the last accessed time and returns the serialized session and its ttl
func (s *Store) encode(session *SessionData) ([]byte, time.Duration, error) {
	// Update last accessed time
	session.LastAccessed = time.Now()

	// Serialize the session
	data, err := s.marshaller.MarshalSession(session)
	if err != nil {
		return nil, 0, err
	}

	// Calculate expiration time (use the smaller of expiration and IdleTimeout)
	expiration := time.Duration(s.config.ExpirationSeconds) * time.Second
	if time.Duration(s.config.IdleTimeoutSeconds)*time.Second < expiration {
		expiration = time.Duration(s.config.IdleTimeoutSeconds) * time.Second
	}

	// encrypt data if crypt is configured
	if s.crypt != nil {
		data, err = s.crypt.Encrypt(data)
		if err != nil {
			return nil, 0, err
		}
	}

	return data, expiration, nil
}

// Delete removes a session from Client
func (s *Store) Delete(id string) error {
	return s.backend.Delete(id)
}

// Generate creates a new session and returns its ID
func (s *Store) Generate() (*SessionData, string) {
	id := generateSessionID()
	session := &SessionData{
		Values:       make(map[string]any),
		LastAccessed: time.Now(),
		Created:      time.Now(),
		ID:           id,
	}

	return session, id
}

// StartCleanup starts a goroutine that calls the backend Prune() every CleanupIntervalSeconds;
// Prune is a no-op for backends that expire keys themselves (e.g. Redis)
func (s *Store) StartCleanup() {
	s.cleanupMutex.Lock()
	defer s.cleanupMutex.Unlock()

	if s.cleanupRunning {
		return
	}

	s.cleanupTicker = time.NewTicker(time.Duration(s.config.CleanupIntervalSeconds) * time.Second)
	s.cleanupRunning = true

	go func() {
		for {
			select {
			case <-s.cleanupTicker.C:
				err := s.backend.Prune()
				if s.logger != nil {
					if err != nil {
						s.logger.Error(err, "Failed to cleanup sessions")
					}
					s.logger.Debug("pruned expired sessions")
				}

			case <-s.stopCleanup:
				s.cleanupTicker.Stop()
				return
			}
		}
	}()
}

// StopCleanup stops the cleanup goroutine
func (s *Store) StopCleanup() {
	s.cleanupMutex.Lock()
	wasRunning := s.cleanupRunning
	s.cleanupRunning = false
	s.cleanupMutex.Unlock()

	// Signal outside the lock to avoid deadlock if the cleanup goroutine
	// is currently executing backend.Prune() (which may block)
	if wasRunning {
		s.stopCleanup <- true
	}
}

// Close closes the store
func (s *Store) Close() {
	s.StopCleanup()
	// Note: backend may require manual closing
}
