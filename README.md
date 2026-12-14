# Lookup

`lookup` is a Go library that provides reflection-based access to nested fields within structs, maps, slices, and arrays using string paths. It allows for dynamic retrieval, modification, and creation of data structures.

## Features

*   **Get**: Retrieve values from deeply nested structures.
*   **Set**: Update values in nested structures using a path string.
*   **Exists**: Check if a specific path is populated (not nil).
*   **Create**: Traverse a path, initializing nil maps, slices, or pointers along the way.
*   **Flexible Syntax**: Supports dot notation for fields and bracket notation for indexes/keys.
*   **Nested Containers**: Chains indexes and keys through slices, arrays and maps of any depth, such as `Groups["admins"][0]` or `Matrix[1][2]`.
*   **Flatten**: Get all values of a struct by path, so that `Set` can restore them.
*   **Marshal/Unmarshal**: Convert a struct to a map of paths and values and back, with the `values` package.
*   **Type Conversion**: Convert strings to Go types including complex structures.

## Installation

```bash
go get github.com/zauberhaus/lookup
```

> **Note**: This package depends on `github.com/zauberhaus/reflect_utils`.

## Usage

### Data Structure Example

```go
type Address struct {
	City string
	Zip  int
}

type User struct {
	Name    string
	Address *Address
	Tags    []string
	Meta    map[string]interface{}
}
```

### Get

Retrieve a value from a struct.

```go
user := User{
	Name: "Alice",
	Tags: []string{"admin", "active"},
}

name, err := lookup.Get(user, "Name")
// name: "Alice"

tag, err := lookup.Get(user, "Tags[0]")
// tag: "admin"
```

### Set

Set a value at a specific path. Note that `Set` requires a pointer to the struct to modify it.

```go
user := &User{}

// Sets the Name field
_, err := lookup.Set(user, "Name", "Bob")

// Expands the slice up to the index
_, err = lookup.Set(user, "Tags[0]", "guest")

// An empty index appends to the slice
_, err = lookup.Set(user, "Tags[]", "admin")

// Setting a map key to nil removes it
_, err = lookup.Set(user, `Meta["login_count"]`, nil)
```

When a slice grows to reach an index, the new elements before it get their
default values, except pointers, slices, maps and interfaces, which stay `nil`
until a path goes through them.

### Nested Containers

Indexes and keys can be chained, and a path can continue into the fields of
a struct stored in a slice, array or map.

```go
type Contact struct {
	City string
}

type Team struct {
	Groups   map[string][]string
	Contacts map[string]Contact
	Matrix   [][]int
}

team := &Team{}

// Creates the map and the slice
_, err := lookup.Set(team, `Groups["admins"][0]`, "alice")

// A struct value in a map is copied, changed and stored back
_, err = lookup.Set(team, `Contacts["work"].City`, "Berlin")

// Grows both slices: Matrix is [[] [0 0 5]]
_, err = lookup.Set(team, "Matrix[1][2]", 5)

city, err := lookup.Get(team, `Contacts["work"].City`)
// city: "Berlin"
```

`Get` and `Exists` never change the object: a missing map key or a nil
pointer on the path isn't added. `Get` returns the default value for a
missing value; `Exists` returns `false`.

### Create

`Create` ensures that the path exists, initializing nil pointers, maps, or slices with default values if necessary.

```go
user := &User{}

// Initializes the Address pointer if it is nil
_, err := lookup.Create(user, "Address")

// Initializes the Meta map if nil and sets the key
_, err = lookup.Set(user, "Meta[\"login_count\"]", 1)
```

### Flatten

`Flatten` is the inverse of `Set`: it returns every value of a struct by
path, and setting them on a new value in any order restores the struct.

```go
values, err := lookup.Flatten(team)
// map[contacts[work].city:Berlin groups[admins][0]:alice matrix[0]:[] matrix[1][0]:0 ...]

restored := &Team{}
for path, value := range values {
	_, err = lookup.Set(restored, path, value)
}
```

*   Field names are lower case. `SkipField` leaves out fields, such as
    fields with a certain tag.
*   Text unmarshalers, like `time.Time` or `net.IP`, and the values of
    interfaces are set as a whole.
*   Nil pointers, slices, maps and interfaces in a struct are left out; empty
    slices and maps are kept as one entry.
