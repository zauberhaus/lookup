// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.
// cspell:words Ptrs nolint unmarshals

package values_test

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/lookup"
	"github.com/zauberhaus/lookup/pkg/values"
)

type MarshalConfig struct {
	Server struct {
		Host  string
		Port  *int
		IPs   []net.IP
		Route map[string]int
		Items []struct {
			Name string
		}
	}
	Db *struct {
		User string
	}
	Timeout time.Duration
}

func TestMarshal(t *testing.T) {
	port := 8080

	var cfg MarshalConfig
	cfg.Server.Host = "localhost"
	cfg.Server.Port = &port
	cfg.Server.IPs = []net.IP{net.ParseIP("10.0.0.1")}
	cfg.Server.Route = map[string]int{"a": 1, "b": 2}
	cfg.Server.Items = []struct{ Name string }{{Name: "x"}, {Name: "y"}}
	cfg.Timeout = time.Second

	m, err := values.Marshal(&cfg)
	require.NoError(t, err)

	// leaves only: no parent structs, no [] templates, nil pointers left out
	assert.Equal(t, map[string]any{
		"server.host":          "localhost",
		"server.port":          8080,
		"server.ips[0]":        net.ParseIP("10.0.0.1"),
		"server.route[a]":      1,
		"server.route[b]":      2,
		"server.items[0].name": "x",
		"server.items[1].name": "y",
		"timeout":              time.Second,
	}, m)
}

func TestMarshal_Empty(t *testing.T) {
	var cfg MarshalConfig
	cfg.Server.IPs = []net.IP{}
	cfg.Server.Route = map[string]int{}

	m, err := values.Marshal(&cfg)
	require.NoError(t, err)

	assert.Equal(t, map[string]any{
		"server.host":  "",
		"server.ips":   []net.IP{},
		"server.route": map[string]int{},
		"timeout":      time.Duration(0),
	}, m)
}

func TestMarshal_Skip(t *testing.T) {
	type config struct {
		A     string
		Inner struct {
			B string
		} `env:"-"`
		Gone struct {
			C string
		} `env:"--"`
		hidden string //nolint:unused
	}

	m, err := values.Marshal(&config{})
	require.NoError(t, err)

	assert.Equal(t, map[string]any{"a": "", "inner.b": ""}, m)
}

func TestMarshal_Error(t *testing.T) {
	type config struct {
		Inner struct {
			Host string
			HOST string
		}
	}

	m, err := values.Marshal(&config{})
	assert.EqualError(t, err, `path "inner.host" is used by more than one field`)
	assert.Nil(t, m)
}

func TestMarshal_NilPointer(t *testing.T) {
	m, err := values.Marshal[*MarshalConfig](nil)
	require.NoError(t, err)

	assert.NotNil(t, m)
	assert.Empty(t, m)
}

func TestUnmarshal(t *testing.T) {
	var cfg MarshalConfig

	err := values.Unmarshal(map[string]any{
		"server.host":          "localhost",
		"server.port":          "8080",
		"server.ips[0]":        "10.0.0.1",
		"server.route[b]":      "7",
		"server.items[0].name": "item",
		"db.user":              "user",
		"timeout":              "5s",
	}, &cfg)
	require.NoError(t, err)

	assert.Equal(t, "localhost", cfg.Server.Host)
	require.NotNil(t, cfg.Server.Port)
	assert.Equal(t, 8080, *cfg.Server.Port)
	assert.Equal(t, []net.IP{net.ParseIP("10.0.0.1")}, cfg.Server.IPs)
	assert.Equal(t, map[string]int{"b": 7}, cfg.Server.Route)
	assert.Equal(t, []struct{ Name string }{{Name: "item"}}, cfg.Server.Items)
	require.NotNil(t, cfg.Db)
	assert.Equal(t, "user", cfg.Db.User)
	assert.Equal(t, 5*time.Second, cfg.Timeout)
}

