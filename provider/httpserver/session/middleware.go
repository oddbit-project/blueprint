// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/log"
	"github.com/oddbit-project/blueprint/provider/kv"
	"net/http"
	"strings"
)

// Manager manages sessions and provides middleware for Gin
type Manager struct {
	store  SessionStore
	config *Config
	logger *log.Logger
}

type ManagerOpt func(*Manager) error

func ManagerWithStore(store SessionStore) ManagerOpt {
	return func(sessionManager *Manager) error {
		sessionManager.store = store
		return nil
	}
}

func ManagerWithLogger(log *log.Logger) ManagerOpt {
	return func(sessionManager *Manager) error {
		sessionManager.logger = log
		return nil
	}
}

// NewManager creates a new session manager
func NewManager(config *Config, opts ...ManagerOpt) (*Manager, error) {
	manager := &Manager{
		store:  nil,
		config: config,
		logger: nil,
	}

	for _, opt := range opts {
		if err := opt(manager); err != nil {
			return nil, err
		}
	}

	if manager.config == nil {
		manager.config = NewConfig()
	}

	if manager.logger == nil {
		manager.logger = log.New("session-manager")
	}

	if manager.store == nil {
		var err error
		manager.store, err = NewStore(manager.config, kv.NewMemoryKV(), manager.logger)
		if err != nil {
			return nil, err
		}
	}

	// Start the cleanup goroutine
	manager.store.StartCleanup()

	return manager, nil
}

// Middleware returns a Gin middleware for session management
func (m *Manager) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		var session *SessionData
		var sessionID string
		var err error

		// Try to get the session ID from the cookie
		cookie, err := c.Cookie(m.config.CookieName)
		if err == nil && cookie != "" {
			// the ID can become a key of the store, and must not keep the whole Cookie header in memory
			cookie = strings.Clone(cookie)
			// Cookie exists, try to get the session
			session, err = m.store.Get(cookie)
			switch {
			case err == nil:
				// Session found, set it to the context
				sessionID = cookie
			case !errors.Is(err, ErrSessionNotFound) && !errors.Is(err, ErrSessionExpired):
				// Unreadable (tampered, wrong key, corrupt) or backend failure. Warn, not
				// error: a client can cause it (e.g. a cookie naming another key in a
				// shared Redis DB). The session ID is a bearer secret and is not logged.
				m.logger.Warn("Failed to read session, starting a new one", map[string]interface{}{"error": err.Error()})
			}
		}

		// If no valid session was found, create a new one
		if session == nil {
			session, sessionID = m.store.Generate()

			// Save the session
			err = m.store.Set(sessionID, session)
			if err != nil {
				// Log error but proceed
				m.logger.Error(err, "Failed to save session")
			}

			// Set the cookie
			m.setSessionCookie(c, sessionID)
		}

		// Store the session and its ID in the context
		c.Set(ContextSessionKey, session)
		c.Set(ContextSessionIDKey, sessionID)

		// Process the request
		c.Next()

		// Read the current session ID (may have been updated by Regenerate)
		currentID := sessionID
		if id, exists := c.Get(ContextSessionIDKey); exists {
			if s, ok := id.(string); ok {
				currentID = s
			}
		}

		// After the request is processed, save any changes to the session
		modifiedSession, exists := c.Get(ContextSessionKey)
		if exists && modifiedSession != nil {
			// Update the session in the store, unless it was deleted meanwhile (e.g. by a concurrent logout)
			if s, ok := modifiedSession.(*SessionData); ok {
				if err := m.saveExisting(currentID, s); err != nil && !errors.Is(err, ErrSessionNotFound) {
					m.logger.Error(err, "Failed to save session after request")
				}
			}
		} else {
			// session does not exist, delete the session
			_ = m.store.Delete(currentID)
		}
	}
}

// saveExisting saves a session without restoring a deleted one, if the store supports it
func (m *Manager) saveExisting(id string, session *SessionData) error {
	if updater, ok := m.store.(SessionUpdater); ok {
		return updater.Update(id, session)
	}
	return m.store.Set(id, session)
}

// setSessionCookie sets the session cookie on the response
func (m *Manager) setSessionCookie(c *gin.Context, sessionID string) {
	c.SetSameSite(http.SameSite(m.config.SameSite))
	c.SetCookie(
		m.config.CookieName,
		sessionID,
		m.config.ExpirationSeconds,
		m.config.Path,
		m.config.Domain,
		m.config.Secure,
		m.config.HttpOnly,
	)
}

// Get returns the session from the context
func Get(c *gin.Context) *SessionData {
	if val, exists := c.Get(ContextSessionKey); exists {
		if session, ok := val.(*SessionData); ok {
			return session
		}
	}
	return nil
}

// Regenerate regenerates the session ID to prevent session fixation
func (m *Manager) Regenerate(c *gin.Context) {
	// Get the current session
	oldSession := Get(c)
	if oldSession == nil {
		return
	}

	oldID := m.currentID(c)

	// Delete the old session, taking over changes made by other requests since it was loaded, such as a logout.
	// If that fails, its values may be out of date and are not carried over
	if err := m.consume(oldID, oldSession); err != nil {
		oldSession.Values = make(map[string]any)
		if !errors.Is(err, ErrSessionNotFound) {
			m.logger.Error(err, "Failed to read session to regenerate, starting an empty one")
			if err = m.store.Delete(oldID); err != nil {
				m.logger.Error(err, "Failed to delete the old session")
			}
		}
	}

	// Create a new session with the same data
	newSession, newSessionID := m.store.Generate()
	newSession.Values = oldSession.Values

	// Save the new session
	if err := m.store.Set(newSessionID, newSession); err != nil {
		m.logger.Error(err, "Failed to save regenerated session")
	}

	// Set the new session and ID in context
	c.Set(ContextSessionKey, newSession)
	c.Set(ContextSessionIDKey, newSessionID)

	// Set the new cookie
	m.setSessionCookie(c, newSessionID)
}

// consume updates session with the changes made by other requests, and deletes it from the store
func (m *Manager) consume(id string, session *SessionData) error {
	if store, ok := m.store.(*Store); ok {
		return store.consume(id, session)
	}
	if updater, ok := m.store.(SessionUpdater); ok {
		if err := updater.Update(id, session); err != nil {
			return err
		}
	}
	return m.store.Delete(id)
}

// currentID returns the ID of the session loaded by the middleware, or the cookie if the middleware did not run
func (m *Manager) currentID(c *gin.Context) string {
	if id := c.GetString(ContextSessionIDKey); id != "" {
		return id
	}
	cookie, _ := c.Cookie(m.config.CookieName)
	return cookie
}

// Clear removes the session
func (m *Manager) Clear(c *gin.Context) {
	// Delete the session from the store
	if id := m.currentID(c); id != "" {
		_ = m.store.Delete(id)
	}

	// Clear the cookie
	c.SetSameSite(http.SameSite(m.config.SameSite))
	c.SetCookie(
		m.config.CookieName,
		"",
		-1, // Expire immediately
		m.config.Path,
		m.config.Domain,
		m.config.Secure,
		m.config.HttpOnly,
	)

	// Remove from context
	c.Set(ContextSessionKey, nil)
}

// Shutdown gracefully stops the session Manager
func (m *Manager) Shutdown() {
	m.store.Close()
}
