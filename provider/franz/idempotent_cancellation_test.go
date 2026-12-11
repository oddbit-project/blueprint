// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package franz

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

func idempotentCancellationProducer(t *testing.T, mutate func(*ProducerConfig)) *Producer {
	t.Helper()
	cfg := DefaultProducerConfig()
	cfg.Brokers = "localhost:9092"
	cfg.DefaultTopic = "t"
	mutate(cfg)
	p, err := NewProducer(cfg, nil)
	require.NoError(t, err)
	t.Cleanup(p.Close)
	return p
}

func TestAllowIdempotentProduceCancellation_MapsToKgo(t *testing.T) {
	p := idempotentCancellationProducer(t, func(c *ProducerConfig) {
		c.Idempotent = true
		c.AllowIdempotentProduceCancellation = true
	})
	assert.Equal(t, true, p.Client().OptValue(kgo.AllowIdempotentProduceCancellation))
}

func TestAllowIdempotentProduceCancellation_UnsetStaysOff(t *testing.T) {
	p := idempotentCancellationProducer(t, func(c *ProducerConfig) { c.Idempotent = true })
	assert.Equal(t, false, p.Client().OptValue(kgo.AllowIdempotentProduceCancellation))
}

func TestAllowIdempotentProduceCancellation_RejectedWithTransactionalID(t *testing.T) {
	cfg := DefaultProducerConfig()
	cfg.Brokers = "localhost:9092"
	cfg.Idempotent = true
	cfg.TransactionalID = "tx"
	cfg.AllowIdempotentProduceCancellation = true
	assert.ErrorIs(t, cfg.Validate(), ErrIdempotentCancellationWithTransaction)
}

func TestAllowIdempotentProduceCancellation_TransactionalIDAloneStillValid(t *testing.T) {
	cfg := DefaultProducerConfig()
	cfg.Brokers = "localhost:9092"
	cfg.Idempotent = true
	cfg.TransactionalID = "tx"
	assert.NoError(t, cfg.Validate())
}
