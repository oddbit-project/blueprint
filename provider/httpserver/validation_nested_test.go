// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package httpserver

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

type ptrRule struct{ Bad bool }

func (p *ptrRule) Validate() error {
	if p.Bad {
		return errors.New("bad")
	}
	return nil
}

func TestValidateNestedPointerReceivers(t *testing.T) {
	type level2 struct {
		Rule ptrRule `json:"rule"`
	}
	type level1 struct {
		Next level2 `json:"next"`
	}
	type embedded struct {
		Rule ptrRule `json:"rule"`
	}
	bad := ptrRule{Bad: true}
	badPtr := &bad
	var badAny any = bad
	tests := map[string]struct {
		obj  any
		path string
	}{
		"depth two":        {&level1{Next: level2{Rule: bad}}, "next.rule"},
		"non-pointer root": {level1{Next: level2{Rule: bad}}, "next.rule"},
		"array":            {&struct{ A [2]ptrRule }{[2]ptrRule{{}, bad}}, "A[1]"},
		"slice of structs": {&struct{ A []level2 }{[]level2{{Rule: bad}}}, "A[0].rule"},
		"map value":        {&struct{ M map[string]ptrRule }{map[string]ptrRule{"k": bad}}, "M[k]"},
		"map of structs":   {&struct{ M map[string]level2 }{map[string]level2{"k": {Rule: bad}}}, "M[k].rule"},
		"interface":        {&struct{ I any }{bad}, "I"},
		"pointer twice":    {&struct{ P **ptrRule }{&badPtr}, "P"},
		"interface ptr":    {&struct{ I *any }{&badAny}, "I"},
		"embedded":         {&struct{ embedded }{embedded{Rule: bad}}, "rule"},
		"pointer":          {&struct{ P *ptrRule }{&bad}, "P"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var fieldErr *FieldError
			if assert.ErrorAs(t, validateNested(tt.obj, ""), &fieldErr) {
				assert.Equal(t, tt.path, fieldErr.Field)
			}
		})
	}
	assert.NoError(t, validateNested(&struct {
		P *ptrRule
		I any
		M map[string]*ptrRule
	}{M: map[string]*ptrRule{"k": nil}}, ""))
}
