// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"encoding/gob"
	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/db"
	"github.com/oddbit-project/blueprint/provider/httpserver/session"
)

type authSession struct{}

// SessionIdentifier can be implemented by identities stored in a session, to provide AuthIdentity.ID
type SessionIdentifier interface {
	GetID() string
}

// NewAuthSession creates a new auth session
// gobIdentityTypes are optional identity types for user identity that need to be registered
// with gob() for correct serialization/deserialization
func NewAuthSession(gobIdentityTypes ...any) Provider {
	for _, v := range gobIdentityTypes {
		gob.Register(v)
	}

	// always register db.FV
	gob.Register(db.FV{})

	return &authSession{}
}

// CanAccess returns true if current session has a stored identity
func (i *authSession) CanAccess(c *gin.Context) bool {
	identity, exists := GetSessionIdentity(c)
	if !exists || identity == nil {
		return false
	}
	// the session ID is a credential, and is never used as the ID
	var id string
	if identifier, ok := identity.(SessionIdentifier); ok {
		id = identifier.GetID()
	}
	c.Set(ContextAuthIdentity, &AuthIdentity{
		Method: "session",
		ID:     id,
		Extra:  identity,
	})
	return true
}

func GetSessionIdentity(c *gin.Context) (any, bool) {
	sessionData, exists := c.Get(session.ContextSessionKey)
	if !exists {
		return nil, false
	}
	sess, ok := sessionData.(*session.SessionData)
	if !ok {
		return nil, false
	}
	return sess.GetIdentity()
}
