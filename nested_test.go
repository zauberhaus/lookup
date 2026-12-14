// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

// cspell:ignore arrayarray arrayslice intmapmap intptrmap intptrs leafptrs mapmap mapptr mapslice Ptrs slicearray slicemap sliceptr structarray structmap structptrmap

package lookup_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/lookup"
)

type nestedLeaf struct {
	Name string
	N    int
}

type nestedObj struct {
	StructMap    map[string]nestedLeaf
	StructPtrMap map[string]*nestedLeaf
	MapMap       map[string]map[string]int
	IntMapMap    map[int]map[int]string
	SliceMap     map[string][]int
	MapSlice     []map[string]int
	Matrix       [][]int
	Cube         [][][]int
	StructArray  [2]nestedLeaf
	ArrayArray   [2][2]int
	ArraySlice   [][2]int
	SliceArray   [2][]int
	SlicePtr     *[]int
	MapPtr       *map[string]int
	IntPtrs      []*int
	LeafPtrs     []*nestedLeaf
	IntPtrMap    map[string]*int
	Leaves       []nestedLeaf
	Deep         map[string][]map[string]nestedLeaf
}

func TestSet_Nested(t *testing.T) {
	tests := map[string]struct {
		path     string
		value    any
		expected func(obj *nestedObj) any
		want     any
	}{
		"struct field in map": {
			path:     "structmap[a].name",
			value:    "x",
			expected: func(o *nestedObj) any { return o.StructMap["a"] },
			want:     nestedLeaf{Name: "x"},
		},
		"struct field in pointer map": {
			path:     "structptrmap[a].n",
			value:    "3",
			expected: func(o *nestedObj) any { return *o.StructPtrMap["a"] },
			want:     nestedLeaf{N: 3},
		},
		"map in map": {
			path:     "mapmap[a][b]",
			value:    1,
			expected: func(o *nestedObj) any { return o.MapMap },
			want:     map[string]map[string]int{"a": {"b": 1}},
		},
		"int map in int map": {
			path:     "intmapmap[1][2]",
			value:    "x",
			expected: func(o *nestedObj) any { return o.IntMapMap },
			want:     map[int]map[int]string{1: {2: "x"}},
		},
		"slice in map": {
			path:     "slicemap[a][2]",
			value:    "7",
			expected: func(o *nestedObj) any { return o.SliceMap },
			want:     map[string][]int{"a": {0, 0, 7}},
		},
		"map in slice": {
			path:     "mapslice[1][k]",
			value:    5,
			expected: func(o *nestedObj) any { return o.MapSlice },
			want:     []map[string]int{nil, {"k": 5}},
		},
		"slice in slice": {
			path:     "matrix[1][2]",
			value:    9,
			expected: func(o *nestedObj) any { return o.Matrix },
			want:     [][]int{nil, {0, 0, 9}},
		},
		"three levels": {
			path:     "cube[0][1][0]",
			value:    4,
			expected: func(o *nestedObj) any { return o.Cube },
			want:     [][][]int{{nil, {4}}},
		},
		"struct field in array": {
			path:     "structarray[1].name",
			value:    "y",
			expected: func(o *nestedObj) any { return o.StructArray },
			want:     [2]nestedLeaf{{}, {Name: "y"}},
		},
		"array in array": {
			path:     "arrayarray[1][0]",
			value:    3,
			expected: func(o *nestedObj) any { return o.ArrayArray },
			want:     [2][2]int{{}, {3, 0}},
		},
		"array in slice": {
			path:     "arrayslice[1][1]",
			value:    3,
			expected: func(o *nestedObj) any { return o.ArraySlice },
			want:     [][2]int{{}, {0, 3}},
		},
		"slice in array": {
			path:     "slicearray[1][1]",
			value:    3,
			expected: func(o *nestedObj) any { return o.SliceArray },
			want:     [2][]int{nil, {0, 3}},
		},
		"pointer to slice": {
			path:     "sliceptr[1]",
			value:    2,
			expected: func(o *nestedObj) any { return *o.SlicePtr },
			want:     []int{0, 2},
		},
		"pointer to map": {
			path:     "mapptr[a]",
			value:    2,
			expected: func(o *nestedObj) any { return *o.MapPtr },
			want:     map[string]int{"a": 2},
		},
		"value into pointer element": {
			path:     "intptrs[0]",
			value:    2,
			expected: func(o *nestedObj) any { return *o.IntPtrs[0] },
			want:     2,
		},
		"string into pointer element": {
			path:     "intptrs[0]",
			value:    "2",
			expected: func(o *nestedObj) any { return *o.IntPtrs[0] },
			want:     2,
		},
		"value into pointer map": {
			path:     "intptrmap[a]",
			value:    2,
			expected: func(o *nestedObj) any { return *o.IntPtrMap["a"] },
			want:     2,
		},
		"pointer gaps stay nil": {
			path:     "leafptrs[2].name",
			value:    "z",
			expected: func(o *nestedObj) any { return o.LeafPtrs },
			want:     []*nestedLeaf{nil, nil, {Name: "z"}},
		},
		"value gaps get defaults": {
			path:     "leaves[1].n",
			value:    1,
			expected: func(o *nestedObj) any { return o.Leaves },
			want:     []nestedLeaf{{}, {N: 1}},
		},
		"deep": {
			path:     "deep[a][1][b].name",
			value:    "deep",
			expected: func(o *nestedObj) any { return o.Deep },
			want:     map[string][]map[string]nestedLeaf{"a": {nil, {"b": {Name: "deep"}}}},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var obj nestedObj

			_, err := lookup.Set(&obj, tt.path, tt.value)
			require.NoError(t, err)
			assert.Equal(t, tt.want, tt.expected(&obj))

			found, err := lookup.Exists(&obj, tt.path)
			require.NoError(t, err)
			assert.True(t, found)
		})
	}
}

