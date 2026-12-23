// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package mqtt

import (
	"bytes"
	"testing"

	zlog "github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const plaintextWarning174 = "password is sent in plaintext"

// logOutput174 returns what NewClient logs to the global logger
func logOutput174(t *testing.T, change func(*Config)) string {
	t.Helper()
	buf := &bytes.Buffer{}
	previous := zlog.Logger
	zlog.Logger = zlog.Output(buf)
	defer func() { zlog.Logger = previous }()

	cfg := NewConfig()
	cfg.Brokers = []string{"localhost:1883"}
	cfg.Username = "user"
	cfg.PasswordEnvVar = ""
	cfg.Password = "s3cret"
	change(cfg)
	_, err := NewClient(cfg)
	require.NoError(t, err)
	return buf.String()
}

func TestIssue174_PasswordWithoutTLSWarns(t *testing.T) {
	t.Run("password", func(t *testing.T) {
		out := logOutput174(t, func(*Config) {})
		assert.Contains(t, out, plaintextWarning174)
		assert.NotContains(t, out, "s3cret")
	})
	t.Run("environment variable", func(t *testing.T) {
		t.Setenv("ISSUE174_PASSWORD", "s3cret")
		out := logOutput174(t, func(c *Config) { c.Password, c.PasswordEnvVar = "", "ISSUE174_PASSWORD" })
		assert.Contains(t, out, plaintextWarning174)
	})
	t.Run("username in the broker address", func(t *testing.T) {
		out := logOutput174(t, func(c *Config) { c.Username, c.Brokers = "", []string{"user@localhost:1883"} })
		assert.Contains(t, out, plaintextWarning174)
	})
	t.Run("broker address", func(t *testing.T) {
		out := logOutput174(t, func(c *Config) {
			c.Username, c.Password = "", ""
			c.Brokers = []string{"localhost:1883", "user:s3cret@localhost:1884"}
		})
		assert.Contains(t, out, plaintextWarning174)
		assert.NotContains(t, out, "s3cret")
	})
}

func TestIssue174_GuardNoWarning(t *testing.T) {
	for name, change := range map[string]func(*Config){
		"tlsEnable":    func(c *Config) { c.TLSEnable = true },
		"protocol ssl": func(c *Config) { c.Protocol = "ssl" },
		"no password":  func(c *Config) { c.Password = "" },
		"no username":  func(c *Config) { c.Username = "" },
	} {
		assert.NotContains(t, logOutput174(t, change), plaintextWarning174, name)
	}
}
