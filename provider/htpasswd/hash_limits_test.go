// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package htpasswd

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnsupportedHashIsNotPlaintext(t *testing.T) {
	for _, hash := range []string{"$6$abc$hash", "$5$abc$hash", "$2x$05$abc", "{SSHA}abc", "*", "!", "!!", "!$2y$05$abc", "!abcdefghijkl", "_J9..rasmBYk8r9AiWNc"} {
		assert.Equal(t, HashTypeUnknown, DetectHashType(hash), hash)
		assert.False(t, VerifyPassword(hash, hash), hash)
		_, err := HashPassword(hash, HashTypePlain)
		assert.Error(t, err, "a plaintext password that could never match must not be stored")
	}
	assert.True(t, VerifyPassword("plaintext", "plaintext"))
}

func TestMaxPasswordLength(t *testing.T) {
	longest := strings.Repeat("a", MaxPasswordLength)
	hash, err := HashPassword(longest, HashTypeApacheMD5)
	require.NoError(t, err)

	container := NewContainer()
	require.NoError(t, container.AddUser("bob", hash))
	ok, err := container.VerifyUser("bob", longest)
	require.NoError(t, err)
	assert.True(t, ok)

	_, err = container.VerifyUser("bob", longest+"a")
	assert.Error(t, err)
	assert.False(t, VerifyPassword(longest+"a", longest+"a"))
	_, err = HashPassword(longest+"a", HashTypeSHA256)
	assert.Error(t, err)
}
