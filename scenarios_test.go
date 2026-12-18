// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package lookup_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/lookup"
)

type scLeaf struct {
	N   int
	Ptr *scLeaf
}

func (l *scLeaf) String() string { return fmt.Sprint(l.N) }

type ScEmbedded struct {
	E int
}

type scObj struct {
	ScEmbedded
	Name     string
	S        []int
	Ptrs     []*scLeaf
	PA       *[2]int
	M        map[string]*scLeaf
	Self     *scObj
	Any      any
	Stringer fmt.Stringer
}

func TestScenario_CreatesNilValuesOnTheWay(t *testing.T) {
	t.Run("nil slice element", func(t *testing.T) {
		obj := &scObj{}

		val, err := lookup.Set(obj, "ptrs[1].n", 3)
		require.NoError(t, err)
		assert.Equal(t, 3, val)
		require.Len(t, obj.Ptrs, 2)
		assert.Nil(t, obj.Ptrs[0])
		assert.Equal(t, &scLeaf{N: 3}, obj.Ptrs[1])
	})

	t.Run("nil pointer to an array", func(t *testing.T) {
		obj := &scObj{}

		_, err := lookup.Set(obj, "pa[1]", 3)
		require.NoError(t, err)
		assert.Equal(t, &[2]int{0, 3}, obj.PA)
	})

	t.Run("nil pointer in a map", func(t *testing.T) {
		obj := &scObj{}

		_, err := lookup.Set(obj, "m[a].n", 3)
		require.NoError(t, err)
		assert.Equal(t, map[string]*scLeaf{"a": {N: 3}}, obj.M)
	})

	t.Run("self referencing struct", func(t *testing.T) {
		obj := &scObj{}

		_, err := lookup.Set(obj, "self.self.name", "deep")
		require.NoError(t, err)
		require.NotNil(t, obj.Self)
		require.NotNil(t, obj.Self.Self)
		assert.Equal(t, "deep", obj.Self.Self.Name)
		assert.Nil(t, obj.Self.Self.Self)
	})
}

