// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package lookup_test

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/lookup"
)

type copyLeaf struct {
	Name string
	Tags []string
}

// CopyBase is exported so that it can be embedded as an exported field.
type CopyBase struct {
	Tags []string
}

type copyNode struct {
	Name     string
	Leaf     copyLeaf
	LeafPtr  *copyLeaf
	Leaves   []copyLeaf
	Ptrs     []*copyLeaf
	ByKey    map[string]copyLeaf
	PtrByKey map[string]*copyLeaf
	Array    [2]copyLeaf
	Any      any
	Next     *copyNode
	hidden   []string
}

func (n copyNode) Hidden() []string { return n.hidden }

func newCopyNode() copyNode {
	return copyNode{
		Name:     "root",
		Leaf:     copyLeaf{Name: "leaf", Tags: []string{"a", "b"}},
		LeafPtr:  &copyLeaf{Name: "ptr", Tags: []string{"c"}},
		Leaves:   []copyLeaf{{Name: "l0", Tags: []string{"d"}}},
		Ptrs:     []*copyLeaf{{Name: "p0", Tags: []string{"e"}}, nil},
		ByKey:    map[string]copyLeaf{"k": {Name: "m", Tags: []string{"f"}}},
		PtrByKey: map[string]*copyLeaf{"k": {Name: "pm", Tags: []string{"g"}}, "nil": nil},
		Array:    [2]copyLeaf{{Name: "a0", Tags: []string{"h"}}, {Name: "a1"}},
		Any:      map[string]any{"x": []any{1, "two", map[string]any{"three": 3}}},
		Next:     &copyNode{Name: "next", Leaf: copyLeaf{Tags: []string{"i"}}},
		hidden:   []string{"secret"},
	}
}

// deepCopy runs DeepCopy with the value passed either directly or wrapped in a
// reflect.Value and returns the result as a T.
func deepCopy[T any](t *testing.T, val T, asValue bool) T {
	t.Helper()

	var got reflect.Value
	if asValue {
		got = lookup.DeepCopy(reflect.ValueOf(val))
	} else {
		got = lookup.DeepCopy(val)
	}

	require.True(t, got.IsValid())

	res, ok := reflect.TypeAssert[T](got)
	require.True(t, ok, "unexpected type %v", got.Type())

	return res
}

// inputs runs fn once with the value passed directly and once as reflect.Value.
func inputs(t *testing.T, fn func(t *testing.T, asValue bool)) {
	t.Helper()

	t.Run("any", func(t *testing.T) { fn(t, false) })
	t.Run("reflect.Value", func(t *testing.T) { fn(t, true) })
}

func TestDeepCopy_Nil(t *testing.T) {
	assert.False(t, lookup.DeepCopy(nil).IsValid())
	assert.False(t, lookup.DeepCopy(reflect.Value{}).IsValid())
}

func TestDeepCopy_Scalars(t *testing.T) {
	tests := []struct {
		name string
		val  any
	}{
		{"bool", true},
		{"int", 42},
		{"int8", int8(-8)},
		{"uint64", uint64(64)},
		{"float64", 3.14},
		{"complex128", complex(1, 2)},
		{"string", "hello"},
		{"named", reflect.Int},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inputs(t, func(t *testing.T, asValue bool) {
				got := deepCopy(t, tt.val, asValue)
				assert.Equal(t, tt.val, got)
			})
		})
	}
}

func TestDeepCopy_FuncAndChan(t *testing.T) {
	ch := make(chan int, 1)
	fn := func() int { return 7 }

	inputs(t, func(t *testing.T, asValue bool) {
		// channels and funcs are reference types that are returned unchanged
		gotCh := deepCopy(t, ch, asValue)
		assert.Equal(t, ch, gotCh)

		gotFn := deepCopy(t, fn, asValue)
		assert.Equal(t, 7, gotFn())

		var nilCh chan int
		assert.Nil(t, deepCopy(t, nilCh, asValue))
	})
}