func TestUnmarshal_Typed(t *testing.T) {
	var cfg MarshalConfig
	port := 9090

	err := values.Unmarshal(map[string]any{
		"server.host": "localhost",
		"server.port": &port,
		"timeout":     time.Minute,
	}, &cfg)
	require.NoError(t, err)

	assert.Equal(t, "localhost", cfg.Server.Host)
	require.NotNil(t, cfg.Server.Port)
	assert.Equal(t, 9090, *cfg.Server.Port)
	assert.Equal(t, time.Minute, cfg.Timeout)
}

func TestUnmarshal_Empty(t *testing.T) {
	var cfg MarshalConfig

	require.NoError(t, values.Unmarshal(nil, &cfg))
	require.NoError(t, values.Unmarshal(map[string]any{}, &cfg))
	assert.Equal(t, MarshalConfig{}, cfg)
}

func TestUnmarshal_Errors(t *testing.T) {
	tests := map[string]struct {
		values   map[string]any
		expected string
	}{
		"unknown field": {
			values:   map[string]any{"server.unknown": "x"},
			expected: "field not found: unknown",
		},
		"invalid value": {
			values:   map[string]any{"server.port": "abc"},
			expected: `strconv.ParseInt: parsing "abc": invalid syntax`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var cfg MarshalConfig

			err := values.Unmarshal(tt.values, &cfg)
			assert.EqualError(t, err, tt.expected)
		})
	}
}

func TestUnmarshal_Hooks(t *testing.T) {
	upper := lookup.NewParserHookFor[string](func(txt string) (any, error) {
		return strings.ToUpper(txt), nil
	})

	var cfg MarshalConfig

	err := values.Unmarshal(map[string]any{"server.host": "localhost"}, &cfg, upper)
	require.NoError(t, err)
	assert.Equal(t, "LOCALHOST", cfg.Server.Host)
}

type RoundTripItem struct {
	Name string
	Tags []string
	Ptr  *int
}

type RoundTripConfig struct {
	Name     string
	Port     int
	Enabled  bool
	Timeout  time.Duration
	Started  time.Time
	Optional *string
	Missing  *string

	Server struct {
		Host string
		IPs  []net.IP
	}
	Db *struct {
		User string
	}
	NilDb *struct {
		User string
	}

	Items     []RoundTripItem
	ItemPtrs  []*RoundTripItem
	Flags     [3]bool
	Labels    map[string]string
	Codes     map[int]string
	Structs   map[string]RoundTripItem
	StructPtr map[string]*RoundTripItem
	Nested    map[string]map[string]int
	Lists     map[string][]string
	Matrix    [][]int
	EmptyList []string
	EmptyMap  map[string]int
	NilList   []string
	NilMap    map[string]int
	Any       any
}

func roundTripConfig() RoundTripConfig {
	port := 1
	optional := "optional"

	var cfg RoundTripConfig
	cfg.Name = "test"
	cfg.Port = 8080
	cfg.Enabled = true
	cfg.Timeout = time.Second
	cfg.Started = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cfg.Optional = &optional
	cfg.Server.Host = "localhost"
	cfg.Server.IPs = []net.IP{net.ParseIP("10.0.0.1"), net.ParseIP("::1")}
	cfg.Db = &struct{ User string }{User: "user"}
	cfg.Items = []RoundTripItem{
		{Name: "a", Tags: []string{"x", "y"}, Ptr: &port},
		{Name: "b"},
	}
	cfg.ItemPtrs = []*RoundTripItem{{Name: "c", Tags: []string{"z"}}}
	cfg.Flags = [3]bool{true, false, true}
	cfg.Labels = map[string]string{"env": "dev", "a.b": "dot"}
	cfg.Codes = map[int]string{1: "one", 20: "twenty"}
	cfg.Structs = map[string]RoundTripItem{"s": {Name: "s", Tags: []string{"t"}}}
	cfg.StructPtr = map[string]*RoundTripItem{"p": {Name: "p"}}
	cfg.Nested = map[string]map[string]int{"a": {"b": 1}}
	cfg.Lists = map[string][]string{"l": {"1", "2"}}
	cfg.Matrix = [][]int{{1, 2}, {3}}
	cfg.EmptyList = []string{}
	cfg.EmptyMap = map[string]int{}
	cfg.Any = "any"

	// more than 10 elements: the keys of the map aren't set in order
	for i := range 12 {
		cfg.Matrix = append(cfg.Matrix, []int{i})
	}

	return cfg
}