func TestScenario_RootObject(t *testing.T) {
	obj := scObj{Name: "value"}

	t.Run("get and exists take a struct value", func(t *testing.T) {
		val, err := lookup.Get(obj, "name")
		require.NoError(t, err)
		assert.Equal(t, "value", val)

		ok, err := lookup.Exists(obj, "name")
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("set and create need a pointer", func(t *testing.T) {
		_, err := lookup.Set(obj, "name", "x")
		assert.EqualError(t, err, "set supports only struct pointers")

		_, err = lookup.Create(obj, "self")
		assert.EqualError(t, err, "create supports only struct pointers")
	})

	t.Run("no struct", func(t *testing.T) {
		var nilObj *scObj

		for _, root := range []any{nil, nilObj, map[string]int{}, 42} {
			_, err := lookup.Get(root, "name")
			assert.EqualError(t, err, "get supports only structs", "%T", root)

			_, err = lookup.Exists(root, "name")
			assert.EqualError(t, err, "exists supports only structs", "%T", root)

			_, err = lookup.Set(root, "name", "x")
			assert.EqualError(t, err, "set supports only structs", "%T", root)

			_, err = lookup.Create(root, "name")
			assert.EqualError(t, err, "create supports only structs", "%T", root)
		}
	})
}

type ScBase struct {
	ID     int
	Labels []string
}

type scHidden struct {
	Secret string
}

type ScDeep struct {
	ScBase
	Level int
}

type scPromoted struct {
	ScDeep
	*ScEmbedded
	scHidden
	*copyLeaf
	Level string
}

func TestScenario_Embedded(t *testing.T) {
	obj := &scObj{ScEmbedded: ScEmbedded{E: 1}}

	val, err := lookup.Get(obj, "scembedded.e")
	require.NoError(t, err)
	assert.Equal(t, 1, val)

	_, err = lookup.Set(obj, "scembedded.e", 2)
	require.NoError(t, err)
	assert.Equal(t, 2, obj.E)
}

func TestScenario_PromotedFields(t *testing.T) {
	t.Run("embedded struct value", func(t *testing.T) {
		obj := &scObj{ScEmbedded: ScEmbedded{E: 1}}

		val, err := lookup.Get(obj, "e")
		require.NoError(t, err)
		assert.Equal(t, 1, val)

		ok, err := lookup.Exists(obj, "e")
		require.NoError(t, err)
		assert.True(t, ok)

		_, err = lookup.Set(obj, "E", 2)
		require.NoError(t, err)
		assert.Equal(t, 2, obj.E)
	})

	t.Run("nested embedding", func(t *testing.T) {
		obj := &scPromoted{}

		_, err := lookup.Set(obj, "id", 7)
		require.NoError(t, err)
		assert.Equal(t, 7, obj.ID)

		_, err = lookup.Set(obj, "labels[1]", "b")
		require.NoError(t, err)
		assert.Equal(t, []string{"", "b"}, obj.Labels)

		val, err := lookup.Get(obj, "scdeep.scbase.id")
		require.NoError(t, err)
		assert.Equal(t, 7, val)
	})

	t.Run("a shallower field hides a deeper one", func(t *testing.T) {
		obj := &scPromoted{ScDeep: ScDeep{Level: 1}}

		_, err := lookup.Set(obj, "level", "outer")
		require.NoError(t, err)
		assert.Equal(t, "outer", obj.Level)
		assert.Equal(t, 1, obj.ScDeep.Level)

		val, err := lookup.Get(obj, "scdeep.level")
		require.NoError(t, err)
		assert.Equal(t, 1, val)
	})

	t.Run("nil embedded pointer", func(t *testing.T) {
		obj := &scPromoted{}

		ok, err := lookup.Exists(obj, "e")
		require.NoError(t, err)
		assert.False(t, ok)

		val, err := lookup.Get(obj, "e")
		require.NoError(t, err)
		assert.Equal(t, 0, val)
		assert.Nil(t, obj.ScEmbedded)

		_, err = lookup.Set(obj, "e", 3)
		require.NoError(t, err)
		require.NotNil(t, obj.ScEmbedded)
		assert.Equal(t, 3, obj.E)
	})

	t.Run("embedded unexported type", func(t *testing.T) {
		obj := &scPromoted{}

		_, err := lookup.Set(obj, "secret", "s")
		require.NoError(t, err)
		assert.Equal(t, "s", obj.Secret)

		val, err := lookup.Get(obj, "secret")
		require.NoError(t, err)
		assert.Equal(t, "s", val)

		// the embedded field itself is unexported
		_, err = lookup.Get(obj, "schidden.secret")
		assert.EqualError(t, err, "field schidden is not exported")
	})

	t.Run("embedded pointer to an unexported type", func(t *testing.T) {
		obj := &scPromoted{}

		val, err := lookup.Get(obj, "name")
		require.NoError(t, err)
		assert.Equal(t, "", val)

		// the nil pointer can't be set without unsafe
		_, err = lookup.Set(obj, "name", "x")
		assert.EqualError(t, err, "field isn't addressable: *lookup_test.copyLeaf")

		obj.copyLeaf = &copyLeaf{}

		_, err = lookup.Set(obj, "name", "x")
		require.NoError(t, err)
		assert.Equal(t, "x", obj.Name)
	})

	t.Run("ambiguous at the same depth", func(t *testing.T) {
		type A struct{ X int }
		type B struct{ X int }
		type both struct {
			A
			B
		}

		obj := &both{}

		_, err := lookup.Get(obj, "x")
		assert.EqualError(t, err, "field x matches more than one field: A.X and B.X")

		_, err = lookup.Set(obj, "a.x", 1)
		require.NoError(t, err)
		assert.Equal(t, 1, obj.A.X)
	})

	t.Run("embedded pointer cycle", func(t *testing.T) {
		type node struct {
			*node
			Value int
		}

		obj := &node{node: &node{Value: 2}, Value: 1}

		val, err := lookup.Get(obj, "value")
		require.NoError(t, err)
		assert.Equal(t, 1, val)

		_, err = lookup.Get(obj, "missing")
		assert.EqualError(t, err, "field not found: missing")
	})
}

func TestScenario_AmbiguousFieldName(t *testing.T) {
	type ambiguous struct {
		Name string
		NAME string
	}

	obj := &ambiguous{Name: "a", NAME: "b"}
	want := "field name matches more than one field: Name and NAME"

	_, err := lookup.Get(obj, "name")
	assert.EqualError(t, err, want)

	_, err = lookup.Exists(obj, "NAME")
	assert.EqualError(t, err, want)

	_, err = lookup.Set(obj, "Name", "x")
	assert.EqualError(t, err, want)

	_, err = lookup.Create(obj, "name")
	assert.EqualError(t, err, want)

	assert.Equal(t, &ambiguous{Name: "a", NAME: "b"}, obj)
}

func TestScenario_UnexportedFieldWithTheSameName(t *testing.T) {
	type obj struct {
		name   string
		Name   string
		hidden int
	}

	o := &obj{name: "unexported"}

	// only exported fields count, so the name isn't ambiguous
	_, err := lookup.Set(o, "name", "exported")
	require.NoError(t, err)
	assert.Equal(t, "exported", o.Name)
	assert.Equal(t, "unexported", o.name)

	_, err = lookup.Get(o, "hidden")
	assert.EqualError(t, err, "field hidden is not exported")
}

func TestScenario_Interface(t *testing.T) {
	t.Run("pointer to a struct", func(t *testing.T) {
		leaf := &scLeaf{N: 1}
		obj := &scObj{Any: leaf}

		val, err := lookup.Get(obj, "any.n")
		require.NoError(t, err)
		assert.Equal(t, 1, val)

		ok, err := lookup.Exists(obj, "any.n")
		require.NoError(t, err)
		assert.True(t, ok)

		_, err = lookup.Set(obj, "any.n", 2)
		require.NoError(t, err)
		assert.Same(t, leaf, obj.Any)
		assert.Equal(t, 2, leaf.N)
	})

	t.Run("struct value", func(t *testing.T) {
		obj := &scObj{Any: scLeaf{N: 1}}

		_, err := lookup.Set(obj, "any.n", 2)
		require.NoError(t, err)
		assert.Equal(t, scLeaf{N: 2}, obj.Any)
	})

	t.Run("create below an interface", func(t *testing.T) {
		obj := &scObj{Any: &scLeaf{}}

		val, err := lookup.Create(obj, "any.ptr")
		require.NoError(t, err)
		assert.Equal(t, &scLeaf{}, val)
		assert.Same(t, val, obj.Any.(*scLeaf).Ptr)
	})

	t.Run("typed nil pointer", func(t *testing.T) {
		var leaf *scLeaf

		obj := &scObj{Any: leaf}

		ok, err := lookup.Exists(obj, "any.n")
		require.NoError(t, err)
		assert.False(t, ok)

		val, err := lookup.Get(obj, "any.n")
		require.NoError(t, err)
		assert.Equal(t, 0, val)
		assert.Nil(t, obj.Any.(*scLeaf))

		_, err = lookup.Set(obj, "any.n", 3)
		require.NoError(t, err)
		assert.Equal(t, &scLeaf{N: 3}, obj.Any)
	})

	t.Run("nil interface", func(t *testing.T) {
		obj := &scObj{}

		ok, err := lookup.Exists(obj, "any.n")
		require.NoError(t, err)
		assert.False(t, ok)

		val, err := lookup.Get(obj, "any.n")
		require.NoError(t, err)
		assert.Nil(t, val)

		_, err = lookup.Set(obj, "any.n", 1)
		assert.EqualError(t, err, "can't walk into a nil interface {}")

		_, err = lookup.Create(obj, "any.ptr")
		assert.EqualError(t, err, "can't walk into a nil interface {}")

		assert.Nil(t, obj.Any)
	})

	t.Run("no struct", func(t *testing.T) {
		obj := &scObj{Any: 42}

		_, err := lookup.Get(obj, "any.n")
		assert.EqualError(t, err, "field isn't a struct")
	})

	t.Run("maps and slices", func(t *testing.T) {
		obj := &scObj{Any: map[string]any{"list": []any{1, map[string]any{"x": 1}}}}

		val, err := lookup.Get(obj, "any[list][1][x]")
		require.NoError(t, err)
		assert.Equal(t, 1, val)

		_, err = lookup.Set(obj, "any[list][1][x]", "changed")
		require.NoError(t, err)

		_, err = lookup.Set(obj, "any[list][0]", 2)
		require.NoError(t, err)

		assert.Equal(t, map[string]any{"list": []any{2, map[string]any{"x": "changed"}}}, obj.Any)
	})

	t.Run("missing key of a map of interfaces", func(t *testing.T) {
		obj := &scObj{Any: map[string]any{}}

		_, err := lookup.Set(obj, "any[missing][x]", 1)
		assert.EqualError(t, err, "can't walk into a nil interface {}")
	})

	t.Run("non-empty interface", func(t *testing.T) {
		obj := &scObj{Stringer: &scLeaf{N: 1}}

		_, err := lookup.Set(obj, "stringer.n", 5)
		require.NoError(t, err)
		assert.Equal(t, "5", obj.Stringer.String())
	})
}

func TestScenario_ValidPaths(t *testing.T) {
	tests := map[string]any{
		"name":       "n",
		" name ":     "n",
		"NAME":       "n",
		"'name'":     "n",
		"s[0]":       1,
		"s[01]":      2,
		"self.name":  "inner",
		"m[a].n":     4,
		"m['a.b'].n": 5,
	}

	for path, want := range tests {
		t.Run(path, func(t *testing.T) {
			obj := &scObj{
				Name: "n",
				S:    []int{1, 2},
				Self: &scObj{Name: "inner"},
				M:    map[string]*scLeaf{"a": {N: 4}, "a.b": {N: 5}},
			}

			val, err := lookup.Get(obj, path)
			require.NoError(t, err)
			assert.Equal(t, want, val)
		})
	}

	t.Run("empty index appends", func(t *testing.T) {
		obj := &scObj{S: []int{1}}

		_, err := lookup.Set(obj, "s[]", 2)
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2}, obj.S)
	})
}