func TestDeepCopy_Pointer(t *testing.T) {
	inputs(t, func(t *testing.T, asValue bool) {
		t.Run("nil", func(t *testing.T) {
			var p *copyLeaf

			got := deepCopy(t, p, asValue)
			assert.Nil(t, got)
		})

		t.Run("scalar", func(t *testing.T) {
			v := 5
			got := deepCopy(t, &v, asValue)

			require.NotNil(t, got)
			assert.NotSame(t, &v, got)
			assert.Equal(t, 5, *got)

			*got = 6
			assert.Equal(t, 5, v)
		})

		t.Run("struct", func(t *testing.T) {
			src := &copyLeaf{Name: "n", Tags: []string{"a"}}
			got := deepCopy(t, src, asValue)

			assert.NotSame(t, src, got)
			assert.Equal(t, src, got)

			got.Name = "changed"
			got.Tags[0] = "changed"
			assert.Equal(t, "n", src.Name)
			assert.Equal(t, "a", src.Tags[0])
		})

		t.Run("pointer to pointer", func(t *testing.T) {
			v := "x"
			p := &v
			pp := &p

			got := deepCopy(t, pp, asValue)
			assert.NotSame(t, pp, got)
			assert.NotSame(t, p, *got)
			assert.Equal(t, "x", **got)

			**got = "y"
			assert.Equal(t, "x", v)
		})

		t.Run("pointer to nil pointer", func(t *testing.T) {
			var p *int
			pp := &p

			got := deepCopy(t, pp, asValue)
			assert.NotSame(t, pp, got)
			assert.Nil(t, *got)
		})

		t.Run("pointer to slice", func(t *testing.T) {
			s := []int{1, 2}
			got := deepCopy(t, &s, asValue)

			(*got)[0] = 9
			assert.Equal(t, []int{1, 2}, s)
		})

		t.Run("pointer to map", func(t *testing.T) {
			m := map[string]int{"a": 1}
			got := deepCopy(t, &m, asValue)

			(*got)["a"] = 9
			(*got)["b"] = 2
			assert.Equal(t, map[string]int{"a": 1}, m)
		})

		t.Run("pointer to interface", func(t *testing.T) {
			var i any = []int{1, 2}
			got := deepCopy(t, &i, asValue)

			assert.Equal(t, i, *got)
			(*got).([]int)[0] = 9
			assert.Equal(t, []int{1, 2}, i)
		})
	})
}

func TestDeepCopy_Interface(t *testing.T) {
	// a reflect.Value of kind Interface is only reachable via an element of a
	// container or the element of a pointer to an interface
	t.Run("nil", func(t *testing.T) {
		var i any
		v := reflect.ValueOf(&i).Elem()
		require.Equal(t, reflect.Interface, v.Kind())

		got := lookup.DeepCopy(v)
		require.True(t, got.IsValid())
		assert.Equal(t, reflect.Interface, got.Kind())
		assert.True(t, got.IsNil())
	})

	t.Run("scalar", func(t *testing.T) {
		var i any = 42
		got := lookup.DeepCopy(reflect.ValueOf(&i).Elem())

		assert.Equal(t, reflect.Interface, got.Kind())
		assert.Equal(t, 42, got.Interface())
	})

	t.Run("slice", func(t *testing.T) {
		var i any = []string{"a"}
		got := lookup.DeepCopy(reflect.ValueOf(&i).Elem())

		assert.Equal(t, reflect.Interface, got.Kind())
		got.Interface().([]string)[0] = "changed"
		assert.Equal(t, []string{"a"}, i)
	})

	t.Run("map", func(t *testing.T) {
		var i any = map[string]int{"a": 1}
		got := lookup.DeepCopy(reflect.ValueOf(&i).Elem())

		got.Interface().(map[string]int)["a"] = 2
		assert.Equal(t, map[string]int{"a": 1}, i)
	})

	t.Run("pointer", func(t *testing.T) {
		var i any = &copyLeaf{Name: "n"}
		got := lookup.DeepCopy(reflect.ValueOf(&i).Elem())

		p := got.Interface().(*copyLeaf)
		assert.NotSame(t, i, p)
		p.Name = "changed"
		assert.Equal(t, "n", i.(*copyLeaf).Name)
	})

	t.Run("struct", func(t *testing.T) {
		var i any = copyLeaf{Name: "n", Tags: []string{"a"}}
		got := lookup.DeepCopy(reflect.ValueOf(&i).Elem())

		got.Interface().(copyLeaf).Tags[0] = "changed"
		assert.Equal(t, "a", i.(copyLeaf).Tags[0])
	})

	t.Run("non-empty interface", func(t *testing.T) {
		var s interface{ Hidden() []string } = copyNode{hidden: []string{"x"}}
		got := lookup.DeepCopy(reflect.ValueOf(&s).Elem())

		assert.Equal(t, reflect.Interface, got.Kind())
		assert.Equal(t, s.Hidden(), got.Interface().(interface{ Hidden() []string }).Hidden())
	})
}

