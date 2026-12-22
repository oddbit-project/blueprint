// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"github.com/oddbit-project/blueprint/crypt/secure"
	tlsProvider "github.com/oddbit-project/blueprint/provider/tls"
	"github.com/oddbit-project/blueprint/utils"
	"time"
)

const (
	ErrMissingConsumerURL   = utils.Error("Missing Consumer URL")
	ErrMissingConsumerTopic = utils.Error("Missing Consumer Subject")
	ErrConsumerClosed       = utils.Error("Consumer is already closed")

	ErrMissingProducerURL   = utils.Error("Missing Producer URL")
	ErrMissingProducerTopic = utils.Error("Missing Producer Subject")
	ErrProducerClosed       = utils.Error("Producer is already closed")
	// ErrNilProducer is returned by the Producer and JSProducer publish and request
	// methods called on a nil receiver
	ErrNilProducer = utils.Error("publisher is nil")

	// ErrInvalidServerURL does not include the URL, as it may contain credentials
	ErrInvalidServerURL = utils.Error("Invalid server URL; reserved characters in credentials must be percent-encoded")

	ErrInvalidAuthType = utils.Error("Invalid authentication type")
	ErrTLSNotEnabled   = tlsProvider.ErrTLSNotEnabled
	ErrNilConfig       = utils.Error("Config is nil")

	DefaultTimeout      = time.Second * 30
	DefaultConnectRetry = 3 // Number of retries to connect to NATS server

	AuthTypeNone  = "none"
	AuthTypeBasic = "basic"
	AuthTypeToken = "token"
)

var validAuthTypes = []string{AuthTypeNone, AuthTypeBasic, AuthTypeToken}

// StringPasswordConfig creates a simple string password credential config for testing
func StringPasswordConfig(password string) secure.DefaultCredentialConfig {
	return secure.DefaultCredentialConfig{
		Password: password,
	}
}
