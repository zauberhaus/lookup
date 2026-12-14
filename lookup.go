// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package lookup

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	utils "github.com/zauberhaus/reflect_utils"
	"github.com/zauberhaus/slice_utils"
)

type mode int

const (
	get mode = iota
	set
	exists
	create
)

func Exists(obj any, path string) (bool, error) {
	parts := split(path)

	v := reflect.ValueOf(obj)

	if !utils.IsStruct(v) {
		return false, fmt.Errorf("exists supports only structs")
	}

	result, err := process(v, exists, nil, nil, parts...)
	if err != nil {
		return false, err
	}

	return !utils.IsNil(result), nil
}

func Get(obj any, path string) (any, error) {
	parts := split(path)

	v := reflect.ValueOf(obj)

	if !utils.IsStruct(v) {
		return nil, fmt.Errorf("get supports only structs")
	}

	return process(v, get, nil, nil, parts...)
}

func Create(obj any, path string) (any, error) {
	parts := split(path)

	v := reflect.ValueOf(obj)

	if !utils.IsStruct(v) {
		return nil, fmt.Errorf("create supports only structs")
	}

	if !utils.IsPointer(v) {
		return nil, fmt.Errorf("create supports only struct pointers")
	}

	return process(v, create, nil, nil, parts...)
}

// Set sets the field at path to value. A string is parsed into the type of
// the field; hooks parse it into types Parse doesn't know, such as an
// interface type.
func Set(obj any, path string, value any, hooks ...ParserHook) (any, error) {

	parts := split(path)

	v := reflect.ValueOf(obj)

	if !utils.IsStruct(v) {
		return nil, fmt.Errorf("set supports only structs")
	}

	if !utils.IsPointer(v) {
		return nil, fmt.Errorf("set supports only struct pointers")
	}

	return process(v, set, value, hooks, parts...)
}

func process(v reflect.Value, mode mode, value any, hooks []ParserHook, path ...string) (any, error) {
	if len(path) == 0 {
		return nil, nil
	}

	return walk(v, tokenize(path), mode, value, hooks)
}

// token is a step of a path: the field of a struct or, with isKey, an index
// of a slice or array or a key of a map.
type token struct {
	name  string
	isKey bool
}

// tokenize splits the parts of a path into its steps: "a[1][x]" is the
// field a, the index 1 and the key x. Field names are case insensitive, keys
// are not.
func tokenize(parts []string) []token {
	var tokens []token

	for _, part := range parts {
		part = strings.Trim(part, " \t\n\r")

		name, keys, ok := brackets(part)
		if !ok {
			name, keys = part, nil
		}

		tokens = append(tokens, token{name: strings.ToLower(name)})
		for _, k := range keys {
			tokens = append(tokens, token{name: k, isKey: true})
		}
	}

	return tokens
}

// brackets splits "a[1][x]" into a and [1 x]. Brackets in quotes don't count;
// a quote only starts at the beginning of a key.
// It isn't ok if a bracket isn't closed or something follows the last one.
func brackets(part string) (string, []string, bool) {
	start := strings.IndexByte(part, '[')
	if start < 0 {
		return part, nil, true
	}

	name, rest := part[:start], part[start:]

	var keys []string

	for len(rest) > 0 {
		if rest[0] != '[' {
			return "", nil, false
		}

		end, depth, quote := -1, 0, rune(0)
		prev := rune(0)

		for i, r := range rest {
			switch {
			case quote != 0:
				if r == quote {
					quote = 0
				}
			case isQuote(r) && prev == '[':
				quote = r
			case r == '[':
				depth++
			case r == ']':
				depth--
				if depth == 0 {
					end = i
				}
			}

			if end >= 0 {
				break
			}

			prev = r
		}

		if end < 0 {
			return "", nil, false
		}

		keys = append(keys, rest[1:end])
		rest = rest[end+1:]
	}

	return name, keys, true
}

