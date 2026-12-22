// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package etcd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncryptionRequiresKey(t *testing.T) {
	cfg := DefaultConfig().WithEncryption(nil)
	assert.ErrorIs(t, cfg.Validate(), ErrMissingEncryptionKey)
	client, err := NewClient(cfg)
	assert.ErrorIs(t, err, ErrMissingEncryptionKey)
	assert.Nil(t, client)
}

func TestValuesAreBoundToTheirKey(t *testing.T) {
	newClient := func(requireBinding bool) *Client {
		cfg := DefaultConfig().WithEncryption([]byte("key"))
		cfg.RequireKeyBinding = requireBinding
		client, err := NewClient(cfg)
		require.NoError(t, err)
		t.Cleanup(func() { _ = client.Close() })
		return client
	}
	client, strict := newClient(false), newClient(true)

	bound, err := client.PrepareKeyValue("/a", []byte("value"))
	require.NoError(t, err)
	for _, c := range []*Client{client, strict} {
		value, err := c.DecodeKeyValue("/a", bound)
		require.NoError(t, err)
		assert.Equal(t, "value", string(value))
		_, err = c.DecodeKeyValue("/b", bound)
		assert.Error(t, err)
		// without its prefix, the value must not pass as one in the older format
		_, err = c.DecodeKeyValue("/b", bound[len(boundValuePrefix):])
		assert.Error(t, err)
		_, err = c.DecodeValue(bound)
		assert.ErrorIs(t, err, ErrValueBoundToKey)
	}

	unbound, err := client.PrepareValue([]byte("old"))
	require.NoError(t, err)
	value, err := client.DecodeKeyValue("/a", unbound)
	require.NoError(t, err)
	assert.Equal(t, "old", string(value))
	_, err = strict.DecodeKeyValue("/a", unbound)
	assert.ErrorIs(t, err, ErrValueNotBound)
}
