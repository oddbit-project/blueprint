// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package kafka

import (
	"bytes"
	"testing"

	"github.com/oddbit-project/blueprint/crypt/secure"
	"github.com/oddbit-project/blueprint/log"
	tlsProvider "github.com/oddbit-project/blueprint/provider/tls"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const plaintextWarning174 = "credentials are sent in plaintext"

// logOutput174 returns what the constructor of each client type logs
func logOutput174(t *testing.T, authType string, tls bool) map[string]string {
	t.Helper()
	out := map[string]string{}
	credential := secure.DefaultCredentialConfig{Password: "s3cret"}
	clientTLS := tlsProvider.ClientConfig{TLSEnable: tls}

	buf := &bytes.Buffer{}
	_, err := NewProducer(&ProducerConfig{Brokers: "localhost:9092", Topic: "t", AuthType: authType, Username: "user",
		DefaultCredentialConfig: credential, ClientConfig: clientTLS}, log.New("test").WithOutput(buf))
	require.NoError(t, err)
	out["producer"] = buf.String()

	buf = &bytes.Buffer{}
	_, err = NewConsumer(&ConsumerConfig{Brokers: "localhost:9092", Topic: "t", AuthType: authType, Username: "user",
		DefaultCredentialConfig: credential, ClientConfig: clientTLS}, log.New("test").WithOutput(buf))
	require.NoError(t, err)
	out["consumer"] = buf.String()

	buf = &bytes.Buffer{}
	_, err = NewAdmin(&AdminConfig{Brokers: "localhost:9092", AuthType: authType, Username: "user",
		DefaultCredentialConfig: credential, ClientConfig: clientTLS}, log.New("test").WithOutput(buf))
	require.NoError(t, err)
	out["admin"] = buf.String()
	return out
}

func TestIssue174_PlainWithoutTLSWarns(t *testing.T) {
	for name, out := range logOutput174(t, AuthTypePlain, false) {
		assert.Contains(t, out, plaintextWarning174, name)
		assert.NotContains(t, out, "s3cret", name)
	}
}

func TestIssue174_GuardNoWarning(t *testing.T) {
	for name, out := range logOutput174(t, AuthTypePlain, true) {
		assert.NotContains(t, out, plaintextWarning174, name)
	}
	for _, authType := range []string{AuthTypeNone, AuthTypeScram256} {
		for name, out := range logOutput174(t, authType, false) {
			assert.NotContains(t, out, plaintextWarning174, "%s %s", authType, name)
		}
	}
}
