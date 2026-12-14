// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

// cspell:ignore Ptrs nolint

package lookup_test

import (
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/lookup"
)

type flatLeaf struct {
	Name string
	N    int
}

type flatBranch struct {
	Name   string
	Leaves []flatLeaf
	ByKey  map[string]flatLeaf
	Ptr    *flatLeaf
	Labels map[string]string
	Tags   []string
}

type flatTree struct {
	Branches []flatBranch
	ByKey    map[string]flatBranch
	Ptrs     []*flatBranch
	Root     flatBranch
}

// roundTrip flattens obj, sets the values on a new value and compares both.
// Map iteration is random, so the values are set in a different order each
// time.
func roundTrip[T any](t *testing.T, obj T) {
	t.Helper()

	values, err := lookup.Flatten(&obj)
	require.NoError(t, err)

	for range 20 {
		var result T

		for path, value := range values {
			_, err := lookup.Set(&result, path, value)
			require.NoError(t, err, "path %s, values: %v", path, values)
		}

		require.Equal(t, obj, result, "values: %v", values)
	}
}

func TestFlatten(t *testing.T) {
	type config struct {
		Host    string
		Port    *int
		Missing *int
		IPs     []net.IP
		Route   map[string]int
		Items   []flatLeaf
		Flags   [2]bool
		Started time.Time
		Any     any
		Empty   []string
		Nil     []string
		hidden  string //nolint:unused
	}

	port := 8080
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	values, err := lookup.Flatten(config{
		Host:    "localhost",
		Port:    &port,
		IPs:     []net.IP{net.ParseIP("10.0.0.1")},
		Route:   map[string]int{"a": 1, "b[0]": 2},
		Items:   []flatLeaf{{Name: "x"}},
		Flags:   [2]bool{true, false},
		Started: started,
		Any:     []int{1},
		Empty:   []string{},
	})
	require.NoError(t, err)

	assert.Equal(t, map[string]any{
		"host":          "localhost",
		"port":          8080,
		"ips[0]":        net.ParseIP("10.0.0.1"),
		"route[a]":      1,
		`route["b[0]"]`: 2,
		"items[0].name": "x",
		"items[0].n":    0,
		"flags[0]":      true,
		"flags[1]":      false,
		"started":       started,
		"any":           []int{1},
		"empty":         []string{},
	}, values)
}

func TestFlatten_SkipField(t *testing.T) {
	type config struct {
		A    string
		Gone struct {
			B string
		} `skip:"true"`
	}

	values, err := lookup.Flatten(&config{}, lookup.SkipField(func(field reflect.StructField) bool {
		return field.Tag.Get("skip") == "true"
	}))
	require.NoError(t, err)

	assert.Equal(t, map[string]any{"a": ""}, values)
}

func TestFlatten_NilPointer(t *testing.T) {
	type config struct {
		A string
	}

	values, err := lookup.Flatten((*config)(nil))
	require.NoError(t, err)
	assert.Empty(t, values)
}

func TestFlatten_Errors(t *testing.T) {
	type duplicate struct {
		Inner struct {
			Host string
			HOST string
		}
	}

	_, err := lookup.Flatten(duplicate{})
	assert.EqualError(t, err, `path "inner.host" is used by more than one field`)

	_, err = lookup.Flatten(struct{ M map[string]int }{M: map[string]int{"[\"'`": 1}})
	assert.EqualError(t, err, "m: can't quote map key \"[\\\"'`\"")

	_, err = lookup.Flatten(struct{ S []map[string]int }{S: []map[string]int{{"[\"'`": 1}}})
	assert.EqualError(t, err, "s[0]: can't quote map key \"[\\\"'`\"")

	_, err = lookup.Flatten(struct{ M map[string]map[string]int }{M: map[string]map[string]int{"a": {"[\"'`": 1}}})
	assert.EqualError(t, err, "m[a]: can't quote map key \"[\\\"'`\"")

	for _, obj := range []any{42, nil, []string{}} {
		_, err = lookup.Flatten(obj)
		assert.EqualError(t, err, "flatten supports only structs")
	}
}