// walk follows the steps in tokens from v and gets, sets or creates the value
// at their end, or checks that it exists. v must be addressable to change it.
func walk(v reflect.Value, tokens []token, mode mode, value any, hooks []ParserHook) (any, error) {
	if len(tokens) == 0 {
		return finish(v, mode, value, hooks)
	}

	// nothing exists below a nil value
	if mode == exists && utils.IsNil(v) {
		return nil, nil
	}

	v, ok, err := deref(v, mode)
	if err != nil || !ok {
		return nil, err
	}

	tk, rest := tokens[0], tokens[1:]

	if !tk.isKey {
		return walkField(v, tk.name, rest, mode, value, hooks)
	}

	switch v.Kind() {
	case reflect.Slice, reflect.Array:
		index, err := parseIndex(tk.name, v.Len())
		if err != nil {
			return nil, err
		}

		if v.Kind() == reflect.Array {
			return walkArray(v, index, rest, mode, value, hooks)
		}

		return walkSlice(v, index, rest, mode, value, hooks)
	case reflect.Map:
		return walkMap(v, tk.name, rest, mode, value, hooks)
	default:
		return nil, ErrNotMap
	}
}

// deref follows the pointers in v. A nil pointer gets a new value: get uses it
// without adding it to the object, set and create add it and exists stops,
// which isn't ok.
func deref(v reflect.Value, mode mode) (reflect.Value, bool, error) {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			if mode == exists {
				return v, false, nil
			}

			val, err := utils.NewWithDefaultsOf(v.Type())
			if err != nil {
				return v, false, err
			}

			n := reflect.ValueOf(val)

			if mode != get {
				if !v.CanSet() {
					return v, false, fmt.Errorf("field isn't addressable: %v", v.Type())
				}

				v.Set(n)
			}

			v = n
		}

		v = v.Elem()
	}

	return v, true, nil
}

// finish handles the value at the end of the path.
func finish(v reflect.Value, mode mode, value any, hooks []ParserHook) (any, error) {
	switch mode {
	case set:
		return assign(v, value, hooks)
	case create:
		if utils.IsNil(v) {
			val, err := utils.NewWithDefaultsOf(v.Type())
			if err != nil {
				return nil, err
			}

			if !v.CanSet() {
				return nil, fmt.Errorf("field isn't addressable: %v", v.Type())
			}

			v.Set(reflect.ValueOf(val))

			return val, nil
		}
	}

	if !v.CanInterface() {
		return nil, fmt.Errorf("field isn't accessible: %v", v.Type())
	}

	return v.Interface(), nil
}

func walkField(v reflect.Value, name string, rest []token, mode mode, value any, hooks []ParserHook) (any, error) {
	if v.Kind() != reflect.Struct {
		return nil, errors.New("field isn't a struct")
	}

	t := v.Type()

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)

		if strings.ToLower(field.Name) != name {
			continue
		}

		if !field.IsExported() {
			return nil, fmt.Errorf("field %v is not exported", name)
		}

		return walk(v.Field(i), rest, mode, value, hooks)
	}

	return nil, &NotFoundError{name}
}

// parseIndex parses the index of a slice or array of length l: an empty index
// is the one after the last element.
func parseIndex(key string, l int) (int, error) {
	if key == "" {
		return l, nil
	}

	idx, err := strconv.Atoi(key)
	if err != nil {
		return 0, ErrNotMap
	}

	if idx < 0 {
		return 0, fmt.Errorf("invalid index %v", idx)
	}

	return idx, nil
}

func walkSlice(v reflect.Value, index int, rest []token, mode mode, value any, hooks []ParserHook) (any, error) {
	if index >= v.Len() {
		switch mode {
		case exists:
			return nil, nil
		case get:
			// get continues on a new element without adding it
			_, elem, err := newElem(v.Type().Elem())
			if err != nil {
				return nil, err
			}

			return walk(elem, rest, mode, value, hooks)
		}

		s := v
		for s.Len() <= index {
			elem, err := gapElem(v.Type().Elem())
			if err != nil {
				return nil, err
			}

			s = reflect.Append(s, elem)
		}

		if !v.CanSet() {
			return nil, fmt.Errorf("field isn't addressable: %v", v.Type())
		}

		v.Set(s)
	}

	return walk(v.Index(index), rest, mode, value, hooks)
}