func TestDeepCopy_Struct(t *testing.T) {
	inputs(t, func(t *testing.T, asValue bool) {
		t.Run("empty", func(t *testing.T) {
			assert.Equal(t, struct{}{}, deepCopy(t, struct{}{}, asValue))
		})

		t.Run("zero", func(t *testing.T) {
			assert.Equal(t, copyNode{}, deepCopy(t, copyNode{}, asValue))
		})

		t.Run("flat", func(t *testing.T) {
			src := copyLeaf{Name: "n", Tags: []string{"a", "b"}}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			got.Tags[0] = "changed"
			assert.Equal(t, "a", src.Tags[0])
		})

		t.Run("unexported fields are copied shallow", func(t *testing.T) {
			src := copyNode{Name: "n", hidden: []string{"secret"}}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			require.Len(t, got.Hidden(), 1)
			// unexported fields cannot be set without unsafe and share memory
			got.Hidden()[0] = "changed"
			assert.Equal(t, "changed", src.Hidden()[0])
		})

		t.Run("anonymous struct", func(t *testing.T) {
			src := struct {
				A []int
				B map[string]int
			}{A: []int{1}, B: map[string]int{"x": 1}}

			got := deepCopy(t, src, asValue)
			assert.Equal(t, src, got)

			got.A[0] = 9
			got.B["x"] = 9
			assert.Equal(t, 1, src.A[0])
			assert.Equal(t, 1, src.B["x"])
		})

		t.Run("embedded", func(t *testing.T) {
			type embedded struct {
				CopyBase
				Extra []int
			}

			src := embedded{CopyBase: CopyBase{Tags: []string{"a"}}, Extra: []int{1}}
			got := deepCopy(t, src, asValue)
			assert.Equal(t, src, got)

			got.Tags[0] = "changed"
			got.Extra[0] = 9
			assert.Equal(t, "a", src.Tags[0])
			assert.Equal(t, 1, src.Extra[0])
		})

		t.Run("embedded unexported type", func(t *testing.T) {
			type embedded struct {
				copyLeaf
				Extra []int
			}

			src := embedded{copyLeaf: copyLeaf{Name: "n", Tags: []string{"a"}}, Extra: []int{1}}
			got := deepCopy(t, src, asValue)
			assert.Equal(t, src, got)

			// the exported fields of an embedded unexported type are settable
			got.Tags[0] = "changed"
			got.Extra[0] = 9
			assert.Equal(t, "a", src.Tags[0])
			assert.Equal(t, 1, src.Extra[0])
		})

		t.Run("nested embedded unexported types", func(t *testing.T) {
			type inner struct {
				copyLeaf
				Inner []int
			}

			type outer struct {
				inner
			}

			src := outer{inner: inner{copyLeaf: copyLeaf{Tags: []string{"a"}}, Inner: []int{1}}}
			got := deepCopy(t, src, asValue)
			assert.Equal(t, src, got)

			got.Tags[0] = "changed"
			got.Inner[0] = 9
			assert.Equal(t, "a", src.Tags[0])
			assert.Equal(t, 1, src.Inner[0])
		})

		t.Run("embedded unexported type with unexported fields", func(t *testing.T) {
			type embedded struct {
				copyNode
			}

			src := embedded{copyNode: copyNode{Leaves: []copyLeaf{{Name: "l"}}, hidden: []string{"secret"}}}
			got := deepCopy(t, src, asValue)
			assert.Equal(t, src, got)

			got.Leaves[0].Name = "changed"
			assert.Equal(t, "l", src.Leaves[0].Name)

			// unexported fields cannot be set without unsafe and stay shared
			got.hidden[0] = "changed"
			assert.Equal(t, "changed", src.hidden[0])
		})

		t.Run("embedded pointer to unexported type is copied shallow", func(t *testing.T) {
			type embedded struct {
				*copyLeaf
			}

			src := embedded{copyLeaf: &copyLeaf{Name: "n"}}
			got := deepCopy(t, src, asValue)
			assert.Equal(t, src, got)

			// the pointer field is unexported and cannot be replaced by a copy
			assert.Same(t, src.copyLeaf, got.copyLeaf)
		})

		t.Run("nested", func(t *testing.T) {
			src := newCopyNode()
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			assertNodeIndependent(t, &src, &got)
		})
	})
}