func TestMarshal_RoundTrip(t *testing.T) {
	cfg := roundTripConfig()

	m, err := values.Marshal(&cfg)
	require.NoError(t, err)

	// Unmarshal ranges over the map in random order
	for range 20 {
		var result RoundTripConfig
		require.NoError(t, values.Unmarshal(m, &result))
		assert.Equal(t, cfg, result)
	}
}

func TestMarshal_RoundTripZero(t *testing.T) {
	var cfg RoundTripConfig

	m, err := values.Marshal(&cfg)
	require.NoError(t, err)

	var result RoundTripConfig
	require.NoError(t, values.Unmarshal(m, &result))
	assert.Equal(t, cfg, result)
}

type Leaf struct {
	Name string
	N    int
}

type Branch struct {
	Name   string
	Leaves []Leaf
	ByKey  map[string]Leaf
	Ptr    *Leaf
	Labels map[string]string
	Tags   []string
}

type Tree struct {
	Branches []Branch
	ByKey    map[string]Branch
	Ptrs     []*Branch
	Root     Branch
}

// roundTrip marshals cfg, unmarshals it into a new value and compares both.
// Unmarshal ranges over the map in random order, so it's done more than once.
func roundTrip[T any](t *testing.T, cfg T) {
	t.Helper()

	m, err := values.Marshal(&cfg)
	require.NoError(t, err)

	for range 20 {
		var result T
		require.NoError(t, values.Unmarshal(m, &result), "values: %v", m)
		require.Equal(t, cfg, result, "values: %v", m)
	}
}