// gapElem is an element added to a slice to reach an index. Pointers, slices,
// maps and interfaces stay nil: a later step creates them if it needs them.
func gapElem(e reflect.Type) (reflect.Value, error) {
	switch e.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface:
		return reflect.Zero(e), nil
	default:
		_, elem, err := newElem(e)
		return elem, err
	}
}

func walkArray(v reflect.Value, index int, rest []token, mode mode, value any, hooks []ParserHook) (any, error) {
	if index >= v.Len() {
		switch mode {
		case exists:
			return nil, nil
		case get:
			_, elem, err := newElem(v.Type().Elem())
			if err != nil {
				return nil, err
			}

			return walk(elem, rest, mode, value, hooks)
		default:
			return nil, errors.New("array isn't expandable")
		}
	}

	return walk(v.Index(index), rest, mode, value, hooks)
}

func walkMap(v reflect.Value, key string, rest []token, mode mode, value any, hooks []ParserHook) (any, error) {
	if v.IsNil() {
		switch mode {
		case exists:
			return nil, nil
		case get:
			// get looks up the key in a new map without adding it
			v = reflect.MakeMap(v.Type())
		default:
			if !v.CanSet() {
				return nil, fmt.Errorf("field isn't addressable: %v", v.Type())
			}

			v.Set(reflect.MakeMap(v.Type()))
		}
	}

	k, err := mapKey(v.Type().Key(), key, hooks)
	if err != nil {
		return nil, err
	}

	e := v.Type().Elem()

	if len(rest) == 0 && mode == set {
		// nil removes the key, a typed nil is a value
		if value == nil {
			v.SetMapIndex(k, reflect.Value{})
			return nil, nil
		}

		tmp := reflect.New(e).Elem()

		val, err := assign(tmp, value, hooks)
		if err != nil {
			return nil, err
		}

		v.SetMapIndex(k, tmp)

		return val, nil
	}

	elem := v.MapIndex(k)
	if !elem.IsValid() {
		if mode == exists {
			return nil, nil
		}

		_, elem, err = newElem(e)
		if err != nil {
			return nil, err
		}
	}

	// a value in a map isn't addressable: change a copy and put it back
	tmp := reflect.New(e).Elem()
	tmp.Set(elem)

	val, err := walk(tmp, rest, mode, value, hooks)
	if err != nil {
		return nil, err
	}

	if mode == set || mode == create {
		v.SetMapIndex(k, tmp)
	}

	return val, nil
}

// mapKey parses key, without quotes, into the key type t of a map.
func mapKey(t reflect.Type, key string, hooks []ParserHook) (reflect.Value, error) {
	key = unquote(key)
	k := reflect.ValueOf(key)

	switch {
	case t.Kind() == reflect.String:
		return k.Convert(t), nil
	case t.Kind() == reflect.Interface && k.Type().Implements(t):
		return k, nil
	}

	val, err := Parse(key, t, hooks...)
	if err != nil {
		return reflect.Value{}, err
	}

	k = reflect.ValueOf(val)

	if !k.IsValid() || !k.Type().AssignableTo(t) {
		if !k.IsValid() || !k.CanConvert(t) {
			return reflect.Value{}, fmt.Errorf("invalid key %q for %v", key, t)
		}

		k = k.Convert(t)
	}

	return k, nil
}

