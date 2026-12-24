// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package clickhouse

import (
	"database/sql"
	"math"
	"math/big"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/doug-martin/goqu/v9"
	"github.com/google/uuid"
)

// asyncMapRecord has a single column, so that the order of the columns does not matter
type asyncMapRecord struct {
	Labels map[string]string `ch:"labels"`
}

type asyncTypesRecord struct {
	ID      uuid.UUID        `ch:"id"`
	Name    string           `ch:"name"`
	Count   int64            `ch:"count"`
	Price   float64          `ch:"price"`
	Active  bool             `ch:"active"`
	Created time.Time        `ch:"created"`
	Tags    []string         `ch:"tags"`
	Counts  map[string]int64 `ch:"counts"`
	Note    *string          `ch:"note"`
	IDs     map[uint8]string `ch:"ids"`
	Amount  float64          `ch:"amount"`
	Nested  []map[string]any `ch:"nested"`
}

// asyncTypesRow reads the columns that clickhouse-go cannot scan into the types of asyncTypesRecord
type asyncTypesRow struct {
	Amount string                         `ch:"amount"`
	Nested []map[string]map[string]string `ch:"nested"`
}

func (s *ClickhouseRepositoryTestSuite) TestInsertAsyncTypes() {
	const table = "test_insert_async_types"
	s.createTable(table, `CREATE TABLE %s (id UUID, name String, count Int64, price Float64, active Bool,
		created DateTime('UTC'), tags Array(String), counts Map(String, Int64), note Nullable(String),
		ids Map(UInt8, String), amount Decimal(10, 2), nested Array(Map(String, Map(String, String))))
		ENGINE = MergeTree() ORDER BY id`)
	defer s.dropTable(table)

	record := asyncTypesRecord{
		ID:      uuid.New(),
		Name:    `it's a \ test`,
		Count:   -42,
		Price:   0.1,
		Active:  true,
		Created: time.Date(2026, 12, 23, 10, 20, 30, 0, time.UTC),
		Tags:    []string{"a'b", `c\d`},
		Counts:  map[string]int64{"x": 1, "y": 2},
		IDs:     map[uint8]string{7: "seven"},
		Amount:  0.29,
		Nested:  []map[string]any{{"a'b": map[string]string{`c'\d`: "e"}}},
	}
	repo := NewRepository(s.ctx, s.client.Conn, table)
	s.Require().NoError(repo.InsertAsync(&record))
	s.Require().NoError(s.client.Conn.Exec(s.ctx, "SYSTEM FLUSH ASYNC INSERT QUEUE"))

	var rows []asyncTypesRecord
	s.Require().NoError(s.client.Conn.Select(s.ctx, &rows, "SELECT * EXCEPT (amount, nested) FROM "+table))
	expected := record
	expected.Amount, expected.Nested = 0, nil
	s.Equal([]asyncTypesRecord{expected}, rows)

	var other []asyncTypesRow
	s.Require().NoError(s.client.Conn.Select(s.ctx, &other, "SELECT toString(amount) AS amount, nested FROM "+table))
	s.Equal([]asyncTypesRow{{
		Amount: "0.29",
		Nested: []map[string]map[string]string{{"a'b": {`c'\d`: "e"}}},
	}}, other)
}

type asyncFormatsRecord struct {
	Amount   float64            `ch:"amount"`
	Small    float32            `ch:"small"`
	Optional *float64           `ch:"optional"`
	Amounts  []float64          `ch:"amounts"`
	Prices   map[string]float64 `ch:"prices"`
	Rates    []float64          `ch:"rates"`
	Data     []byte             `ch:"data"`
	Elapsed  time.Duration      `ch:"elapsed"`
	Big      *big.Int           `ch:"big"`
	BigText  *big.Int           `ch:"big_text"`
}

// TestIssue194InsertAsyncFormats checks that values which newer versions of clickhouse-go write in another way are stored
// as before: a float cast to Float64 loses a cent in a Decimal column
func (s *ClickhouseRepositoryTestSuite) TestIssue194InsertAsyncFormats() {
	const table = "test_insert_async_formats"
	s.createTable(table, `CREATE TABLE %s (amount Decimal(38, 2), small Decimal(10, 2), optional Nullable(Decimal(38, 2)),
		amounts Array(Decimal(38, 2)), prices Map(String, Float64), rates Array(Float64), data Array(UInt8),
		elapsed String, big UInt256, big_text String) ENGINE = MergeTree() ORDER BY tuple()`)
	defer s.dropTable(table)

	amount := 0.29
	number, ok := new(big.Int).SetString("170141183460469231731687303715884105728", 10)
	s.Require().True(ok)
	repo := NewRepository(s.ctx, s.client.Conn, table)
	s.Require().NoError(repo.InsertAsync(&asyncFormatsRecord{
		Amount:   amount,
		Small:    0.29,
		Optional: &amount,
		Amounts:  []float64{0.29, 1.13, 1},
		Prices:   map[string]float64{"a": 0.29},
		Rates:    []float64{0.1, 1, 1e300, math.Inf(1), math.Inf(-1), math.NaN()},
		Data:     []byte("hi"),
		Elapsed:  90 * time.Minute,
		Big:      number,
		BigText:  number,
	}))
	s.Require().NoError(s.client.Conn.Exec(s.ctx, "SYSTEM FLUSH ASYNC INSERT QUEUE"))

	var rows []struct {
		Row string `ch:"row"`
	}
	s.Require().NoError(s.client.Conn.Select(s.ctx, &rows, `SELECT toString(tuple(*)) AS row FROM `+table))
	s.Require().Len(rows, 1)
	s.Equal(`(0.29,0.29,0.29,[0.29,1.13,1],{'a':0.29},[0.1,1,1e300,inf,-inf,nan],[104,105],'1h30m0s',`+
		`170141183460469231731687303715884105728,'170141183460469231731687303715884105728')`, rows[0].Row)

	// the other methods that write arguments into the SQL text
	querier := s.client.Querier()
	inserts := map[string]func() error{
		"RawExec": func() error { return repo.RawExec("INSERT INTO "+table+" (amount) VALUES (?)", amount) },
		"Querier": func() error {
			_, err := querier.Exec(s.ctx, "INSERT INTO "+table+" (amount) VALUES (@p1)", sql.Named("p1", amount))
			return err
		},
	}
	for path, insert := range inserts {
		s.Require().NoError(repo.RawExec("TRUNCATE TABLE "+table), path)
		s.Require().NoError(insert(), path)
		var count uint64
		s.Require().NoError(s.client.Conn.QueryRow(s.ctx,
			"SELECT count() FROM "+table+" WHERE amount = toDecimal128('0.29', 2)").Scan(&count), path)
		s.Equal(uint64(1), count, path)
	}
}

