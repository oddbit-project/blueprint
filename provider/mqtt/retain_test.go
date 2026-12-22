// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package mqtt

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIssue160_RetainFollowsConfig(t *testing.T) {
	for _, retain := range []bool{false, true} {
		cfg := NewConfig()
		cfg.Brokers = []string{"localhost:1883"}
		cfg.Retain = retain
		client, err := NewClient(cfg)
		require.NoError(t, err)
		assert.Equal(t, retain, client.Retain)
	}
}
