// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package kv

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMemoryKVNoExpiry(t *testing.T) {
	tests := []struct {
		name string
		set  func(k KV) error
	}{
		{"Set", func(k KV) error { return k.Set("key", []byte("value")) }},
		{"SetTTL zero", func(k KV) error { return k.SetTTL("key", []byte("value"), 0) }},
		{"SetTTL negative", func(k KV) error { return k.SetTTL("key", []byte("value"), -time.Second) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewMemoryKV()
			require.NoError(t, tt.set(store))

			v, err := store.Get("key")
			require.NoError(t, err)
			assert.Equal(t, []byte("value"), v)

			require.NoError(t, store.Prune())
			v, err = store.Get("key")
			require.NoError(t, err)
			assert.Equal(t, []byte("value"), v)
		})
	}
}

func TestMemoryKVExpiry(t *testing.T) {
	store := NewMemoryKV()
	require.NoError(t, store.SetTTL("short", []byte("a"), time.Millisecond))
	require.NoError(t, store.SetTTL("long", []byte("b"), time.Hour))
	time.Sleep(5 * time.Millisecond)

	v, err := store.Get("short")
	require.NoError(t, err)
	assert.Nil(t, v)

	v, err = store.Get("long")
	require.NoError(t, err)
	assert.Equal(t, []byte("b"), v)
}

func TestMemoryKVPrune(t *testing.T) {
	store := NewMemoryKV()
	require.NoError(t, store.SetTTL("short", []byte("a"), time.Millisecond))
	require.NoError(t, store.SetTTL("long", []byte("b"), time.Hour))
	time.Sleep(5 * time.Millisecond)

	require.NoError(t, store.Prune())
	mkv := store.(*memkv)
	assert.NotContains(t, mkv.data, "short")
	assert.Contains(t, mkv.data, "long")
}

// TestMemoryKVConcurrentGetExpired must be run with -race: Get deletes expired keys
func TestMemoryKVConcurrentGetExpired(t *testing.T) {
	store := NewMemoryKV()
	const keys = 100
	for i := 0; i < keys; i++ {
		require.NoError(t, store.SetTTL(fmt.Sprintf("k%d", i), []byte("v"), time.Nanosecond))
	}
	time.Sleep(time.Millisecond)

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < keys; i++ {
				v, err := store.Get(fmt.Sprintf("k%d", i))
				assert.NoError(t, err)
				assert.Nil(t, v)
			}
		}()
	}
	wg.Wait()
}

// TestMemoryKVPruneKeepsResetKeys checks Prune never removes a key re-set with a fresh TTL while pruning
func TestMemoryKVPruneKeepsResetKeys(t *testing.T) {
	const keys = 20000
	for round := 0; round < 20; round++ {
		store := NewMemoryKV()
		for i := 0; i < keys; i++ {
			require.NoError(t, store.SetTTL(fmt.Sprintf("k%d", i), []byte("old"), time.Nanosecond))
		}
		time.Sleep(time.Millisecond)

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			assert.NoError(t, store.Prune())
		}()
		go func() {
			defer wg.Done()
			for i := keys - 1; i >= 0; i-- {
				assert.NoError(t, store.SetTTL(fmt.Sprintf("k%d", i), []byte("new"), time.Hour))
			}
		}()
		wg.Wait()

		missing := 0
		for i := 0; i < keys; i++ {
			v, err := store.Get(fmt.Sprintf("k%d", i))
			require.NoError(t, err)
			if v == nil {
				missing++
			}
		}
		require.Zero(t, missing, "round %d: Prune deleted re-set keys", round)
	}
}

func TestMemoryKVSetNX(t *testing.T) {
	store := NewMemoryKV()
	setter, ok := store.(AtomicSetter)
	require.True(t, ok, "memory KV must implement AtomicSetter")

	tests := []struct {
		name  string
		setup func()
		key   string
		ttl   time.Duration
		want  bool
	}{
		{"new key", func() {}, "a", time.Hour, true},
		{"existing key", func() {}, "a", time.Hour, false},
		{"existing key without expiry", func() { _ = store.Set("b", []byte("x")) }, "b", time.Hour, false},
		{"expired key", func() {
			_ = store.SetTTL("c", []byte("x"), time.Nanosecond)
			time.Sleep(time.Millisecond)
		}, "c", time.Hour, true},
		{"new key no expiry", func() {}, "d", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup()
			ok, err := setter.SetNX(tt.key, []byte("1"), tt.ttl)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ok)
		})
	}
}

func TestMemoryKVSetXX(t *testing.T) {
	store := NewMemoryKV()
	updater, ok := store.(AtomicUpdater)
	require.True(t, ok, "memory KV must implement AtomicUpdater")

	require.NoError(t, store.Set("a", []byte("old")))
	require.NoError(t, store.SetTTL("expired", []byte("old"), time.Nanosecond))
	time.Sleep(time.Millisecond)

	for key, want := range map[string]bool{"a": true, "missing": false, "expired": false} {
		updated, err := updater.SetXX(key, []byte("new"), time.Hour)
		require.NoError(t, err)
		assert.Equal(t, want, updated, key)
		v, err := store.Get(key)
		require.NoError(t, err)
		if want {
			assert.Equal(t, []byte("new"), v, key)
		} else {
			assert.Nil(t, v, key)
		}
	}
}

func TestMemoryKVSetNXConcurrent(t *testing.T) {
	setter := NewMemoryKV().(AtomicSetter)
	var wg sync.WaitGroup
	var mx sync.Mutex
	success := 0
	for g := 0; g < 50; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := setter.SetNX("nonce", []byte("1"), time.Hour)
			assert.NoError(t, err)
			if ok {
				mx.Lock()
				success++
				mx.Unlock()
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, 1, success)
}

func TestMemoryKVCompareAndSwap(t *testing.T) {
	store := NewMemoryKV()
	swapper := store.(AtomicSwapper)

	swapped, err := swapper.CompareAndSwap("k", nil, []byte("new"), time.Hour)
	assert.NoError(t, err)
	assert.False(t, swapped, "missing key")

	assert.NoError(t, store.SetTTL("expired", []byte("old"), time.Nanosecond))
	time.Sleep(time.Millisecond)
	swapped, err = swapper.CompareAndSwap("expired", []byte("old"), []byte("new"), time.Hour)
	assert.NoError(t, err)
	assert.False(t, swapped, "expired key")

	assert.NoError(t, store.SetTTL("k", []byte("old"), time.Hour))
	swapped, err = swapper.CompareAndSwap("k", []byte("other"), []byte("new"), time.Hour)
	assert.NoError(t, err)
	assert.False(t, swapped, "different value")

	swapped, err = swapper.CompareAndSwap("k", []byte("old"), []byte("new"), time.Hour)
	assert.NoError(t, err)
	assert.True(t, swapped)
	v, err := store.Get("k")
	assert.NoError(t, err)
	assert.Equal(t, []byte("new"), v)
}