func TestFlatten_RoundTrip(t *testing.T) {
	one, two := 1, 2
	ip := net.ParseIP("10.0.0.1")

	tests := map[string]any{
		"scalars": struct {
			S string
			I int
			B bool
			D time.Duration
			T time.Time
		}{S: "s", I: 1, B: true, D: time.Second, T: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		"pointers": struct {
			P   *int
			Nil *int
			S   *flatLeaf
		}{P: &one, S: &flatLeaf{Name: "s"}},

		"struct in struct": struct {
			A struct{ B struct{ C string } }
		}{A: struct{ B struct{ C string } }{B: struct{ C string }{C: "c"}}},
		"struct in slice":         struct{ S []flatLeaf }{S: []flatLeaf{{Name: "a", N: 1}, {Name: "b"}}},
		"struct in array":         struct{ A [2]flatLeaf }{A: [2]flatLeaf{{Name: "a"}, {N: 2}}},
		"struct in map":           struct{ M map[string]flatLeaf }{M: map[string]flatLeaf{"a": {Name: "a", N: 1}}},
		"struct pointer in slice": struct{ S []*flatLeaf }{S: []*flatLeaf{{Name: "a"}, {N: 2}}},
		"struct pointer in map":   struct{ M map[string]*flatLeaf }{M: map[string]*flatLeaf{"a": {Name: "a"}}},

		"slice in slice": struct{ S [][]string }{S: [][]string{{"a", "b"}, {}, nil, {"c"}}},
		"slice in array": struct{ A [2][]int }{A: [2][]int{{1, 2}, {3}}},
		"slice in map":   struct{ M map[string][]int }{M: map[string][]int{"a": {1, 2}, "b": {}}},
		"array in slice": struct{ S [][2]int }{S: [][2]int{{1, 2}, {3, 4}}},
		"slice pointer":  struct{ S *[]string }{S: &[]string{"a", "b"}},
		"three levels":   struct{ S [][][]int }{S: [][][]int{{{1}, {2, 3}}, {{4}}}},
		"long slice":     struct{ S []int }{S: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}},

		"map in slice": struct{ S []map[string]int }{S: []map[string]int{{"a": 1}, {}, {"b": 2}}},
		"map in array": struct{ A [2]map[string]int }{A: [2]map[string]int{{"a": 1}, {"b": 2}}},
		"map in map":   struct{ M map[string]map[int]string }{M: map[string]map[int]string{"a": {1: "x"}, "b": {}}},
		"map pointer":  struct{ M *map[string]int }{M: &map[string]int{"a": 1}},
		"int keys":     struct{ M map[int]string }{M: map[int]string{1: "one", 20: "twenty"}},

		"empty collections": struct {
			S []string
			M map[string]int
		}{S: []string{}, M: map[string]int{}},
		"nil collections": struct {
			S []string
			M map[string]int
		}{},
		"zero struct in slice":        struct{ S []flatLeaf }{S: []flatLeaf{{}, {Name: "b"}, {}}},
		"nil pointer in slice":        struct{ S []*flatLeaf }{S: []*flatLeaf{nil, {Name: "b"}, nil}},
		"nil scalar pointer in slice": struct{ S []*int }{S: []*int{&one, nil, &two}},
		"nil values in map": struct {
			P map[string]*flatLeaf
			S map[string][]int
		}{P: map[string]*flatLeaf{"a": nil, "b": {Name: "b"}}, S: map[string][]int{"a": nil}},

		"map keys": struct{ M map[string]flatLeaf }{M: map[string]flatLeaf{
			"a[0]":    {Name: "brackets"},
			"b.c":     {Name: "dot"},
			"it's":    {Name: "quote"},
			`"q"`:     {Name: "quoted"},
			`d["x"]`:  {Name: "brackets and quotes"},
			`e['x']"`: {Name: "brackets and two quotes"},
		}},

		"interfaces": struct {
			S   any
			L   any
			Nil any
		}{S: flatLeaf{Name: "a"}, L: []string{"a"}},
		"text unmarshalers": struct {
			S []net.IP
			M map[string]net.IP
			A [1]net.IP
			P []*net.IP
		}{S: []net.IP{ip}, M: map[string]net.IP{"a": ip}, A: [1]net.IP{ip}, P: []*net.IP{&ip, nil}},

		"tree": func() flatTree {
			branch := func(name string) flatBranch {
				return flatBranch{
					Name:   name,
					Leaves: []flatLeaf{{Name: name + "1", N: 1}, {Name: name + "2", N: 2}},
					ByKey:  map[string]flatLeaf{"k": {Name: name + "k"}},
					Ptr:    &flatLeaf{Name: name + "p"},
					Labels: map[string]string{"l": name},
					Tags:   []string{name, name},
				}
			}

			return flatTree{
				Branches: []flatBranch{branch("a"), branch("b")},
				ByKey:    map[string]flatBranch{"c": branch("c")},
				Ptrs:     []*flatBranch{{Name: "d", Leaves: []flatLeaf{{Name: "d1"}}}},
				Root:     branch("r"),
			}
		}(),
	}

	for name, obj := range tests {
		t.Run(name, func(t *testing.T) {
			roundTripAny(t, obj)
		})
	}
}

// roundTripAny calls roundTrip with the dynamic type of obj.
func roundTripAny(t *testing.T, obj any) {
	t.Helper()

	v := reflect.ValueOf(obj)

	values, err := lookup.Flatten(obj)
	require.NoError(t, err)

	for range 20 {
		result := reflect.New(v.Type())

		for path, value := range values {
			_, err := lookup.Set(result.Interface(), path, value)
			require.NoError(t, err, "path %s, values: %v", path, values)
		}

		require.Equal(t, obj, result.Elem().Interface(), "values: %v", values)
	}
}

func TestFlatten_RoundTripGeneric(t *testing.T) {
	roundTrip(t, flatTree{Root: flatBranch{Name: "r", Tags: []string{}}})
}

func TestQuotedKeys(t *testing.T) {
	type config struct {
		M map[string]flatLeaf
	}

	tests := map[string]string{
		`m[it's].name`:         "it's",
		`m["it's"].name`:       "it's",
		"m[`it's`].name":       "it's",
		`m['say "hi"'].name`:   `say "hi"`,
		`m["a.b"].name`:        "a.b",
		`m[a.b].name`:          "a.b",
		`m["x]y"].name`:        "x]y",
		`m['"q"'].name`:        `"q"`,
		`m[x"].name`:           `x"`,
		`m["[\"'"].name`:       `[\"'`,
		`m[o'clock].n`:         "o'clock",
		` m[ "spaced" ] .name`: ` "spaced" `,
	}

	for path, key := range tests {
		t.Run(path, func(t *testing.T) {
			var c config

			_, err := lookup.Set(&c, path, "1")
			require.NoError(t, err)
			require.Contains(t, c.M, key)

			ok, err := lookup.Exists(&c, path)
			require.NoError(t, err)
			assert.True(t, ok)
		})
	}
}
