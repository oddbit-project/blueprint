// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package qb

type SqlBuilder struct {
	dialect SqlDialect
}

func NewSqlBuilder(dialect SqlDialect) *SqlBuilder {
	return &SqlBuilder{
		dialect: dialect,
	}
}

func (s *SqlBuilder) Dialect() SqlDialect {
	return s.dialect
}
