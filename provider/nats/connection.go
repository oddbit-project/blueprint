// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/oddbit-project/blueprint/crypt/secure"
	tlsProvider "github.com/oddbit-project/blueprint/provider/tls"
)

// connectParams is the internal, shared set of inputs needed to open a NATS
// connection. Both the core-NATS consumer/producer and the JetStream clients
// build one of these and call connect().
type connectParams struct {
	URL      string
	Name     string
	AuthType string
	Username string
	Cred     secure.DefaultCredentialConfig
	TLS      tlsProvider.ClientConfig

	PingInterval uint // seconds
	MaxPingsOut  uint
	Timeout      uint // milliseconds
	DrainTimeout uint // milliseconds
}

// drainFlushTimeout is the fixed flush timeout nats.go applies when a draining
// connection moves from its subscriptions to its publishes
const drainFlushTimeout = 5 * time.Second

// serverURLs splits a comma-separated server list: entries are trimmed of spaces,
// and empty entries dropped.
func serverURLs(url string) []string {
	result := make([]string, 0)
	for _, u := range strings.Split(url, ",") {
		u = strings.TrimSpace(u)
		if len(u) > 0 {
			result = append(result, u)
		}
	}
	return result
}

// redactURL removes the user information from every entry of a server list, for logging. It also covers entries
// without a scheme and passwords that contain a comma, at the cost of dropping servers from the result
func redactURL(url string) string {
	parts := strings.Split(url, "://")
	for i, part := range parts {
		parts[i] = part[strings.LastIndex(part, "@")+1:]
	}
	return strings.Join(parts, "://")
}

// connect opens a NATS connection using the shared parameters. It transparently
// handles secure credential loading for AuthTypeBasic/Token and TLS wiring.
// The caller is responsible for logging; connect only returns errors.
//
// Credential hygiene note: the secure.Credential buffer is Clear'd before
// return, but by that point the plaintext has been copied into Go strings
// (opts.Password / opts.Token) and retained internally by nats.Conn. Go
// strings are immutable and cannot be zeroed, so the Clear() call is a
// best-effort reduction of the plaintext window rather than a guarantee.
// Fully eliminating the plaintext exposure would require using a callback-
// based auth mechanism on nats.Options which is not currently wired up.
func connect(p connectParams) (*nats.Conn, error) {
	var (
		credential *secure.Credential
		password   string
		err        error
	)

	switch p.AuthType {
	case AuthTypeBasic, AuthTypeToken:
		key, kerr := secure.GenerateKey()
		if kerr != nil {
			return nil, kerr
		}
		if credential, err = secure.CredentialFromConfig(p.Cred, key, true); err != nil {
			return nil, err
		}
		// Ensure the encrypted credential buffer is Clear'd on every return
		// path (including TLS errors and panics), not just the normal one.
		defer credential.Clear()
		if password, err = credential.Get(); err != nil {
			return nil, err
		}
	}

	opts := nats.GetDefaultOptions()
	opts.Servers = serverURLs(p.URL)
	opts.MaxReconnect = DefaultConnectRetry
	opts.ReconnectWait = DefaultTimeout
	opts.Name = p.Name

	switch p.AuthType {
	case AuthTypeBasic:
		opts.User = p.Username
		opts.Password = password
	case AuthTypeToken:
		opts.Token = password
	}

	if tls, terr := p.TLS.TLSConfig(); terr != nil {
		return nil, terr
	} else if tls != nil {
		opts.TLSConfig = tls
		// without Secure, nats.go uses TLS only when the server's INFO demands it, and a
		// server (or an attacker) that does not would receive credentials in plaintext
		opts.Secure = true
	}

	if p.PingInterval > 0 {
		opts.PingInterval = time.Duration(p.PingInterval) * time.Second
	}
	if p.MaxPingsOut > 0 {
		opts.MaxPingsOut = int(p.MaxPingsOut)
	}
	if p.Timeout > 0 {
		opts.Timeout = time.Duration(p.Timeout) * time.Millisecond
	}
	if p.DrainTimeout > 0 {
		opts.DrainTimeout = time.Duration(p.DrainTimeout) * time.Millisecond
	}

	conn, err := opts.Connect()
	if err != nil {
		// a URL parse error quotes the URL, or parts of it, credentials included
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return nil, ErrInvalidServerURL
		}
		return nil, err
	}
	return conn, nil
}

// waitClosed waits up to timeout for a draining connection to close, then closes it
func waitClosed(conn *nats.Conn, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for !conn.IsClosed() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	conn.Close()
}