func TestDeepCopy_Slice(t *testing.T) {
	inputs(t, func(t *testing.T, asValue bool) {
		t.Run("nil", func(t *testing.T) {
			var s []int
			got := deepCopy(t, s, asValue)
			assert.Nil(t, got)
		})

		t.Run("empty", func(t *testing.T) {
			got := deepCopy(t, []int{}, asValue)
			assert.NotNil(t, got)
			assert.Empty(t, got)
		})

		t.Run("scalars", func(t *testing.T) {
			src := []int{1, 2, 3}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			got[0] = 9
			assert.Equal(t, 1, src[0])
		})

		t.Run("capacity is trimmed", func(t *testing.T) {
			src := make([]int, 2, 10)
			got := deepCopy(t, src, asValue)

			assert.Len(t, got, 2)
			assert.Equal(t, 2, cap(got))
		})

		t.Run("slices", func(t *testing.T) {
			src := [][]int{{1}, nil, {}}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			assert.Nil(t, got[1])
			assert.NotNil(t, got[2])
			got[0][0] = 9
			assert.Equal(t, 1, src[0][0])
		})

		t.Run("pointers", func(t *testing.T) {
			src := []*copyLeaf{{Name: "a"}, nil}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			assert.NotSame(t, src[0], got[0])
			assert.Nil(t, got[1])
			got[0].Name = "changed"
			assert.Equal(t, "a", src[0].Name)
		})

		t.Run("maps", func(t *testing.T) {
			src := []map[string]int{{"a": 1}, nil}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			assert.Nil(t, got[1])
			got[0]["a"] = 9
			assert.Equal(t, 1, src[0]["a"])
		})

		t.Run("structs", func(t *testing.T) {
			src := []copyLeaf{{Name: "a", Tags: []string{"x"}}}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			got[0].Tags[0] = "changed"
			assert.Equal(t, "x", src[0].Tags[0])
		})

		t.Run("arrays", func(t *testing.T) {
			src := [][2][]int{{{1}, {2}}}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			got[0][1][0] = 9
			assert.Equal(t, 2, src[0][1][0])
		})

		t.Run("interfaces", func(t *testing.T) {
			src := []any{1, "s", nil, []int{1}, map[string]any{"a": []int{2}}, &copyLeaf{Name: "p"}}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			assert.Nil(t, got[2])

			got[3].([]int)[0] = 9
			got[4].(map[string]any)["a"].([]int)[0] = 9
			got[5].(*copyLeaf).Name = "changed"

			assert.Equal(t, 1, src[3].([]int)[0])
			assert.Equal(t, 2, src[4].(map[string]any)["a"].([]int)[0])
			assert.Equal(t, "p", src[5].(*copyLeaf).Name)
		})
	})
}

