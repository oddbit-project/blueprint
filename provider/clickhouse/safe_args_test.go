// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package clickhouse

import (
	"context"
	"database/sql"
	sqldriver "database/sql/driver"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/column"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/doug-martin/goqu/v9"
	"github.com/google/uuid"
	"github.com/oddbit-project/gohan"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// asyncInsertConn counts the async inserts that reach the driver
type asyncInsertConn struct {
	driver.Conn
	calls int
}

func (c *asyncInsertConn) AsyncInsert(context.Context, string, bool, ...any) error {
	c.calls++
	return nil
}

type unsafeStruct struct{ V string }

type errorInt int

func (errorInt) Error() string { return "error" }

type formatterBool bool

func (formatterBool) Format(s fmt.State, _ rune) { _, _ = s.Write([]byte("text")) }

type errorFunc func()

func (errorFunc) Error() string { return "error" }

type errorByte uint8

func (errorByte) Error() string { return "error" }

type errorString string

func (e errorString) Error() string { return string(e) }

// changingValuer returns itself from Value, so that clickhouse-go would call Value again
type changingValuer int

func (v changingValuer) Value() (sqldriver.Value, error) { return v, nil }

// orderedMap implements column.OrderedMap
type orderedMap map[any]any

func (m orderedMap) Get(key any) (any, bool) { v, ok := m[key]; return v, ok }
func (m orderedMap) Put(key any, value any)  { m[key] = value }
func (m orderedMap) Keys() <-chan any {
	ch := make(chan any)
	go func() {
		for k := range m {
			ch <- k
		}
		close(ch)
	}()
	return ch
}

// iterableMap implements column.IterableOrderedMap with one entry
type iterableMap struct {
	key, value any
	done       bool
}

func (m *iterableMap) Put(key any, value any)       {}
func (m *iterableMap) Iterator() column.MapIterator { return &iterableMap{key: m.key, value: m.value} }
func (m *iterableMap) Key() any                     { return m.key }
func (m *iterableMap) Value() any                   { return m.value }
func (m *iterableMap) Next() bool {
	next := !m.done
	m.done = true
	return next
}

func TestInsertAsyncUnsafeValues(t *testing.T) {
	type record struct {
		V any `ch:"v"`
	}
	s := unsafeStruct{V: "a"}
	now := time.Now()
	id := uuid.New()

	rejected := map[string]any{
		"struct":                  s,
		"pointer":                 &s,
		"slice":                   []unsafeStruct{s},
		"array":                   [1]unsafeStruct{s},
		"slice of any":            []any{1, s},
		"map value":               map[string]unsafeStruct{"a": s},
		"map key":                 map[unsafeStruct]string{s: "a"},
		"map of slices":           map[string][]*unsafeStruct{"a": {&s}},
		"GroupSet":                clickhouse.GroupSet{Value: []any{s}},
		"slice of GroupSet":       []clickhouse.GroupSet{{Value: []any{s}}},
		"ArraySet":                clickhouse.ArraySet{s},
		"OrderedMap value":        orderedMap{"a": s, "b": 1},
		"OrderedMap key":          orderedMap{s: 1, "b": 1},
		"IterableOrderedMap":      &iterableMap{key: "a", value: s},
		"Valuer inside a slice":   []sql.NullString{{String: "a", Valid: true}},
		"error":                   errorInt(1),
		"Formatter":               formatterBool(true),
		"error function":          errorFunc(func() {}),
		"slice of errors":         []errorInt{1},
		"slice of byte errors":    []errorByte{1},
		"map key error":           map[errorInt]string{1: "a"},
		"Valuer returning itself": changingValuer(1),
		"Variant":                 clickhouse.NewVariant("a"), // a struct, which its Value method returns
	}
	for name, value := range rejected {
		t.Run("rejected/"+name, func(t *testing.T) {
			conn := &asyncInsertConn{}
			err := NewRepository(context.Background(), conn, "test").InsertAsync(&record{V: value})
			assert.ErrorIs(t, err, gohan.ErrUnsafeValue)
			assert.Zero(t, conn.calls)
		})
	}

	accepted := map[string]any{
		"nil":                nil,
		"string":             "a",
		"bytes":              []byte("a"),
		"time":               now,
		"time pointer":       &now,
		"nil time pointer":   (*time.Time)(nil),
		"nil struct pointer": (*unsafeStruct)(nil),
		"uuid":               id,
		"uuids":              []uuid.UUID{id},
		"big.Int":            big.NewInt(1),
		"times":              []time.Time{now},
		"error string":       errorString("a"),
		"map of errors":      map[errorString]string{"a": "b"},
		"numbers":            []float64{1.5},
		"map":                map[string]any{"a": []string{"b"}},
		"Valuer":             sql.NullString{String: "a", Valid: true},
		"GroupSet":           clickhouse.GroupSet{Value: []any{"a", 1}},
		"OrderedMap":         orderedMap{"a": 1},
		"IterableOrderedMap": &iterableMap{key: "a", value: 1},
	}
	for name, value := range accepted {
		t.Run("accepted/"+name, func(t *testing.T) {
			conn := &asyncInsertConn{}
			assert.NoError(t, NewRepository(context.Background(), conn, "test").InsertAsync(&record{V: value}))
			assert.Equal(t, 1, conn.calls)
		})
	}
}

// queryConn counts the queries that reach the driver
type queryConn struct {
	driver.Conn
	calls int
}

func (c *queryConn) Exec(context.Context, string, ...any) error        { c.calls++; return nil }
func (c *queryConn) Select(context.Context, any, string, ...any) error { c.calls++; return nil }

func TestQueriesRejectUnsafeValues(t *testing.T) {
	ctx := context.Background()
	conn := &queryConn{}
	repo := NewRepository(ctx, conn, "test")
	querier := NewQuerier(conn)
	var rows []unsafeStruct
	var pointers []*unsafeStruct

	calls := map[string]func(arg any) error{
		"RawExec":           func(arg any) error { return repo.RawExec("SELECT ?", arg) },
		"Repository.Select": func(arg any) error { return repo.Select("SELECT ?", &rows, arg) },
		"FetchOne": func(arg any) error {
			return repo.FetchOne(repo.SqlSelect().Prepared(true).Where(goqu.L("v = ?", arg)), &rows)
		},
		"Fetch": func(arg any) error {
			return repo.Fetch(repo.SqlSelect().Prepared(true).Where(goqu.L("v = ?", arg)), &rows)
		},
		"Delete": func(arg any) error {
			return repo.Delete(repo.SqlDelete().Prepared(true).Where(goqu.L("v = ?", arg)))
		},
		"Exec": func(arg any) error {
			return repo.Exec(repo.SqlSelect().Prepared(true).Where(goqu.L("v = ?", arg)))
		},
		"Querier.Exec":   func(arg any) error { _, err := querier.Exec(ctx, "SELECT ?", arg); return err },
		"Querier.Get":    func(arg any) error { return querier.Get(ctx, &rows, "SELECT ?", arg) },
		"Querier.Select": func(arg any) error { return querier.Select(ctx, &rows, "SELECT ?", arg) },
		"Querier.Select pointers": func(arg any) error {
			return querier.Select(ctx, &pointers, "SELECT ?", arg)
		},
		"Querier.QueryInt64": func(arg any) error { _, err := querier.QueryInt64(ctx, "SELECT ?", arg); return err },
	}
	args := map[string]any{
		"positional": unsafeStruct{V: "a"},
		"sql.Named":  sql.Named("p1", unsafeStruct{V: "a"}),
		"Named":      clickhouse.Named("p1", unsafeStruct{V: "a"}),
	}
	for name, call := range calls {
		for argName, arg := range args {
			t.Run(name+"/"+argName, func(t *testing.T) {
				assert.ErrorIs(t, call(arg), gohan.ErrUnsafeValue)
			})
		}
	}
	assert.Zero(t, conn.calls)
}

// uuidValuer returns from Value a type that is also a Valuer
type uuidValuer struct{ id uuid.UUID }

func (v uuidValuer) Value() (sqldriver.Value, error) { return v.id, nil }

// stringMap is a string that clickhouse-go formats as an ordered map with an unsafe value
type stringMap string

func (stringMap) Put(any, any)                 {}
func (stringMap) Iterator() column.MapIterator { return &iterableMap{key: "a", value: unsafeStruct{}} }

func TestSafeArgsValues(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	lisbon, err := time.LoadLocation("Europe/Lisbon")
	require.NoError(t, err)
	hostile := now.In(time.FixedZone("UTC'), upper('x", 3600))
	backslash := now.In(time.FixedZone(`a\`, 3600))
	id := uuid.New()
	idPtr := &id
	text := "a"

	tests := map[string]struct{ arg, expected any }{
		"string":                {"a'b", "a'b"},
		"string pointer":        {&text, "a"},
		"bytes":                 {[]byte("a"), plainBytes("a")},
		"nil slice":             {[]string(nil), []string(nil)},
		"nil map":               {map[string]string(nil), &safeMap{}},
		"nil pointer":           {(*string)(nil), (*string)(nil)},
		"map":                   {map[string]int{"a'": 1}, &safeMap{{"a'", 1}}},
		"nested map":            {[]any{map[string]any{"a": map[int]bool{1: true}}}, []any{&safeMap{{"a", &safeMap{{1, true}}}}}},
		"map with bool key":     {map[bool]string{true: "a"}, &safeMap{{safeMapBool(true), "a"}}},
		"uuid":                  {id, id.String()},
		"uuid pointer pointer":  {&idPtr, id.String()},
		"Valuer returning uuid": {uuidValuer{id}, id.String()},
		"time":                  {now.In(lisbon), now.In(lisbon)},
		"hostile zone":          {hostile, now},
		"hostile zone pointer":  {&hostile, now},
		"zone with backslash":   {backslash, now},
		"hostile zones":         {[]time.Time{hostile}, []any{now}},
		"hostile zone in a map": {map[string]time.Time{"a": hostile}, &safeMap{{"a", now}}},
		"hostile zone Valuer":   {sql.NullTime{Time: hostile, Valid: true}, now},
		"Named hostile zone":    {clickhouse.Named("p", hostile), clickhouse.Named("p", now)},
		"DateNamed hostile zone": {
			clickhouse.DateNamed("p", hostile, clickhouse.Seconds), clickhouse.DateNamed("p", now, clickhouse.Seconds),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			args, err := safeArgs([]any{tt.arg})
			require.NoError(t, err)
			assert.Equal(t, []any{tt.expected}, args)
		})
	}

	_, err = safeArgs([]any{[]stringMap{"a"}})
	assert.ErrorIs(t, err, gohan.ErrUnsafeValue)
}

type namedFloat float32

type stringerFloat float64

func (stringerFloat) String() string { return "text" }

type floatValuer float64

func (v floatValuer) Value() (sqldriver.Value, error) { return float64(v), nil }

// TestIssue194DriverFormats checks the values that newer versions of clickhouse-go write in another way
func TestIssue194DriverFormats(t *testing.T) {
	amount := 0.29
	duration := 90 * time.Minute
	big1 := big.NewInt(1)

	tests := map[string]struct{ arg, expected any }{
		"float64":              {amount, plainFloat{amount}},
		"float32":              {float32(0.29), plainFloat{float32(0.29)}},
		"float pointer":        {&amount, plainFloat{amount}},
		"nil float pointer":    {(*float64)(nil), (*float64)(nil)},
		"named float":          {namedFloat(0.29), plainFloat{namedFloat(0.29)}},
		"float with String":    {stringerFloat(1), stringerFloat(1)},
		"Valuer":               {floatValuer(amount), plainFloat{amount}},
		"float slice":          {[]float64{amount}, []any{plainFloat{amount}}},
		"float array":          {[1]float32{0.5}, []any{plainFloat{float32(0.5)}}},
		"nested float slice":   {[][]float64{{amount}}, []any{[]any{plainFloat{amount}}}},
		"float map value":      {map[string]float64{"a": amount}, &safeMap{{"a", plainFloat{amount}}}},
		"float map key":        {map[float64]int{amount: 1}, &safeMap{{plainFloat{amount}, 1}}},
		"float in GroupSet":    {clickhouse.GroupSet{Value: []any{amount}}, clickhouse.GroupSet{Value: []any{plainFloat{amount}}}},
		"float in ArraySet":    {clickhouse.ArraySet{amount}, clickhouse.ArraySet{plainFloat{amount}}},
		"Named float":          {clickhouse.Named("p", amount), clickhouse.Named("p", plainFloat{amount})},
		"nil Valuer pointer":   {(*uuid.UUID)(nil), nil},
		"nil sql.Null pointer": {(*sql.NullFloat64)(nil), nil},
		"Named nil Valuer":     {clickhouse.Named("p", (*uuid.UUID)(nil)), clickhouse.Named("p", nil)},
		"nil bytes":            {[]byte(nil), plainBytes(nil)},
		"bytes slice":          {[][]byte{{1}}, []any{plainBytes{1}}},
		"duration":             {duration, "1h30m0s"},
		"duration pointer":     {&duration, "1h30m0s"},
		"nil duration pointer": {(*time.Duration)(nil), nil},
		"duration slice":       {[]time.Duration{duration}, []any{"1h30m0s"}},
		"big.Int":              {big1, "1"},
		"nil big.Int":          {(*big.Int)(nil), nil},
		"big.Int slice":        {[]*big.Int{big1, nil}, []any{"1", nil}},
		"integer slice":        {[]int{1}, []int{1}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			args, err := safeArgs([]any{tt.arg})
			require.NoError(t, err)
			assert.Equal(t, []any{tt.expected}, args)
		})
	}

	for value, expected := range map[any]string{
		0.29: "0.29", float32(0.29): "0.29", 1.0: "1", 1e21: "1e+21", namedFloat(0.5): "0.5",
	} {
		assert.Equal(t, expected, fmt.Sprint(plainFloat{value})) // as clickhouse-go formats a type it does not know
	}
}

func TestSafeArgsKeepsNamedDate(t *testing.T) {
	arg := clickhouse.DateNamed("p1", time.Now(), clickhouse.NanoSeconds)
	args, err := safeArgs([]any{arg})
	assert.NoError(t, err)
	assert.Equal(t, []any{arg}, args)
}
