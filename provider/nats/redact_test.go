// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedactURL(t *testing.T) {
	for url, expected := range map[string]string{
		"nats://localhost:4222":                 "nats://localhost:4222",
		"nats://h1:4222, tls://h2:4222":         "nats://h1:4222, tls://h2:4222",
		"nats://user:s3cret@h1:4222":            "nats://h1:4222",
		"nats://s3cret@h1:4222":                 "nats://h1:4222",
		"nats://u:s3cret@h1,tls://u:s3cret@h2":  "nats://h1,tls://h2",
		"nats://u:s3cret@h1,u:s3cret@h2":        "nats://h2",
		"nats://u:s3cret,s3cret@s3cret@h1:4222": "nats://h1:4222",
		"u:s3cret@h1:4222":                      "h1:4222",
	} {
		assert.Equal(t, expected, redactURL(url), url)
	}
}

func TestConnectFailureDoesNotLogCredentials(t *testing.T) {
	for _, url := range []string{"nats://user:s3cret@127.0.0.1:1", "nats://s3cret@127.0.0.1:1", "nats://user:s3cret%zz@127.0.0.1:1",
		"nats://user:s3cret/x@127.0.0.1:1", "nats://user:s3cret,x@127.0.0.1:1", "nats://user:s3cret#x@127.0.0.1:1"} {
		logger, buf := setupTestLogger(t)
		_, err := NewProducer(&ProducerConfig{URL: url, Subject: "s", AuthType: AuthTypeNone}, logger)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "s3cret")
		_, err = NewConsumer(&ConsumerConfig{URL: url, Subject: "s", AuthType: AuthTypeNone}, logger)
		require.Error(t, err)
		assert.Contains(t, buf.String(), "127.0.0.1:1")
		assert.NotContains(t, buf.String(), "s3cret")
	}
}