func TestMarshal_RoundTripNested(t *testing.T) {
	one, two := 1, 2

	tests := map[string]func(t *testing.T){
		// struct in ...
		"struct in struct": func(t *testing.T) {
			type C struct {
				A struct{ B struct{ C string } }
			}
			var c C
			c.A.B.C = "c"
			roundTrip(t, c)
		},
		"struct in slice": func(t *testing.T) {
			roundTrip(t, struct{ S []Leaf }{S: []Leaf{{Name: "a", N: 1}, {Name: "b"}}})
		},
		"struct in array": func(t *testing.T) {
			roundTrip(t, struct{ A [2]Leaf }{A: [2]Leaf{{Name: "a"}, {N: 2}}})
		},
		"struct in map": func(t *testing.T) {
			roundTrip(t, struct{ M map[string]Leaf }{M: map[string]Leaf{"a": {Name: "a", N: 1}}})
		},
		"struct pointer in slice": func(t *testing.T) {
			roundTrip(t, struct{ S []*Leaf }{S: []*Leaf{{Name: "a"}, {N: 2}}})
		},
		"struct pointer in map": func(t *testing.T) {
			roundTrip(t, struct{ M map[string]*Leaf }{M: map[string]*Leaf{"a": {Name: "a"}}})
		},

		// slice in ...
		"slice in struct": func(t *testing.T) {
			roundTrip(t, struct{ A struct{ S []string } }{A: struct{ S []string }{S: []string{"a", "b"}}})
		},
		"slice in slice": func(t *testing.T) {
			roundTrip(t, struct{ S [][]string }{S: [][]string{{"a", "b"}, {}, nil, {"c"}}})
		},
		"slice in array": func(t *testing.T) {
			roundTrip(t, struct{ A [2][]int }{A: [2][]int{{1, 2}, {3}}})
		},
		"slice in map": func(t *testing.T) {
			roundTrip(t, struct{ M map[string][]int }{M: map[string][]int{"a": {1, 2}, "b": {}}})
		},
		"array in slice": func(t *testing.T) {
			roundTrip(t, struct{ S [][2]int }{S: [][2]int{{1, 2}, {3, 4}}})
		},
		"slice pointer": func(t *testing.T) {
			s := []string{"a", "b"}
			roundTrip(t, struct{ S *[]string }{S: &s})
		},

		// map in ...
		"map in struct": func(t *testing.T) {
			roundTrip(t, struct{ A struct{ M map[string]int } }{A: struct{ M map[string]int }{M: map[string]int{"a": 1}}})
		},
		"map in slice": func(t *testing.T) {
			roundTrip(t, struct{ S []map[string]int }{S: []map[string]int{{"a": 1}, {}, {"b": 2}}})
		},
		"map in array": func(t *testing.T) {
			roundTrip(t, struct{ A [2]map[string]int }{A: [2]map[string]int{{"a": 1}, {"b": 2}}})
		},
		"map in map": func(t *testing.T) {
			roundTrip(t, struct{ M map[string]map[int]string }{M: map[string]map[int]string{"a": {1: "x"}, "b": {}}})
		},
		"map pointer": func(t *testing.T) {
			m := map[string]int{"a": 1}
			roundTrip(t, struct{ M *map[string]int }{M: &m})
		},

		// elements with empty, nil and zero values
		"zero struct in slice": func(t *testing.T) {
			roundTrip(t, struct{ S []Leaf }{S: []Leaf{{}, {Name: "b"}, {}}})
		},
		"nil pointer in slice": func(t *testing.T) {
			roundTrip(t, struct{ S []*Leaf }{S: []*Leaf{nil, {Name: "b"}, nil}})
		},
		"nil scalar pointer in slice": func(t *testing.T) {
			roundTrip(t, struct{ S []*int }{S: []*int{&one, nil, &two}})
		},
		"empty and nil in struct in slice": func(t *testing.T) {
			roundTrip(t, struct{ S []Branch }{S: []Branch{
				{Name: "a", Tags: []string{}, Labels: map[string]string{}},
				{Name: "b"},
			}})
		},

		"nil values in map": func(t *testing.T) {
			roundTrip(t, struct {
				P map[string]*Leaf
				S map[string][]int
			}{
				P: map[string]*Leaf{"a": nil, "b": {Name: "b"}},
				S: map[string][]int{"a": nil},
			})
		},
		"map keys with brackets and dots": func(t *testing.T) {
			roundTrip(t, struct{ M map[string]Leaf }{M: map[string]Leaf{
				"a[0]": {Name: "a"},
				"b.c":  {Name: "b"},
			}})
		},

		// interfaces and text unmarshalers
		"slice in interface": func(t *testing.T) {
			roundTrip(t, struct{ A any }{A: []string{"a", "b"}})
		},
		"struct in interface": func(t *testing.T) {
			roundTrip(t, struct{ A any }{A: Leaf{Name: "a"}})
		},
		"text unmarshaler in slice, map and array": func(t *testing.T) {
			ip := net.ParseIP("10.0.0.1")
			roundTrip(t, struct {
				S []net.IP
				M map[string]net.IP
				A [1]net.IP
				P []*net.IP
			}{
				S: []net.IP{ip},
				M: map[string]net.IP{"a": ip},
				A: [1]net.IP{ip},
				P: []*net.IP{&ip, nil},
			})
		},

		// deeper
		"three levels": func(t *testing.T) {
			roundTrip(t, struct{ S [][][]int }{S: [][][]int{{{1}, {2, 3}}, {{4}}}})
		},
		"tree": func(t *testing.T) {
			branch := func(name string) Branch {
				return Branch{
					Name:   name,
					Leaves: []Leaf{{Name: name + "1", N: 1}, {Name: name + "2", N: 2}},
					ByKey:  map[string]Leaf{"k": {Name: name + "k"}},
					Ptr:    &Leaf{Name: name + "p"},
					Labels: map[string]string{"l": name},
					Tags:   []string{name, name},
				}
			}

			roundTrip(t, Tree{
				Branches: []Branch{branch("a"), branch("b")},
				ByKey:    map[string]Branch{"c": branch("c")},
				Ptrs:     []*Branch{{Name: "d", Leaves: []Leaf{{Name: "d1"}}}},
				Root:     branch("r"),
			})
		},
	}

	for name, test := range tests {
		t.Run(name, test)
	}
}
