// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"context"
	"errors"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (s *NATSIntegrationTestSuite) request176(handlerErr error) (*nats.Msg, error) {
	subject := s.testSubj + ".issue176"
	c := s.getTestConsumer(subject)
	defer c.Disconnect()
	require.NoError(s.T(), c.Subscribe(context.Background(), func(context.Context, Message) error { return handlerErr }))
	require.NoError(s.T(), c.Conn.Flush())
	p := s.getTestProducer(subject)
	defer p.Disconnect()
	return p.Request(subject, []byte("x"), time.Second)
}

func (s *NATSIntegrationTestSuite) TestIssue176_NoReplyWhenHandlerFails() {
	_, err := s.request176(errors.New("handler failed"))
	assert.ErrorIs(s.T(), err, nats.ErrTimeout)
}

func (s *NATSIntegrationTestSuite) TestIssue176_GuardReplyWhenHandlerSucceeds() {
	msg, err := s.request176(nil)
	require.NoError(s.T(), err)
	assert.Empty(s.T(), msg.Data)
}

// The subscription goes on after a failed message
func (s *NATSIntegrationTestSuite) TestIssue176_GuardContinuesAfterFailure() {
	subject := s.testSubj + ".issue176"
	c := s.getTestConsumer(subject)
	defer c.Disconnect()
	require.NoError(s.T(), c.Subscribe(context.Background(), func(_ context.Context, m Message) error {
		if string(m.Data) == "bad" {
			return errors.New("handler failed")
		}
		return nil
	}))
	require.NoError(s.T(), c.Conn.Flush())
	p := s.getTestProducer(subject)
	defer p.Disconnect()
	require.NoError(s.T(), p.Publish([]byte("bad")))
	_, err := p.Request(subject, []byte("good"), 5*time.Second)
	assert.NoError(s.T(), err)
}
