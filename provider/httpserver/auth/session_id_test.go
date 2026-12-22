// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/oddbit-project/blueprint/provider/httpserver/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type identityWithID struct{ Name string }

func (i identityWithID) GetID() string { return i.Name }

func TestSessionIdentityDoesNotExposeSessionID(t *testing.T) {
	for want, stored := range map[string]any{"": "alice", "bob": identityWithID{Name: "bob"}} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		sess := &session.SessionData{ID: "secret-session-id", Values: map[string]any{}}
		sess.SetIdentity(stored)
		c.Set(session.ContextSessionKey, sess)

		require.True(t, NewAuthSession().CanAccess(c))
		identity, ok := GetAuthIdentity(c)
		require.True(t, ok)
		assert.Equal(t, want, identity.ID)
		assert.Equal(t, stored, identity.Extra)
	}
}