*   Nil elements of a slice, array or map are kept, so that a slice keeps its
    length and a map its keys. A nil interface in a map is the one value that
    doesn't round-trip: it is returned as an untyped `nil`, and `Set` removes
    a map key set to `nil` instead of storing it. See
    [Marshal and Unmarshal](#marshal-and-unmarshal).
*   Map keys are quoted if they contain brackets or start with a quote.
*   Fields whose names differ only in case are an error, as `Set` can't tell
    them apart.

### Marshal and Unmarshal

The `values` package wraps `Flatten` and `Set` to convert a struct to a map
of paths and values and back.

```go
import "github.com/zauberhaus/lookup/pkg/values"

type Config struct {
	Server struct {
		Host  string
		Port  *int
		Hosts []string
	}
	Timeout time.Duration
	Secret  string `env:"--"`
}

m, err := values.Marshal(&cfg)
// map[server.host:localhost server.hosts[0]:a server.hosts[1]:b server.port:8080 timeout:1s]

var restored Config
err = values.Unmarshal(m, &restored)
```

*   `Marshal` returns the same paths and values as `Flatten`, without the
    fields tagged `env:"--"` and the values below them. A nil pointer gives
    an empty map.
*   `Unmarshal` calls `Set` for each entry, so strings are parsed into the
    type of the field and hooks parse them into types `Parse` doesn't know:

    ```go
    err = values.Unmarshal(map[string]any{
    	"server.port": "9090",
    	"timeout":     "5s",
    }, &cfg, hooks...)
    ```

*   `Unmarshal` fills in the struct it is given: fields not in the map keep
    their values. It stops at the first error, and the entries set before it
    stay set. Map order is random, so which ones those are can change from
    run to run.

> **Limitation**: a nil interface stored in a map doesn't round-trip.
> `Marshal` returns it as an untyped `nil`, and `Set` treats `nil` as
> "remove this key", so `Unmarshal` drops the key. Typed nils, like a nil
> `*int` in a `map[string]*int`, are kept.
>
> ```go
> cfg := Config{Meta: map[string]any{"a": 1, "b": nil}}
>
> m, _ := values.Marshal(&cfg)
> // map[meta[a]:1 meta[b]:<nil>]
>
> var restored Config
> _ = values.Unmarshal(m, &restored)
> // restored.Meta: map[a:1], the key "b" is gone
> ```
>
> If every entry of such a map is a nil interface, `Unmarshal` returns an
> empty map instead of the original one with its keys.

### Path Syntax

*   **Struct Fields**: `Field.SubField` (e.g., `User.Address.City`). Field names are case insensitive.
*   **Arrays/Slices**: `List[index]` (e.g., `Tags[0]`). An empty index, `Tags[]`, is the position after the last element. Arrays can't grow, so setting an index past their end is an error.
*   **Maps**: `Map["key"]` (e.g., `Meta["version"]`). Keys are case sensitive. Quotes are optional; double quotes, single quotes or backticks let a key contain brackets (e.g., `Meta['x]y']`). A quote only starts at the beginning of a key and ends with the same character, so keys can contain other quotes (e.g., `Meta[it's]`, `Meta['say "hi"']`). Dots in keys need no quotes (e.g., `Meta[a.b]`). Keys of other types are parsed into the map's key type (e.g., `Counts[7]` for a `map[int]string`).
*   **Chains**: indexes and keys can follow each other (e.g., `Deep["a"][1]["b"].Name`).

### Type Conversion

Convert a string to a specific Go type. This supports basic types, pointers, slices, maps, and structs (via JSON).

```go
// Parse an integer
val, err := lookup.Parse("123", reflect.TypeOf(0))
// val: 123

// Parse a slice
val, err = lookup.Parse("1,2,3", reflect.TypeOf([]int{}))
// val: []int{1, 2, 3}

// Parse a map
val, err = lookup.Parse("a=1,b=2", reflect.TypeOf(map[string]int{}))
// val: map[string]int{"a": 1, "b": 2}
```

### Custom Parsing

Register custom parsers for specific types.

```go
type MyType struct {
	Data string
}

hook := lookup.NewParserHook(reflect.TypeOf(MyType{}), func(input string) (any, error) {
	return MyType{Data: input}, nil
})

val, err := lookup.Parse("some data", reflect.TypeOf(MyType{}), hook)
```