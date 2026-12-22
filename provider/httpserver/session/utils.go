// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"crypto/rand"
	"encoding/base64"
)

// sessionIDBytes is the number of random bytes in a session ID
const sessionIDBytes = 128

// generateSessionID creates a random session ID
func generateSessionID() string {
	buf := make([]byte, sessionIDBytes)
	_, err := rand.Read(buf)
	if err != nil {
		panic(err)
	}
	return base64.URLEncoding.EncodeToString(buf)
}

// isSessionID returns true if id has the format of generateSessionID
func isSessionID(id string) bool {
	buf, err := base64.URLEncoding.DecodeString(id)
	return err == nil && len(buf) == sessionIDBytes
}

// GenerateSessionID creates a random session ID (public version for external use)
func GenerateSessionID() string {
	return generateSessionID()
}