func TestScenario_MaxIndex(t *testing.T) {
	obj := &scObj{}

	// the largest index is still allowed: get doesn't grow the slice
	val, err := lookup.Get(obj, "s[10000000]")
	require.NoError(t, err)
	assert.Equal(t, 0, val)
	assert.Nil(t, obj.S)

	ok, err := lookup.Exists(obj, "s[10000000]")
	require.NoError(t, err)
	assert.False(t, ok)

	val, err = lookup.Get(obj, "s[010000000]")
	require.NoError(t, err)
	assert.Equal(t, 0, val)

	_, err = lookup.Set(obj, "s[10000001]", 1)
	assert.ErrorIs(t, err, lookup.ErrInvalidIndex)
	assert.Nil(t, obj.S)

	_, err = lookup.Get(obj, "pa[10000001]")
	assert.ErrorIs(t, err, lookup.ErrInvalidIndex)
}

func TestScenario_InvalidPaths(t *testing.T) {
	tests := []struct {
		path string
		is   error
		err  string
	}{
		{".", lookup.ErrInvalidPath, `invalid path ".": missing field name`},
		{" ", lookup.ErrInvalidPath, `invalid path " ": missing field name`},
		{"a..b", lookup.ErrInvalidPath, `invalid path "a..b": missing field name`},
		{"name.", lookup.ErrInvalidPath, `invalid path "name.": missing field name`},
		{".name", lookup.ErrInvalidPath, `invalid path ".name": missing field name`},
		{"[0]", lookup.ErrInvalidPath, `invalid path "[0]": missing field name`},
		{"s.[0]", lookup.ErrInvalidPath, `invalid path "s.[0]": missing field name`},
		{"s[", lookup.ErrInvalidPath, `invalid path "s[": malformed brackets in "s["`},
		{"s[0", lookup.ErrInvalidPath, `invalid path "s[0": malformed brackets in "s[0"`},
		{"s[0]x", lookup.ErrInvalidPath, `invalid path "s[0]x": malformed brackets in "s[0]x"`},
		{"s[0]]", lookup.ErrInvalidPath, `invalid path "s[0]]": malformed brackets in "s[0]]"`},
		{"s]", lookup.ErrInvalidPath, `invalid path "s]": malformed brackets in "s]"`},
		{"s]0[", lookup.ErrInvalidPath, `invalid path "s]0[": malformed brackets in "s]0["`},
		{"s[+1]", lookup.ErrInvalidIndex, `invalid index "+1"`},
		{"s[-1]", lookup.ErrInvalidIndex, `invalid index "-1"`},
		{"s[ 0 ]", lookup.ErrInvalidIndex, `invalid index " 0 "`},
		{"s[1e3]", lookup.ErrInvalidIndex, `invalid index "1e3"`},
		{"s[x]", lookup.ErrInvalidIndex, `invalid index "x"`},
		{"s[10000001]", lookup.ErrInvalidIndex, `invalid index "10000001": larger than 10000000`},
		{"s[99999999999999999999]", lookup.ErrInvalidIndex, `invalid index "99999999999999999999": larger than 10000000`},
		{"name[0]", lookup.ErrNotIndexable, "field is not a slice, array or map"},
		{"name[x]", lookup.ErrNotIndexable, "field is not a slice, array or map"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			obj := &scObj{Name: "n", S: []int{1}}

			_, err := lookup.Get(obj, tt.path)
			assert.ErrorIs(t, err, tt.is)
			assert.EqualError(t, err, tt.err)

			_, err = lookup.Exists(obj, tt.path)
			assert.EqualError(t, err, tt.err)

			_, err = lookup.Set(obj, tt.path, 1)
			assert.EqualError(t, err, tt.err)

			_, err = lookup.Create(obj, tt.path)
			assert.EqualError(t, err, tt.err)

			assert.Equal(t, &scObj{Name: "n", S: []int{1}}, obj)
		})
	}
}
