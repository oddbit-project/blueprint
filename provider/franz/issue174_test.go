// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package franz

import (
	"bytes"
	"testing"

	"github.com/oddbit-project/blueprint/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const plaintextWarning174 = "credentials are sent in plaintext"

// logOutput174 returns what the constructor of each client type logs
func logOutput174(t *testing.T, base BaseConfig) map[string]string {
	t.Helper()
	out := map[string]string{}
	run := func(name string, build func(l *log.Logger) (func(), error)) {
		buf := &bytes.Buffer{}
		closeFn, err := build(log.New("test").WithOutput(buf))
		require.NoError(t, err)
		closeFn()
		out[name] = buf.String()
	}
	run("producer", func(l *log.Logger) (func(), error) {
		p, err := NewProducer(&ProducerConfig{BaseConfig: base}, l)
		return func() { p.Close() }, err
	})
	run("consumer", func(l *log.Logger) (func(), error) {
		c, err := NewConsumer(&ConsumerConfig{BaseConfig: base, Topics: []string{"t"}}, l)
		return func() { c.Close() }, err
	})
	run("admin", func(l *log.Logger) (func(), error) {
		a, err := NewAdmin(&AdminConfig{BaseConfig: base}, l)
		return func() { a.Close() }, err
	})
	return out
}

func plainConfig174() BaseConfig {
	cfg := DefaultBaseConfig()
	cfg.Brokers = "localhost:9092"
	cfg.AuthType = AuthTypePlain
	cfg.Username = "user"
	cfg.Password = "s3cret"
	return cfg
}

func TestIssue174_PlainWithoutTLSWarns(t *testing.T) {
	for name, out := range logOutput174(t, plainConfig174()) {
		assert.Contains(t, out, plaintextWarning174, name)
		assert.NotContains(t, out, "s3cret", name)
	}
}

func TestIssue174_GuardNoWarning(t *testing.T) {
	withTLS := plainConfig174()
	withTLS.TLSEnable = true
	scram := plainConfig174()
	scram.AuthType = AuthTypeScram256
	none := plainConfig174()
	none.AuthType = AuthTypeNone
	for i, cfg := range []BaseConfig{withTLS, scram, none} {
		for name, out := range logOutput174(t, cfg) {
			assert.NotContains(t, out, plaintextWarning174, "%s %d", name, i)
		}
	}
}