func TestSet_NestedKeepsOtherValues(t *testing.T) {
	obj := nestedObj{
		StructMap: map[string]nestedLeaf{"a": {Name: "a", N: 1}, "b": {Name: "b"}},
		MapMap:    map[string]map[string]int{"a": {"x": 1}},
		Matrix:    [][]int{{1, 2}, {3}},
	}

	_, err := lookup.Set(&obj, "structmap[a].n", 2)
	require.NoError(t, err)
	assert.Equal(t, map[string]nestedLeaf{"a": {Name: "a", N: 2}, "b": {Name: "b"}}, obj.StructMap)

	_, err = lookup.Set(&obj, "mapmap[a][y]", 2)
	require.NoError(t, err)
	assert.Equal(t, map[string]map[string]int{"a": {"x": 1, "y": 2}}, obj.MapMap)

	_, err = lookup.Set(&obj, "matrix[1][1]", 4)
	require.NoError(t, err)
	assert.Equal(t, [][]int{{1, 2}, {3, 4}}, obj.Matrix)
}

func TestGet_Nested(t *testing.T) {
	obj := nestedObj{
		StructMap:   map[string]nestedLeaf{"a": {Name: "a"}},
		MapMap:      map[string]map[string]int{"a": {"b": 1}},
		Matrix:      [][]int{{1, 2}, {3}},
		StructArray: [2]nestedLeaf{{}, {Name: "y"}},
		SlicePtr:    &[]int{5},
		Deep:        map[string][]map[string]nestedLeaf{"a": {{"b": {N: 7}}}},
	}

	tests := map[string]any{
		"structmap[a].name":   "a",
		"mapmap[a][b]":        1,
		"matrix[1][0]":        3,
		"structarray[1].name": "y",
		"sliceptr[0]":         5,
		"deep[a][0][b].n":     7,
	}

	for path, expected := range tests {
		t.Run(path, func(t *testing.T) {
			val, err := lookup.Get(&obj, path)
			require.NoError(t, err)
			assert.Equal(t, expected, val)

			val, err = lookup.Get(obj, path)
			require.NoError(t, err, "a struct passed by value")
			assert.Equal(t, expected, val)
		})
	}
}

func TestGet_NestedDoesNotChangeTheObject(t *testing.T) {
	paths := []string{
		"structmap[x].name",
		"mapmap[x][y]",
		"matrix[3][1]",
		"sliceptr[2]",
		"mapptr[a]",
		"deep[a][1][b].name",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			var obj nestedObj

			_, err := lookup.Get(&obj, path)
			require.NoError(t, err)
			assert.Equal(t, nestedObj{}, obj)
		})
	}
}

func TestExists_Nested(t *testing.T) {
	obj := nestedObj{
		MapMap: map[string]map[string]int{"a": {"b": 1}},
		Matrix: [][]int{{1}},
	}

	tests := map[string]bool{
		"mapmap[a][b]":      true,
		"mapmap[a][x]":      false,
		"mapmap[x][b]":      false,
		"matrix[0][0]":      true,
		"matrix[0][1]":      false,
		"matrix[1][0]":      false,
		"structmap[a].name": false,
		"sliceptr[0]":       false,
	}

	for path, expected := range tests {
		t.Run(path, func(t *testing.T) {
			found, err := lookup.Exists(&obj, path)
			require.NoError(t, err)
			assert.Equal(t, expected, found)
		})
	}

	assert.Equal(t, nestedObj{
		MapMap: map[string]map[string]int{"a": {"b": 1}},
		Matrix: [][]int{{1}},
	}, obj, "exists changed the object")
}

