// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"fmt"
	"github.com/doug-martin/goqu/v9"
	"slices"
)

const (
	SortAscending  = "asc"
	SortDescending = "desc"

	SearchNone  = 0
	SearchStart = 1
	SearchEnd   = 2
	SearchAny   = 3

	DefaultPageSize = 100

	// DefaultMaxLimit is the row cap a new Grid applies to GridQuery.Limit (see Grid.WithMaxLimit)
	DefaultMaxLimit = 1000
)

type GridFilterFunc func(lookupValue any) (any, error)

type Grid struct {
	tableName  string
	dialect    goqu.DialectWrapper // used by Build when no base query is given
	spec       *fieldSpec
	filterFunc map[string]GridFilterFunc // filtering functions to translate GridQuery filter values to db values, eg: field:yes -> field:true
	maxLimit   uint                      // row cap; 0 means no cap
}

type GridQuery struct {
	SearchType   uint              `db:"searchType"`
	SearchText   string            `json:"searchText,omitempty"`
	FilterFields map[string]any    `json:"filterFields,omitempty"`
	SortFields   map[string]string `json:"sortFields,omitempty"`
	Offset       uint              `json:"offset,omitempty"`
	Limit        uint              `json:"limit,omitempty"`
}

type GridError struct {
	Scope   string `json:"scope"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

var (
	validSearchType = []uint{SearchNone, SearchStart, SearchEnd, SearchAny}
	validSortFields = []string{SortDescending, SortAscending}
)

// error interface
func (err GridError) Error() string {
	if err.Field != "" {
		return fmt.Sprintf("error on %s with field %s: %s", err.Scope, err.Field, err.Message)
	}
	return fmt.Sprintf("error on %s: %s", err.Scope, err.Message)
}

// NewGridQuery helper to create a GridQuery
func NewGridQuery(searchType uint, limit uint, offset uint) (*GridQuery, error) {
	if !slices.Contains(validSearchType, searchType) {
		return nil, GridError{
			Scope:   "search",
			Field:   "",
			Message: "invalid search type",
		}
	}
	return &GridQuery{
		SearchType:   searchType,
		SearchText:   "",
		FilterFields: nil,
		SortFields:   nil,
		Offset:       offset,
		Limit:        limit,
	}, nil
}

// Page calculates offset and limit from page information
func (g *GridQuery) Page(page, itemsPerPage int) {
	if page < 1 {
		page = 1
	}
	if itemsPerPage < 1 {
		itemsPerPage = DefaultPageSize
	}

	g.Offset = uint((page - 1) * itemsPerPage)
	g.Limit = uint(itemsPerPage)
}

// NewGrid create a new grid
// Build(nil, ...) renders with goqu's default dialect; use WithDialect to change it
func NewGrid(tableName string, record any) (*Grid, error) {
	spec, err := getFieldSpec(record)
	if err != nil {
		return nil, err
	}
	return &Grid{
		tableName:  tableName,
		dialect:    goqu.Dialect("default"),
		spec:       spec,
		filterFunc: make(map[string]GridFilterFunc),
		maxLimit:   DefaultMaxLimit,
	}, nil
}

// WithDialect sets the dialect used by Build when no base query is given
func (grid *Grid) WithDialect(dialect goqu.DialectWrapper) *Grid {
	grid.dialect = dialect
	return grid
}

// WithMaxLimit caps GridQuery.Limit: Limit == 0 or Limit > n is treated as Limit == n
// A new Grid uses DefaultMaxLimit; n == 0 removes the cap, so Limit == 0 returns every row
func (grid *Grid) WithMaxLimit(n uint) *Grid {
	grid.maxLimit = n
	return grid
}

// AddFilterFunc register a new filtering function
// filtering functions translate filtering values to db-compatible values
func (grid *Grid) AddFilterFunc(dbField string, f GridFilterFunc) *Grid {
	grid.filterFunc[dbField] = f
	return grid
}

// ValidQuery validates if a GridQuery request is valid
func (grid *Grid) ValidQuery(query *GridQuery) error {
	// match filterable fields
	if query.FilterFields != nil {
		for f := range query.FilterFields {
			fname, ok := grid.spec.aliasField[f]
			if !ok {
				return GridError{
					Scope:   "filter",
					Field:   f,
					Message: "field is not valid",
				}
			}
			// lookup db field to see if its filterable
			if !slices.Contains(grid.spec.filterFields, fname) {
				return GridError{
					Scope:   "filter",
					Field:   f,
					Message: "field is not filterable",
				}
			}

			// validate filter func
			if fn, ok := grid.filterFunc[fname]; ok {
				if _, err := fn(query.FilterFields[f]); err != nil {
					return err
				}
			}
		}
	}

	// match sortable fields
	if query.SortFields != nil {
		for f, v := range query.SortFields {
			fname, ok := grid.spec.aliasField[f]
			if !ok {
				return GridError{
					Scope:   "sort",
					Field:   f,
					Message: "field is not valid",
				}
			}
			// lookup db field to see if its sortable
			if !slices.Contains(grid.spec.sortFields, fname) {
				return GridError{
					Scope:   "sort",
					Field:   f,
					Message: "field is not sortable",
				}
			}
			if len(v) > 0 {
				if !slices.Contains(validSortFields, v) {
					return GridError{
						Scope:   "sort",
						Field:   f,
						Message: "sort order is not valid",
					}
				}
			}
		}
	}

	if len(query.SearchText) > 0 && query.SearchType == SearchNone {
		return GridError{
			Scope:   "search",
			Field:   "",
			Message: "search not allowed",
		}
	}

	return nil
}

func (grid *Grid) Build(qry *goqu.SelectDataset, args *GridQuery) (*goqu.SelectDataset, error) {
	if qry == nil {
		qry = grid.dialect.From(grid.tableName)
	}

	// process filters
	if args.FilterFields != nil {
		for f, v := range args.FilterFields {
			fname, ok := grid.spec.aliasField[f]
			if !ok {
				return nil, GridError{
					Scope:   "filter",
					Field:   f,
					Message: "field is not valid",
				}
			}
			// lookup db field to see if its filterable
			if !slices.Contains(grid.spec.filterFields, fname) {
				return nil, GridError{
					Scope:   "filter",
					Field:   f,
					Message: "field is not filterable",
				}
			}

			// apply filter
			// first look for any filter functions
			if fn, valid := grid.filterFunc[fname]; valid {
				nv, err := fn(v)
				if err != nil {
					return nil, err
				}
				qry = qry.Where(goqu.Ex{fname: nv})
			} else {
				qry = qry.Where(goqu.Ex{fname: v})
			}

		}
	}

	// process search
	if len(args.SearchText) > 0 {
		searchExpr := ""
		switch args.SearchType {
		case SearchNone:
			return nil, GridError{
				Scope:   "search",
				Field:   "",
				Message: "search not allowed",
			}
		case SearchEnd:
			searchExpr = "%" + args.SearchText
		case SearchStart:
			searchExpr = args.SearchText + "%"
		case SearchAny:
			searchExpr = "%" + args.SearchText + "%"
		default:
			return nil, GridError{
				Scope:   "search",
				Field:   "",
				Message: "invalid search type",
			}
		}

		expr := make([]goqu.Expression, len(grid.spec.searchFields))
		for i, field := range grid.spec.searchFields {
			expr[i] = goqu.I(field).Like(searchExpr)
		}
		qry = qry.Where(goqu.Or(expr...))
	}

	// process sorts
	if args.SortFields != nil {
		for f, v := range args.SortFields {
			sorting := SortDescending
			if len(v) > 0 {
				sorting = v
			}
			fname, ok := grid.spec.aliasField[f]
			if !ok {
				return nil, GridError{
					Scope:   "sort",
					Field:   f,
					Message: "field is not valid",
				}
			}
			// lookup db field to see if its sortable
			if !slices.Contains(grid.spec.sortFields, fname) {
				return nil, GridError{
					Scope:   "sort",
					Field:   f,
					Message: "field is not sortable",
				}
			}

			// check sort direction
			if !slices.Contains(validSortFields, sorting) {
				return nil, GridError{
					Scope:   "sort",
					Field:   f,
					Message: "sort order is not valid",
				}
			}

			// apply sort
			if sorting == SortAscending {
				qry = qry.OrderAppend(goqu.I(fname).Asc())
			} else {
				qry = qry.OrderAppend(goqu.I(fname).Desc())
			}
		}
	}

	//offset & limit
	limit := args.Limit
	if grid.maxLimit > 0 && (limit == 0 || limit > grid.maxLimit) {
		limit = grid.maxLimit
	}
	if limit > 0 {
		// offset 0 only makes sense if limit is set
		qry = qry.Offset(args.Offset).Limit(limit)
	} else if args.Offset > 0 {
		qry = qry.Offset(args.Offset)
	}

	return qry, nil
}