// assign sets field to value. A string is parsed into the type of the field,
// a value is put on the heap for a pointer field and a pointer is followed for
// a value field. Numbers are converted.
func assign(field reflect.Value, value any, hooks []ParserHook) (val any, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("%v", r)
			}
		}
	}()

	if !field.CanSet() {
		return nil, fmt.Errorf("field isn't addressable: %v", field.Type())
	}

	t := field.Type()
	f := reflect.ValueOf(value)

	if !f.IsValid() {
		z := reflect.Zero(t)
		field.Set(z)

		return z.Interface(), nil
	}

	if t.Kind() == reflect.Interface {
		if f.Type().Implements(t) {
			field.Set(f)
			return value, nil
		}

		if txt, ok := hookInput(f, t, hooks); ok {
			val, err := parseInterface(txt, t, hooks)
			if err != nil {
				return nil, err
			}

			field.Set(reflect.ValueOf(val))

			return val, nil
		}

		return nil, fmt.Errorf("%v doesn't implement %v", f.Type(), t)
	}

	if t.Kind() == reflect.Pointer {
		if f.Kind() != reflect.Pointer {
			value = utils.CopyToHeap(value)
			f = reflect.ValueOf(value)
		}
	} else if f.Kind() == reflect.Pointer {
		if f.IsNil() {
			return nil, fmt.Errorf("can't set a nil %v to a %v field", f.Type(), t)
		}

		value = utils.FromPointer(value)
		f = reflect.ValueOf(value)
	}

	var txt *string

	if f.Kind() == reflect.String {
		s := f.String()
		txt = &s
	} else if f.Kind() == reflect.Pointer && !f.IsNil() && f.Elem().Kind() == reflect.String {
		s := f.Elem().String()
		txt = &s
	}

	if txt != nil {
		val, err := Parse(*txt, t, hooks...)
		if err != nil {
			return nil, err
		}

		field.Set(reflect.ValueOf(val))

		return val, nil
	}

	if canConvert(f, t) {
		f = f.Convert(t)
		value = f.Interface()
	} else if f.Type() != t {
		return nil, fmt.Errorf("invalid data type %v for %v field", f.Type(), t)
	}

	field.Set(f)

	return value, nil
}

// newElem returns the default of an element of type e, which isn't added to
// anything yet. An interface has no default, so its element is the zero value.
func newElem(e reflect.Type) (any, reflect.Value, error) {
	tmp, err := utils.NewWithDefaultsOf(e)
	if err != nil {
		return nil, reflect.Value{}, err
	}

	elem := reflect.ValueOf(tmp)
	if !elem.IsValid() {
		elem = reflect.Zero(e)
	}

	return tmp, elem, nil
}

// canConvert is reflect's CanConvert without the integer to string conversion,
// which would turn a number into the character with that code.
func canConvert(f reflect.Value, t reflect.Type) bool {
	if t.Kind() == reflect.String {
		switch f.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return false
		}
	}

	return f.CanConvert(t)
}

// split splits a path at the dots that aren't in brackets or quotes. A quote
// only starts at the beginning of a part or of a key in brackets and ends
// with the same quote character, so a key can contain other quotes.
func split(path string) []string {
	var parts []string

	start, depth, quote := 0, 0, rune(0)
	prev := rune(0)

	for i, r := range path {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case isQuote(r) && (i == start || prev == '['):
			quote = r
		case r == '[':
			depth++
		case r == ']':
			if depth > 0 {
				depth--
			}
		case r == '.' && depth == 0:
			if i > start {
				parts = append(parts, path[start:i])
			}

			start = i + 1
		}

		prev = r
	}

	if start < len(path) {
		parts = append(parts, path[start:])
	}

	return slice_utils.Convert(parts, func(val string) string {
		return strings.Trim(val, "\"'` \t\n\r")
	})
}

func isQuote(r rune) bool {
	return r == '"' || r == '\'' || r == '`'
}

// unquote removes the quotes around key, if it has them.
func unquote(key string) string {
	if len(key) >= 2 && isQuote(rune(key[0])) && key[len(key)-1] == key[0] {
		return key[1 : len(key)-1]
	}

	return key
}
