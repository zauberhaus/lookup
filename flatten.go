// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package lookup

import (
	"encoding"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

var textUnmarshaler = reflect.TypeFor[encoding.TextUnmarshaler]()

// FlattenOption configures Flatten.
type FlattenOption func(*flattener)

// SkipField leaves out the struct fields for which skip is true, with all
// values below them.
func SkipField(skip func(field reflect.StructField) bool) FlattenOption {
	return func(f *flattener) {
		f.skip = skip
	}
}

// Flatten returns the values of obj, a struct or a pointer to one, by path,
// so that Set restores them in any order: one entry for each field with a
// value, each element of a slice or array and each entry of a map. Field
// names are lower case, as Set matches them.
//
//   - Text unmarshalers, like time.Time or net.IP, and the values of
//     interfaces are set as a whole.
//   - Nil pointers, slices, maps and interfaces in a struct are left out.
//   - Empty slices and maps are kept as one entry.
//   - Nil elements of a slice, array or map are kept, so that a slice keeps
//     its length and a map its keys, except a nil interface in a map: Set
//     removes a key set to nil.
//   - Map keys are quoted if they contain brackets or start with a quote.
//
// It returns an error for fields whose names differ only in case, as Set
// can't tell them apart, and for map keys it can't quote.
func Flatten(obj any, opts ...FlattenOption) (map[string]any, error) {
	v := reflect.ValueOf(obj)

	t := reflect.TypeOf(obj)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t == nil || t.Kind() != reflect.Struct {
		return nil, errors.New("flatten supports only structs")
	}

	f := flattener{values: map[string]any{}}
	for _, opt := range opts {
		opt(&f)
	}

	if err := f.add(v, ""); err != nil {
		return nil, err
	}

	return f.values, nil
}

type flattener struct {
	values map[string]any
	skip   func(field reflect.StructField) bool
}

// add adds the values below v.
func (f *flattener) add(v reflect.Value, path string) error {
	if v.Kind() == reflect.Interface {
		if !v.IsNil() {
			f.values[path] = v.Interface()
		}

		return nil
	}

	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}

		v = v.Elem()
	}

	if reflect.PointerTo(v.Type()).Implements(textUnmarshaler) {
		f.values[path] = v.Interface()
		return nil
	}

	switch v.Kind() {
	case reflect.Struct:
		return f.fields(v, path)

	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			return nil
		}

		if v.Len() == 0 {
			f.values[path] = v.Interface()
			return nil
		}

		for i := 0; i < v.Len(); i++ {
			if err := f.elem(v.Index(i), fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}

	case reflect.Map:
		if v.IsNil() {
			return nil
		}

		if v.Len() == 0 {
			f.values[path] = v.Interface()
			return nil
		}

		iter := v.MapRange()
		for iter.Next() {
			k, err := quoteKey(fmt.Sprint(iter.Key().Interface()))
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}

			if err := f.elem(iter.Value(), path+"["+k+"]"); err != nil {
				return err
			}
		}

	default:
		f.values[path] = v.Interface()
	}

	return nil
}

func (f *flattener) fields(v reflect.Value, path string) error {
	t := v.Type()
	names := map[string]bool{}

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)

		if !field.IsExported() || (f.skip != nil && f.skip(field)) {
			continue
		}

		name := strings.ToLower(field.Name)
		if names[name] {
			return fmt.Errorf("path %q is used by more than one field", join(path, name))
		}

		names[name] = true

		if err := f.add(v.Field(i), join(path, name)); err != nil {
			return err
		}
	}

	return nil
}

// elem adds v, an element of a slice, array or map. A nil element is kept as
// it is.
func (f *flattener) elem(v reflect.Value, path string) error {
	switch v.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface:
		if v.IsNil() {
			f.values[path] = v.Interface()
			return nil
		}
	}

	return f.add(v, path)
}

// quoteKey quotes a map key that contains brackets or starts with a quote,
// with a quote character the key doesn't contain.
func quoteKey(key string) (string, error) {
	if !strings.ContainsAny(key, "[]") && (key == "" || !isQuote(rune(key[0]))) {
		return key, nil
	}

	for _, q := range []string{`"`, "'", "`"} {
		if !strings.Contains(key, q) {
			return q + key + q, nil
		}
	}

	return "", fmt.Errorf("can't quote map key %q", key)
}

func join(path, name string) string {
	if path == "" {
		return name
	}

	return path + "." + name
}
