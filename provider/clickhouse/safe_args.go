// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package clickhouse

import (
	"database/sql/driver"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/column"
	chdriver "github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/oddbit-project/gohan"
)

var (
	stringerType  = reflect.TypeFor[fmt.Stringer]()
	errorType     = reflect.TypeFor[error]()
	formatterType = reflect.TypeFor[fmt.Formatter]()

	orderedMapType         = reflect.TypeFor[column.OrderedMap]()
	iterableOrderedMapType = reflect.TypeFor[column.IterableOrderedMap]()
)

// safeMap is a map that clickhouse-go formats with escaped keys, which it does not do for a Go map
type safeMap []safeMapEntry

type safeMapEntry struct{ key, value any }

// safeMapBool is a boolean key of a Go map: clickhouse-go formats it as true or false, but a bool as 1 or 0
type safeMapBool bool

type safeMapIterator struct {
	entries safeMap
	pos     int
}

func (m *safeMap) Put(key any, value any)       { *m = append(*m, safeMapEntry{key, value}) }
func (m *safeMap) Iterator() column.MapIterator { return &safeMapIterator{entries: *m, pos: -1} }
func (i *safeMapIterator) Next() bool           { i.pos++; return i.pos < len(i.entries) }
func (i *safeMapIterator) Key() any             { return i.entries[i.pos].key }
func (i *safeMapIterator) Value() any           { return i.entries[i.pos].value }

func (m *safeMap) add(key, value any) error {
	key, err := safeValue(key)
	if err != nil {
		return err
	}
	if value, err = safeValue(value); err != nil {
		return err
	}
	m.Put(key, value)
	return nil
}

// safeArgs returns args in a form that clickhouse-go, which writes them into the SQL text, always escapes. Values it
// cannot escape are rejected with gohan.ErrUnsafeValue. args is not modified
func safeArgs(args []any) ([]any, error) {
	result := make([]any, len(args))
	for i, arg := range args {
		var err error
		switch v := arg.(type) {
		case chdriver.NamedDateValue:
			v.Value = safeTime(v.Value)
			result[i] = v
		case chdriver.NamedValue:
			v.Value, err = safeArg(v.Value)
			result[i] = v
		default:
			result[i], err = safeArg(arg)
		}
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

// safeArg calls Value() if arg has it, as clickhouse-go does for an argument, but not for the values inside it
func safeArg(arg any) (any, error) {
	value := arg
	if valuer, ok := arg.(driver.Valuer); ok {
		var err error
		if value, err = valuer.Value(); err != nil {
			return nil, err
		}
	}
	value, err := safeValue(value)
	if err != nil {
		return nil, err
	}
	if _, ok := value.(driver.Valuer); !ok {
		return value, nil
	}
	// clickhouse-go would call Value() again, and could get an unsafe value. Without that call it uses String()
	stringer, ok := value.(fmt.Stringer)
	if !ok {
		return nil, fmt.Errorf("%w: %T", gohan.ErrUnsafeValue, arg)
	}
	if rv := reflect.ValueOf(value); rv.Kind() == reflect.Pointer && rv.IsNil() {
		return nil, nil
	}
	return stringer.String(), nil
}

// safeTime returns t in UTC if clickhouse-go, which does not escape the name of the location, cannot format it safely
func safeTime(t time.Time) time.Time {
	if strings.ContainsAny(t.Location().String(), `'\`) {
		return t.UTC()
	}
	return t
}

// safeValue follows the order in which clickhouse-go checks the type of a value
func safeValue(v any) (any, error) {
	switch v := v.(type) {
	case nil:
		return nil, nil
	case time.Time:
		return safeTime(v), nil
	case *time.Time:
		if v == nil {
			return v, nil
		}
		return safeTime(*v), nil
	case clickhouse.GroupSet:
		values, err := safeSlice(reflect.ValueOf(v.Value))
		return clickhouse.GroupSet{Value: values}, err
	case []clickhouse.GroupSet:
		result := make([]clickhouse.GroupSet, len(v))
		for i := range v {
			values, err := safeSlice(reflect.ValueOf(v[i].Value))
			if err != nil {
				return nil, err
			}
			result[i].Value = values
		}
		return result, nil
	case clickhouse.ArraySet:
		values, err := safeSlice(reflect.ValueOf(v))
		return clickhouse.ArraySet(values), err
	case fmt.Stringer:
		return v, nil
	case column.OrderedMap:
		result := &safeMap{}
		var err error
		for key := range v.Keys() { // read every key, as the sender may block
			if err == nil {
				value, _ := v.Get(key)
				err = result.add(key, value)
			}
		}
		return result, err
	case column.IterableOrderedMap:
		result := &safeMap{}
		for iter := v.Iterator(); iter.Next(); {
			if err := result.add(iter.Key(), iter.Value()); err != nil {
				return nil, err
			}
		}
		return result, nil
	}

	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.String:
		return v, nil
	case reflect.Pointer:
		if rv.IsNil() {
			return v, nil
		}
		return safeValue(rv.Elem().Interface())
	case reflect.Slice, reflect.Array:
		if isPlainType(rv.Type().Elem()) {
			return v, nil
		}
		return safeSlice(rv)
	case reflect.Map:
		result := &safeMap{}
		for iter := rv.MapRange(); iter.Next(); {
			key := iter.Key().Interface()
			if iter.Key().Kind() == reflect.Bool && !iter.Key().Type().Implements(stringerType) {
				key = safeMapBool(iter.Key().Bool())
			}
			if err := result.add(key, iter.Value().Interface()); err != nil {
				return nil, err
			}
		}
		return result, nil
	}

	// clickhouse-go formats anything else with fmt.Sprint, which does not escape text
	if !isPlainType(rv.Type()) {
		return nil, fmt.Errorf("%w: %T", gohan.ErrUnsafeValue, v)
	}
	return v, nil
}

func safeSlice(rv reflect.Value) ([]any, error) {
	result := make([]any, rv.Len())
	for i := range result {
		value, err := safeValue(rv.Index(i).Interface())
		if err != nil {
			return nil, err
		}
		result[i] = value
	}
	return result, nil
}

// isPlainType returns true if every value of type t is a number, a boolean or a string that clickhouse-go formats safely
func isPlainType(t reflect.Type) bool {
	if t.Implements(orderedMapType) || t.Implements(iterableOrderedMapType) {
		return false
	}
	switch t.Kind() {
	case reflect.String:
		return true
	case reflect.Bool, reflect.Float32, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return t.Implements(stringerType) || (!t.Implements(errorType) && !t.Implements(formatterType))
	}
	return false
}

// toSafeSQL returns the SQL and the arguments of qry; a dataset built with Prepared(true) has arguments
func toSafeSQL(qry interface{ ToSQL() (string, []any, error) }) (string, []any, error) {
	sql, args, err := qry.ToSQL()
	if err != nil {
		return "", nil, err
	}
	if args, err = safeArgs(args); err != nil {
		return "", nil, err
	}
	return sql, args, nil
}
