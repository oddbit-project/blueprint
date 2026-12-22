// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package qb

import (
	"fmt"
	"strconv"
	"strings"
)

type SqlDialect struct {
	PlaceHolderFragment   string
	IncludePlaceholderNum bool
	QuoteTable            string
	QuoteField            string
	QuoteSchema           string
	QuoteDatabase         string
	QuoteSeparator        string
	EscapeBackslash       bool // EscapeBackslash is set if a backslash in a quoted identifier is an escape character
}

func DefaultSqlDialect() SqlDialect {
	return SqlDialect{
		PlaceHolderFragment:   "?",
		IncludePlaceholderNum: false,
		QuoteTable:            `"%s"`,
		QuoteField:            `"%s"`,
		QuoteSchema:           `"%s"`,
		QuoteDatabase:         `"%s"`,
		QuoteSeparator:        `.`,
	}
}

func PostgreSQLDialect() SqlDialect {
	return SqlDialect{
		PlaceHolderFragment:   "$",
		IncludePlaceholderNum: true,
		QuoteTable:            `"%s"`,
		QuoteField:            `"%s"`,
		QuoteSchema:           `"%s"`,
		QuoteDatabase:         `"%s"`,
		QuoteSeparator:        `.`,
	}
}

func (d SqlDialect) Placeholder(count int) string {
	if count >= 0 {
		if d.IncludePlaceholderNum {
			return d.PlaceHolderFragment + strconv.Itoa(count)
		}
	}
	return d.PlaceHolderFragment
}

func (d SqlDialect) Table(name string) (string, error) {
	if name == "" {
		return "", ValidationError("table name cannot be empty")
	}

	if strings.ContainsRune(name, '.') {
		parts := strings.Split(name, ".")
		if len(parts) != 2 {
			return "", ValidationError(
				fmt.Sprintf("invalid table name format '%s': expected 'schema.table'", name))
		}

		if parts[0] == "" {
			return "", ValidationError("schema name cannot be empty")
		}

		if parts[1] == "" {
			return "", ValidationError("table name cannot be empty")
		}

		return d.TableSchema(parts[0], parts[1]), nil
	}
	return d.quote(d.QuoteTable, name), nil
}

func (d SqlDialect) TableSchema(schema, name string) string {
	return d.quote(d.QuoteSchema, schema) + d.QuoteSeparator + d.quote(d.QuoteTable, name)
}

func (d SqlDialect) Field(name string) string {
	return d.quote(d.QuoteField, name)
}

// quote formats an identifier, doubling the closing quote so that a name cannot end the quoted identifier
func (d SqlDialect) quote(format, name string) string {
	if d.EscapeBackslash {
		name = strings.ReplaceAll(name, `\`, `\\`)
	}
	if _, closing, ok := strings.Cut(format, "%s"); ok && closing != "" {
		name = strings.ReplaceAll(name, closing, closing+closing)
	}
	return fmt.Sprintf(format, name)
}