func TestCreate_Nested(t *testing.T) {
	var obj nestedObj

	_, err := lookup.Create(&obj, "structptrmap[a]")
	require.NoError(t, err)
	assert.Equal(t, map[string]*nestedLeaf{"a": {}}, obj.StructPtrMap)

	_, err = lookup.Create(&obj, "mapmap[a][b]")
	require.NoError(t, err)
	assert.Equal(t, map[string]map[string]int{"a": {"b": 0}}, obj.MapMap)

	_, err = lookup.Create(&obj, "leafptrs[1]")
	require.NoError(t, err)
	assert.Equal(t, []*nestedLeaf{nil, {}}, obj.LeafPtrs)
}

func TestSet_MapNil(t *testing.T) {
	obj := nestedObj{
		IntPtrMap: map[string]*int{"a": new(int), "b": new(int)},
	}

	// nil removes the key
	_, err := lookup.Set(&obj, "intptrmap[a]", nil)
	require.NoError(t, err)
	assert.NotContains(t, obj.IntPtrMap, "a")

	// a typed nil is a value
	_, err = lookup.Set(&obj, "intptrmap[b]", (*int)(nil))
	require.NoError(t, err)
	assert.Contains(t, obj.IntPtrMap, "b")
	assert.Nil(t, obj.IntPtrMap["b"])
}

func TestSet_NilElement(t *testing.T) {
	obj := nestedObj{IntPtrs: []*int{new(int)}}

	_, err := lookup.Set(&obj, "intptrs[0]", nil)
	require.NoError(t, err)
	assert.Equal(t, []*int{nil}, obj.IntPtrs)
}

func TestSet_QuotedKeys(t *testing.T) {
	var obj nestedObj

	_, err := lookup.Set(&obj, `mapmap["a.b"]["x]y"]`, 1)
	require.NoError(t, err)
	assert.Equal(t, map[string]map[string]int{"a.b": {"x]y": 1}}, obj.MapMap)

	val, err := lookup.Get(&obj, `mapmap['a.b']['x]y']`)
	require.NoError(t, err)
	assert.Equal(t, 1, val)
}

func TestSet_NestedErrors(t *testing.T) {
	tests := map[string]struct {
		path     string
		value    any
		expected string
	}{
		"unclosed bracket": {
			path:     "mapmap[a",
			value:    1,
			expected: "field not found: mapmap[a",
		},
		"text after bracket": {
			path:     "mapmap[a]x",
			value:    1,
			expected: "field not found: mapmap[a]x",
		},
		"index into a value": {
			path:     "matrix[0][0][0]",
			value:    1,
			expected: "field is not a map",
		},
		"array isn't expandable": {
			path:     "structarray[2].name",
			value:    "x",
			expected: "array isn't expandable",
		},
		"invalid nested index": {
			path:     "matrix[0][-1]",
			value:    1,
			expected: "invalid index -1",
		},
		"invalid nested key": {
			path:     "intmapmap[1][x]",
			value:    "x",
			expected: `strconv.ParseInt: parsing "x": invalid syntax`,
		},
		"wrong type in map": {
			path:     "structmap[a].n",
			value:    struct{}{},
			expected: "invalid data type struct {} for int field",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var obj nestedObj

			_, err := lookup.Set(&obj, tt.path, tt.value)
			assert.EqualError(t, err, tt.expected)
		})
	}
}

func TestSet_NestedErrorKeepsTheMap(t *testing.T) {
	obj := nestedObj{StructMap: map[string]nestedLeaf{"a": {Name: "a", N: 1}}}

	_, err := lookup.Set(&obj, "structmap[a].n", "abc")
	require.Error(t, err)
	assert.Equal(t, map[string]nestedLeaf{"a": {Name: "a", N: 1}}, obj.StructMap)

	_, err = lookup.Set(&obj, "structmap[b].n", "abc")
	require.Error(t, err)
	assert.NotContains(t, obj.StructMap, "b")
}

type namedKey int

func TestSet_MapKeyTypes(t *testing.T) {
	var obj struct {
		Any   map[any]int
		Named map[namedKey]map[namedKey]string
	}

	_, err := lookup.Set(&obj, "any[a]", 1)
	require.NoError(t, err)
	assert.Equal(t, map[any]int{"a": 1}, obj.Any)

	_, err = lookup.Set(&obj, "named[1][2]", "x")
	require.NoError(t, err)
	assert.Equal(t, map[namedKey]map[namedKey]string{1: {2: "x"}}, obj.Named)
}
