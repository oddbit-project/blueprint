// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package franz

import (
	"context"
	"errors"
	"math"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

func issue147Producer(t *testing.T, brokers string, mutate func(*ProducerConfig)) *Producer {
	t.Helper()
	cfg := DefaultProducerConfig()
	cfg.Brokers = brokers
	cfg.DefaultTopic = "t"
	mutate(cfg)
	p, err := NewProducer(cfg, nil)
	require.NoError(t, err)
	t.Cleanup(p.Close)
	return p
}

func TestIssue147_RecordDeliveryTimeoutMapsToKgo(t *testing.T) {
	p := issue147Producer(t, "localhost:9092", func(c *ProducerConfig) { c.RecordDeliveryTimeout = 7 })
	assert.Equal(t, 7*time.Second, p.Client().OptValue(kgo.RecordDeliveryTimeout))
}

func TestIssue147_RecordDeliveryTimeoutUnsetStaysZero(t *testing.T) {
	p := issue147Producer(t, "localhost:9092", func(c *ProducerConfig) {})
	assert.Equal(t, time.Duration(0), p.Client().OptValue(kgo.RecordDeliveryTimeout))
}

func TestIssue147_RecordDeliveryTimeoutNegativeIgnored(t *testing.T) {
	p := issue147Producer(t, "localhost:9092", func(c *ProducerConfig) { c.RecordDeliveryTimeout = -1 })
	assert.Equal(t, time.Duration(0), p.Client().OptValue(kgo.RecordDeliveryTimeout))
}

func TestIssue147_RecordDeliveryTimeoutWithIdempotent(t *testing.T) {
	p := issue147Producer(t, "localhost:9092", func(c *ProducerConfig) {
		c.Idempotent = true
		c.RecordDeliveryTimeout = 3
	})
	assert.Equal(t, 3*time.Second, p.Client().OptValue(kgo.RecordDeliveryTimeout))
}

func TestIssue147_RecordRetriesMapsToKgo(t *testing.T) {
	p := issue147Producer(t, "localhost:9092", func(c *ProducerConfig) { c.RecordRetries = 4 })
	assert.Equal(t, int64(4), p.Client().OptValue(kgo.RecordRetries))
}

func TestIssue147_RecordRetriesUnsetStaysDefault(t *testing.T) {
	p := issue147Producer(t, "localhost:9092", func(c *ProducerConfig) { c.RecordRetries = 0 })
	assert.Equal(t, int64(math.MaxInt64), p.Client().OptValue(kgo.RecordRetries))
}

func TestIssue147_ProduceRequestTimeoutMapsToKgo(t *testing.T) {
	p := issue147Producer(t, "localhost:9092", func(c *ProducerConfig) { c.ProduceRequestTimeout = 25 })
	assert.Equal(t, 25*time.Second, p.Client().OptValue(kgo.ProduceRequestTimeout))
}

func TestIssue147_ProduceRequestTimeoutUnsetStaysDefault(t *testing.T) {
	p := issue147Producer(t, "localhost:9092", func(c *ProducerConfig) {})
	assert.Equal(t, 10*time.Second, p.Client().OptValue(kgo.ProduceRequestTimeout))
}

func TestIssue147_ProduceToUnreachableBrokerEndsOnRecordDeliveryTimeout(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()
	require.NoError(t, l.Close())

	p := issue147Producer(t, addr, func(c *ProducerConfig) { c.RecordDeliveryTimeout = 5 })

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	results, err := p.Produce(ctx, &Record{Value: []byte("v")})
	elapsed := time.Since(start)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.False(t, errors.Is(results[0].Err, context.DeadlineExceeded), "got the caller's deadline: %v", results[0].Err)
	assert.ErrorIs(t, results[0].Err, kgo.ErrRecordTimeout)
	assert.Less(t, elapsed, 15*time.Second)
}