func TestDeepCopy_Array(t *testing.T) {
	inputs(t, func(t *testing.T, asValue bool) {
		t.Run("empty", func(t *testing.T) {
			assert.Equal(t, [0]int{}, deepCopy(t, [0]int{}, asValue))
		})

		t.Run("scalars", func(t *testing.T) {
			src := [3]int{1, 2, 3}
			assert.Equal(t, src, deepCopy(t, src, asValue))
		})

		t.Run("slices", func(t *testing.T) {
			src := [2][]int{{1}, nil}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			assert.Nil(t, got[1])
			got[0][0] = 9
			assert.Equal(t, 1, src[0][0])
		})

		t.Run("pointers", func(t *testing.T) {
			src := [2]*int{new(int), nil}
			got := deepCopy(t, src, asValue)

			assert.NotSame(t, src[0], got[0])
			assert.Nil(t, got[1])
			*got[0] = 9
			assert.Equal(t, 0, *src[0])
		})

		t.Run("maps", func(t *testing.T) {
			src := [1]map[string]int{{"a": 1}}
			got := deepCopy(t, src, asValue)

			got[0]["a"] = 9
			assert.Equal(t, 1, src[0]["a"])
		})

		t.Run("arrays", func(t *testing.T) {
			src := [2][2]int{{1, 2}, {3, 4}}
			assert.Equal(t, src, deepCopy(t, src, asValue))
		})

		t.Run("structs", func(t *testing.T) {
			src := [1]copyLeaf{{Tags: []string{"a"}}}
			got := deepCopy(t, src, asValue)

			got[0].Tags[0] = "changed"
			assert.Equal(t, "a", src[0].Tags[0])
		})

		t.Run("interfaces", func(t *testing.T) {
			src := [2]any{[]int{1}, nil}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			got[0].([]int)[0] = 9
			assert.Equal(t, 1, src[0].([]int)[0])
		})
	})
}

func TestDeepCopy_Map(t *testing.T) {
	inputs(t, func(t *testing.T, asValue bool) {
		t.Run("nil", func(t *testing.T) {
			var m map[string]int
			assert.Nil(t, deepCopy(t, m, asValue))
		})

		t.Run("empty", func(t *testing.T) {
			got := deepCopy(t, map[string]int{}, asValue)
			assert.NotNil(t, got)
			assert.Empty(t, got)
		})

		t.Run("scalars", func(t *testing.T) {
			src := map[string]int{"a": 1, "b": 2}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			got["a"] = 9
			got["c"] = 3
			delete(got, "b")
			assert.Equal(t, map[string]int{"a": 1, "b": 2}, src)
		})

		t.Run("non-string keys", func(t *testing.T) {
			src := map[int][]int{1: {1}}
			got := deepCopy(t, src, asValue)

			got[1][0] = 9
			assert.Equal(t, 1, src[1][0])
		})

		t.Run("struct keys", func(t *testing.T) {
			type key struct{ A, B int }

			src := map[key]string{{1, 2}: "x"}
			assert.Equal(t, src, deepCopy(t, src, asValue))
		})

		t.Run("slices", func(t *testing.T) {
			src := map[string][]int{"a": {1}, "nil": nil}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			assert.Contains(t, got, "nil")
			assert.Nil(t, got["nil"])
			got["a"][0] = 9
			assert.Equal(t, 1, src["a"][0])
		})

		t.Run("maps", func(t *testing.T) {
			src := map[string]map[string]int{"a": {"x": 1}, "nil": nil}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			got["a"]["x"] = 9
			assert.Equal(t, 1, src["a"]["x"])
		})

		t.Run("pointers", func(t *testing.T) {
			src := map[string]*copyLeaf{"a": {Name: "a"}, "nil": nil}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			assert.NotSame(t, src["a"], got["a"])
			assert.Contains(t, got, "nil")
			assert.Nil(t, got["nil"])
			got["a"].Name = "changed"
			assert.Equal(t, "a", src["a"].Name)
		})

		t.Run("structs", func(t *testing.T) {
			src := map[string]copyLeaf{"a": {Tags: []string{"x"}}}
			got := deepCopy(t, src, asValue)

			got["a"].Tags[0] = "changed"
			assert.Equal(t, "x", src["a"].Tags[0])
		})

		t.Run("arrays", func(t *testing.T) {
			src := map[string][1][]int{"a": {{1}}}
			got := deepCopy(t, src, asValue)

			got["a"][0][0] = 9
			assert.Equal(t, 1, src["a"][0][0])
		})

		t.Run("interfaces", func(t *testing.T) {
			src := map[string]any{
				"int":   1,
				"nil":   nil,
				"slice": []any{map[string]any{"deep": []int{1}}},
				"ptr":   &copyLeaf{Name: "p"},
			}
			got := deepCopy(t, src, asValue)

			assert.Equal(t, src, got)
			assert.Contains(t, got, "nil")
			assert.Nil(t, got["nil"])

			got["slice"].([]any)[0].(map[string]any)["deep"].([]int)[0] = 9
			got["ptr"].(*copyLeaf).Name = "changed"

			assert.Equal(t, 1, src["slice"].([]any)[0].(map[string]any)["deep"].([]int)[0])
			assert.Equal(t, "p", src["ptr"].(*copyLeaf).Name)
		})
	})
}

