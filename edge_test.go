// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package lookup_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/lookup"
)

// edgeBad has a default that can't be set, so creating one fails.
type edgeBad struct {
	N int `default:"not a number"`
}

type edgeLeaf struct {
	N int
}

type edgeKey int

type edgeObj struct {
	Bad      *edgeBad
	PP       **edgeLeaf
	Bads     []edgeBad
	BadArray [1]edgeBad
	BadMap   map[string]edgeBad
	Any      map[string]any
	Keys     map[edgeKey]int
	N        int
}

func TestEdge_DefaultsFail(t *testing.T) {
	tests := []struct {
		name string
		path string
		run  func(obj any, path string) (any, error)
	}{
		{"get through nil pointer", "bad.n", lookup.Get},
		{"set through nil pointer", "bad.n", set(1)},
		{"create nil pointer", "bad", lookup.Create},
		{"get beyond slice", "bads[0].n", lookup.Get},
		{"set beyond slice", "bads[1].n", set(1)},
		{"get beyond array", "badarray[5].n", lookup.Get},
		{"get missing map key", "badmap[x].n", lookup.Get},
		{"set missing map key", "badmap[x].n", set(1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := &edgeObj{BadMap: map[string]edgeBad{}}

			_, err := tt.run(obj, tt.path)
			assert.ErrorContains(t, err, "set defaults failed")
		})
	}
}

func set(value any) func(obj any, path string) (any, error) {
	return func(obj any, path string) (any, error) {
		return lookup.Set(obj, path, value)
	}
}

func TestEdge_ExistsNilPointerToPointer(t *testing.T) {
	var leaf *edgeLeaf
	obj := &edgeObj{PP: &leaf}

	ok, err := lookup.Exists(obj, "pp.n")
	require.NoError(t, err)
	assert.False(t, ok)

	leaf = &edgeLeaf{N: 1}

	ok, err = lookup.Exists(obj, "pp.n")
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestEdge_GetMissingInterfaceMapKey(t *testing.T) {
	obj := &edgeObj{Any: map[string]any{"a": 1}}

	val, err := lookup.Get(obj, "any[missing]")
	require.NoError(t, err)
	assert.Nil(t, val)
	assert.NotContains(t, obj.Any, "missing")
}

func TestEdge_MapKeyHook(t *testing.T) {
	tests := []struct {
		name string
		hook func(txt string) (any, error)
		want map[edgeKey]int
		err  string
	}{
		{
			name: "convertible key",
			hook: func(string) (any, error) { return 3, nil },
			want: map[edgeKey]int{3: 1},
		},
		{
			name: "inconvertible key",
			hook: func(string) (any, error) { return "x", nil },
			err:  `invalid key "k" for lookup_test.edgeKey`,
		},
		{
			name: "nil key",
			hook: func(string) (any, error) { return nil, nil },
			err:  `invalid key "k" for lookup_test.edgeKey`,
		},
		{
			name: "failing hook",
			hook: func(string) (any, error) { return nil, errors.New("hook failed") },
			err:  "hook failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := &edgeObj{}
			hook := lookup.NewParserHookFor[edgeKey](tt.hook)

			_, err := lookup.Set(obj, "keys[k]", 1, hook)
			if tt.err != "" {
				assert.EqualError(t, err, tt.err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, obj.Keys)
		})
	}
}

func TestEdge_AssignHookWrongType(t *testing.T) {
	tests := []struct {
		name string
		hook func(txt string) (any, error)
		err  string
	}{
		{
			// reflect panics with a string
			name: "wrong type",
			hook: func(string) (any, error) { return "x", nil },
			err:  "reflect.Set: value of type string is not assignable to type int",
		},
		{
			// reflect panics with an error
			name: "nil",
			hook: func(string) (any, error) { return nil, nil },
			err:  "reflect: call of reflect.Value.Set on zero Value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := &edgeObj{N: 5}
			hook := lookup.NewParserHookFor[int](tt.hook)

			_, err := lookup.Set(obj, "n", "1", hook)
			assert.EqualError(t, err, tt.err)
			assert.Equal(t, 5, obj.N)
		})
	}
}

func TestEdge_ParseSliceHookReturnsNil(t *testing.T) {
	hook := lookup.NewParserHookFor[*int](func(string) (any, error) { return nil, nil })

	val, err := lookup.Parse("a,b", reflect.TypeFor[[]*int](), hook)
	require.NoError(t, err)
	assert.Equal(t, []*int{nil, nil}, val)
}

func TestEdge_ParseStructDefaultsFail(t *testing.T) {
	_, err := lookup.Parse("{}", reflect.TypeFor[edgeBad]())
	assert.ErrorContains(t, err, "set defaults failed")
}