// TestIssue194NullableColumns checks that NULL is written from nil pointers, and is not read as an empty value
func (s *ClickhouseRepositoryTestSuite) TestIssue194NullableColumns() {
	type record struct {
		ID   *uuid.UUID `ch:"id"`
		Note *string    `ch:"note"`
	}
	const table = "test_nullable_columns"
	s.createTable(table, "CREATE TABLE %s (id Nullable(UUID), note Nullable(String)) ENGINE = MergeTree() ORDER BY tuple()")
	defer s.dropTable(table)

	repo := NewRepository(s.ctx, s.client.Conn, table)
	s.Require().NoError(repo.InsertAsync(&record{}))
	s.Require().NoError(s.client.Conn.Exec(s.ctx, "SYSTEM FLUSH ASYNC INSERT QUEUE"))

	var rows []record
	s.Require().NoError(repo.Fetch(repo.SqlSelect(), &rows))
	s.Equal([]record{{}}, rows)

	var plain []struct {
		Note string `ch:"note"`
	}
	s.ErrorContains(repo.Select("SELECT note FROM "+table, &plain), "converting NULL")

	s.Require().NoError(repo.Select("SELECT ifNull(note, '') AS note FROM "+table+
		" WHERE now() - toIntervalDay(?) < now()", &plain, 1))
	s.Len(plain, 1)
}

// TestInsertAsyncMapKeys checks that map keys are stored as they are, and never run as SQL
func (s *ClickhouseRepositoryTestSuite) TestInsertAsyncMapKeys() {
	tests := map[string]string{
		"plain":      "region",
		"quote":      "it's",
		"backslash":  `a\b`,
		"both":       `a\'b`,
		"expression": "a', upper('x'), 'b",
		"extra row":  "a', 'b')), (map('forged",
	}
	for name, key := range tests {
		s.Run(name, func() {
			const table = "test_insert_async_map"
			s.createTable(table, "CREATE TABLE %s (labels Map(String, String)) ENGINE = MergeTree() ORDER BY tuple()")
			defer s.dropTable(table)

			labels := map[string]string{key: `v'\`}
			repo := NewRepository(s.ctx, s.client.Conn, table)
			querier := s.client.Querier()
			inserts := map[string]func() error{
				"InsertAsync": func() error { return repo.InsertAsync(&asyncMapRecord{Labels: labels}) },
				"RawExec":     func() error { return repo.RawExec("INSERT INTO "+table+" VALUES (?)", labels) },
				"Querier positional": func() error {
					_, err := querier.Exec(s.ctx, "INSERT INTO "+table+" VALUES (?)", &labels)
					return err
				},
				"Querier named": func() error {
					_, err := querier.Exec(s.ctx, "INSERT INTO "+table+" VALUES (@p1)", sql.Named("p1", labels))
					return err
				},
			}
			for path, insert := range inserts {
				s.Require().NoError(repo.RawExec("TRUNCATE TABLE "+table), path)
				s.Require().NoError(insert(), path)
				s.Require().NoError(s.client.Conn.Exec(s.ctx, "SYSTEM FLUSH ASYNC INSERT QUEUE"), path)

				var rows []asyncMapRecord
				s.Require().NoError(repo.Select("SELECT labels FROM "+table, &rows), path)
				s.Equal([]asyncMapRecord{{Labels: labels}}, rows, path)

				rows = nil
				qry := repo.SqlSelect().Prepared(true).Where(goqu.L("labels = ?", labels))
				s.Require().NoError(repo.Fetch(qry, &rows), path)
				s.Len(rows, 1, path)
			}
		})
	}
}

// TestTimeZoneNameNotEvaluated checks that the name of a time zone never runs as SQL
func (s *ClickhouseRepositoryTestSuite) TestTimeZoneNameNotEvaluated() {
	t := time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("UTC'), upper('pwn", 0))
	repo := NewRepository(s.ctx, s.client.Conn, "test")
	for _, arg := range []any{t, clickhouse.DateNamed("p1", t, clickhouse.Seconds)} {
		placeholder := "?"
		if _, ok := arg.(time.Time); !ok {
			placeholder = "@p1"
		}
		var rows []struct {
			V string `ch:"v"`
		}
		s.Require().NoError(repo.Select("SELECT toString(tuple("+placeholder+")) AS v", &rows, arg))
		s.Require().Len(rows, 1)
		s.NotContains(rows[0].V, "PWN")
		s.Contains(rows[0].V, "2026-01-01 00:00:00")
	}
}