func TestDeepCopy_NestedPointerToStruct(t *testing.T) {
	inputs(t, func(t *testing.T, asValue bool) {
		src := newCopyNode()
		got := deepCopy(t, &src, asValue)

		assert.NotSame(t, &src, got)
		assert.Equal(t, &src, got)
		assertNodeIndependent(t, &src, got)
	})
}

func TestDeepCopy_ResultType(t *testing.T) {
	tests := []any{
		0, "", []int{}, map[string]int{}, [1]int{}, copyLeaf{}, &copyLeaf{}, []any{}, map[string]any{},
	}

	for _, val := range tests {
		t.Run(reflect.TypeOf(val).String(), func(t *testing.T) {
			assert.Equal(t, reflect.TypeOf(val), lookup.DeepCopy(val).Type())
			assert.Equal(t, reflect.TypeOf(val), lookup.DeepCopy(reflect.ValueOf(val)).Type())
		})
	}
}

// assertNodeIndependent changes every reference in got and checks src keeps its values.
func assertNodeIndependent(t *testing.T, src, got *copyNode) {
	t.Helper()

	got.Name = "changed"
	got.Leaf.Tags[0] = "changed"
	got.LeafPtr.Name = "changed"
	got.LeafPtr.Tags[0] = "changed"
	got.Leaves[0].Tags[0] = "changed"
	got.Ptrs[0].Name = "changed"
	got.Ptrs[0].Tags[0] = "changed"
	got.ByKey["k"].Tags[0] = "changed"
	got.ByKey["new"] = copyLeaf{}
	got.PtrByKey["k"].Tags[0] = "changed"
	got.Array[0].Tags[0] = "changed"
	got.Any.(map[string]any)["x"].([]any)[2].(map[string]any)["three"] = "changed"
	got.Next.Name = "changed"
	got.Next.Leaf.Tags[0] = "changed"

	want := newCopyNode()
	assert.Equal(t, want, *src)
	// unexported fields cannot be set without unsafe and stay shared
	assert.Same(t, &src.hidden[0], &got.hidden[0])
	assert.NotSame(t, src.LeafPtr, got.LeafPtr)
	assert.NotSame(t, src.Next, got.Next)
	assert.Nil(t, got.Ptrs[1])
	assert.Contains(t, got.PtrByKey, "nil")
	assert.Nil(t, got.PtrByKey["nil"])
}

