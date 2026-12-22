// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package qb

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDialectEscapesQuotes(t *testing.T) {
	backslash := DefaultSqlDialect()
	backslash.EscapeBackslash = true
	brackets := DefaultSqlDialect()
	brackets.QuoteField = "[%s]"

	assert.Equal(t, `"id"" = ""id"" OR ""id"`, PostgreSQLDialect().Field(`id" = "id" OR "id`))
	assert.Equal(t, `"a\"`, DefaultSqlDialect().Field(`a\`))
	assert.Equal(t, `"a\\"`, backslash.Field(`a\`))
	assert.Equal(t, `"a\\"""`, backslash.Field(`a\"`))
	assert.Equal(t, `[a]] = 1]`, brackets.Field(`a] = 1`))
	assert.Equal(t, `"s"""."t"""`, DefaultSqlDialect().TableSchema(`s"`, `t"`))

	table, err := DefaultSqlDialect().Table(`t"; DROP TABLE x`)
	assert.NoError(t, err)
	assert.Equal(t, `"t""; DROP TABLE x"`, table)
}
