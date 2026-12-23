// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"bytes"
	"errors"
	"github.com/oddbit-project/blueprint/crypt/secure"
	"github.com/oddbit-project/blueprint/log"
	"github.com/oddbit-project/blueprint/provider/kv"
	"maps"
	"reflect"
	"sync"
	"time"
)

// maxUpdateAttempts limits the retries of Store.Update when other requests keep changing the session
const maxUpdateAttempts = 50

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
	// Update saves an existing session; returns ErrSessionNotFound if it does not exist. It should save only the
	// values that changed since the session was loaded, so that a concurrent DeleteIdentity is not undone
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
	anonymous      *anonymousSessions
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
		anonymous:    newAnonymousSessions(config.MaxAnonymousSessions),
	}, nil
}

// WithMarshaller uses a custom marshaller
func (s *Store) WithMarshaller(marshaller Marshaller) *Store {
	s.marshaller = marshaller
	return s
}

// Get retrieves a session from Client
// The ID comes from the client: one without the format of a session ID may name an unrelated key in a shared
// backend, and is reported as not found
func (s *Store) Get(id string) (*SessionData, error) {
	if !isSessionID(id) {
		return nil, ErrSessionNotFound
	}
	data, err := s.load(id)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, ErrSessionNotFound
	}

	session, err := s.decode(data)
	if err != nil {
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

// load reads a stored session, and returns nil if it does not exist or is being evicted
func (s *Store) load(id string) ([]byte, error) {
	data, err := s.backend.Get(id)
	if err != nil || bytes.Equal(data, evicted) {
		return nil, err
	}
	return data, nil
}

// Set saves a session, creating it if it does not exist
// To save a session that was loaded before, use Update
// The number of stored sessions without an identity is limited: when there are too many, the least recently used is
// deleted
func (s *Store) Set(id string, session *SessionData) error {
	data, expiration, err := s.encode(session)
	if err != nil {
		return err
	}

	// Save with expiration
	if err = s.backend.SetTTL(id, data, expiration); err != nil {
		return err
	}
	session.raw = data
	s.limitAnonymous(id, session)
	return nil
}

// Update saves the values changed since the session was loaded, if it still exists, and returns
// ErrSessionNotFound otherwise. Values changed meanwhile by other requests are kept and copied to session, so a
// request that is still running cannot restore a session deleted by a logout, nor an identity removed by one.
// A session that was not loaded or saved by the Store replaces the stored one.
// The operation is atomic if the backend implements kv.AtomicSwapper. With other backends, a change made
// between the read and the write is lost, and so is a deletion unless they implement kv.AtomicUpdater
func (s *Store) Update(id string, session *SessionData) error {
	if err := s.update(id, session); err != nil {
		return err
	}
	s.limitAnonymous(id, session)
	return nil
}

func (s *Store) update(id string, session *SessionData) error {
	if session.raw == nil {
		return s.replace(id, session)
	}

	merge, changed, err := s.merger(session)
	if err != nil {
		return err
	}
	swapper, atomic := s.backend.(kv.AtomicSwapper)

	// the first attempt expects the session to be as it was loaded, and needs no read
	current := session.raw
	for attempt := 0; attempt < maxUpdateAttempts; attempt++ {
		if attempt > 0 || !atomic {
			if current, err = s.load(id); err != nil {
				return err
			}
			if current == nil {
				return ErrSessionNotFound
			}
		}
		merged, err := merge(current)
		if err != nil {
			return err
		}

		if !atomic {
			if err = s.replace(id, merged); err != nil {
				return err
			}
		} else if attempt == 0 || changed {
			data, expiration, err := s.encode(merged)
			if err != nil {
				return err
			}
			swapped, err := swapper.CompareAndSwap(id, current, data, expiration)
			if err != nil {
				return err
			}
			if !swapped {
				continue
			}
			merged.raw = data
		} else {
			// nothing to save, and the request that changed the session has just refreshed it
			merged.raw = current
		}
		*session = *merged
		return nil
	}
	return ErrSessionConflict
}

// merger returns a function that decodes a stored session and applies to it the changes made to session since it
// was loaded, and whether there are any
func (s *Store) merger(session *SessionData) (func(stored []byte) (*SessionData, error), bool, error) {
	base, err := s.decode(session.raw)
	if err != nil {
		return nil, false, err
	}
	changed, removed := diffValues(base.Values, session.Values)
	_, hadIdentity := base.Values[SessionIdentityKey]
	createdChanged := !session.Created.Equal(base.Created)

	merge := func(stored []byte) (*SessionData, error) {
		merged, err := s.decode(stored)
		if err != nil {
			return nil, err
		}
		if merged.Values == nil {
			merged.Values = make(map[string]any)
		}
		_, hasIdentity := merged.Values[SessionIdentityKey]
		maps.Copy(merged.Values, changed)
		for _, key := range removed {
			delete(merged.Values, key)
		}
		if hadIdentity && !hasIdentity {
			// logged out meanwhile; a changed identity must not log the user in again
			delete(merged.Values, SessionIdentityKey)
		}
		if createdChanged {
			merged.Created = session.Created
		}
		return merged, nil
	}
	return merge, len(changed)+len(removed) > 0 || createdChanged, nil
}

// consume deletes a session from the backend, and updates session with the changes made by other requests. The
// changes made to session are not saved: its values, such as a new identity, must not be stored under this ID.
// If the backend implements kv.AtomicSwapper, no change made by another request is lost in between
func (s *Store) consume(id string, session *SessionData) error {
	if session.raw == nil {
		return s.Delete(id)
	}
	merge, _, err := s.merger(session)
	if err != nil {
		return err
	}
	swapper, atomic := s.backend.(kv.AtomicSwapper)
	// there is no compare-and-delete: empty the session if it is unchanged, then delete it
	empty, expiration, err := s.encode(&SessionData{ID: session.ID, Created: session.Created})
	if err != nil {
		return err
	}

	current := session.raw
	for attempt := 0; attempt < maxUpdateAttempts; attempt++ {
		if attempt > 0 || !atomic {
			if current, err = s.load(id); err != nil {
				return err
			}
			if current == nil {
				return ErrSessionNotFound
			}
		}
		merged, err := merge(current)
		if err != nil {
			return err
		}
		if atomic {
			swapped, err := swapper.CompareAndSwap(id, current, empty, expiration)
			if err != nil {
				return err
			}
			if !swapped {
				continue
			}
		}
		if err = s.Delete(id); err != nil {
			return err
		}
		*session = *merged
		return nil
	}
	return ErrSessionConflict
}

// replace saves a session only if it still exists, and returns ErrSessionNotFound otherwise
func (s *Store) replace(id string, session *SessionData) error {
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
		session.raw = data
		return nil
	}

	existing, err := s.backend.Get(id)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrSessionNotFound
	}
	if err = s.backend.SetTTL(id, data, expiration); err != nil {
		return err
	}
	session.raw = data
	return nil
}

// diffValues returns the values that were set or changed from base to current, and the keys that were removed
func diffValues(base, current map[string]any) (map[string]any, []string) {
	changed := make(map[string]any)
	for key, value := range current {
		if old, ok := base[key]; !ok || !reflect.DeepEqual(old, value) {
			changed[key] = value
		}
	}
	var removed []string
	for key := range base {
		if _, ok := current[key]; !ok {
			removed = append(removed, key)
		}
	}
	return changed, removed
}

// decode decrypts, if necessary, and deserializes a stored session
func (s *Store) decode(data []byte) (*SessionData, error) {
	raw := data
	if s.crypt != nil {
		var err error
		if data, err = s.crypt.Decrypt(data); err != nil {
			return nil, err
		}
	}
	session, err := s.marshaller.UnmarshalSession(data)
	if err != nil {
		return nil, err
	}
	session.raw = raw
	return session, nil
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
// An ID without the format of a session ID is ignored, see Get
func (s *Store) Delete(id string) error {
	if !isSessionID(id) {
		return nil
	}
	s.anonymous.forget(id)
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