type copyCycle struct {
	Name string
	Next *copyCycle
	Map  map[string]*copyCycle
	List []*copyCycle
}

func TestDeepCopy_SharedValues(t *testing.T) {
	type shared struct {
		A, B *copyLeaf
		M, N map[string]int
		S, T []int
		U    []int
	}

	leaf := &copyLeaf{Name: "leaf"}
	m := map[string]int{"a": 1}
	s := []int{1, 2, 3}

	inputs(t, func(t *testing.T, asValue bool) {
		src := shared{A: leaf, B: leaf, M: m, N: m, S: s, T: s, U: s[:2]}
		got := deepCopy(t, src, asValue)

		assert.Equal(t, src, got)

		// values shared in the source are shared in the copy, not with the source
		assert.Same(t, got.A, got.B)
		assert.NotSame(t, leaf, got.A)

		got.M["a"] = 9
		assert.Equal(t, 9, got.N["a"])
		assert.Equal(t, 1, m["a"])

		got.S[0] = 9
		assert.Equal(t, 9, got.T[0])
		assert.Equal(t, 1, s[0])

		// a slice of another length is a slice of its own
		assert.Equal(t, 1, got.U[0])
	})
}

func TestDeepCopy_Cycles(t *testing.T) {
	inputs(t, func(t *testing.T, asValue bool) {
		t.Run("pointer to itself", func(t *testing.T) {
			src := &copyCycle{Name: "self"}
			src.Next = src

			got := deepCopy(t, src, asValue)
			assert.NotSame(t, src, got)
			assert.Same(t, got, got.Next)
			assert.Equal(t, "self", got.Name)
		})

		t.Run("ring", func(t *testing.T) {
			a := &copyCycle{Name: "a"}
			b := &copyCycle{Name: "b", Next: a}
			a.Next = b

			got := deepCopy(t, a, asValue)
			assert.NotSame(t, a, got)
			assert.NotSame(t, b, got.Next)
			assert.Equal(t, "b", got.Next.Name)
			assert.Same(t, got, got.Next.Next)
		})

		t.Run("through a map and a slice", func(t *testing.T) {
			src := &copyCycle{Name: "root"}
			src.Map = map[string]*copyCycle{"root": src}
			src.List = []*copyCycle{src}

			got := deepCopy(t, src, asValue)
			assert.Same(t, got, got.Map["root"])
			assert.Same(t, got, got.List[0])
			assert.NotSame(t, src, got.Map["root"])
		})

		t.Run("map containing itself", func(t *testing.T) {
			src := map[string]any{"name": "m"}
			src["self"] = src

			got := deepCopy(t, src, asValue)
			self, ok := got["self"].(map[string]any)
			require.True(t, ok)

			self["name"] = "changed"
			assert.Equal(t, "changed", got["name"])
			assert.Equal(t, "m", src["name"])
		})

		t.Run("slice containing itself", func(t *testing.T) {
			src := []any{"s", nil}
			src[1] = src

			got := deepCopy(t, src, asValue)
			self, ok := got[1].([]any)
			require.True(t, ok)

			self[0] = "changed"
			assert.Equal(t, "changed", got[0])
			assert.Equal(t, "s", src[0])
		})
	})
}

func TestDeepCopy_SameAddressOtherType(t *testing.T) {
	type outer struct {
		Leaf copyLeaf
	}

	type pair struct {
		Outer *outer
		Leaf  *copyLeaf
	}

	o := &outer{Leaf: copyLeaf{Name: "leaf"}}
	src := pair{Outer: o, Leaf: &o.Leaf}

	// the struct and its first field share the address but are no shared value
	got := lookup.DeepCopy(src).Interface().(pair)
	assert.Equal(t, src, got)
	assert.NotSame(t, o, got.Outer)
	assert.NotSame(t, &o.Leaf, got.Leaf)
}
