// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package lookup

import "reflect"

// copyKey identifies a pointer, map or slice that is already copied: the
// address alone isn't enough, a struct and its first field share it.
type copyKey struct {
	ptr uintptr
	typ reflect.Type
	len int
}

// DeepCopy returns a deep copy of val, which may also be a reflect.Value.
// Pointers, maps and slices that are reached more than once are copied once,
// so the copy keeps shared values shared and cycles end. Unexported fields
// can't be set via reflection and stay shallow copies.
func DeepCopy(val any) reflect.Value {
	v, ok := val.(reflect.Value)
	if !ok {
		v = reflect.ValueOf(val)
	}

	return deepCopy(v, map[copyKey]reflect.Value{})
}

func deepCopy(v reflect.Value, seen map[copyKey]reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}

		key := copyKey{v.Pointer(), v.Type(), 0}
		if c, ok := seen[key]; ok {
			return c
		}

		// register the copy before its value, which may lead back to it
		p := reflect.New(v.Type().Elem())
		seen[key] = p
		p.Elem().Set(deepCopy(v.Elem(), seen))

		return p

	case reflect.Interface:
		if v.IsNil() {
			return v
		}

		c := reflect.New(v.Type()).Elem()
		c.Set(deepCopy(v.Elem(), seen))

		return c

	case reflect.Struct:
		c := reflect.New(v.Type()).Elem()
		c.Set(v)
		copyFields(c, seen)

		return c

	case reflect.Slice:
		if v.IsNil() {
			return v
		}

		c := reflect.MakeSlice(v.Type(), v.Len(), v.Len())

		// an empty slice has no elements to share
		if v.Len() > 0 {
			key := copyKey{v.Pointer(), v.Type(), v.Len()}
			if s, ok := seen[key]; ok {
				return s
			}

			seen[key] = c
		}

		for i := range v.Len() {
			c.Index(i).Set(deepCopy(v.Index(i), seen))
		}

		return c

	case reflect.Array:
		c := reflect.New(v.Type()).Elem()
		for i := range v.Len() {
			c.Index(i).Set(deepCopy(v.Index(i), seen))
		}

		return c

	case reflect.Map:
		if v.IsNil() {
			return v
		}

		key := copyKey{v.Pointer(), v.Type(), 0}
		if c, ok := seen[key]; ok {
			return c
		}

		c := reflect.MakeMapWithSize(v.Type(), v.Len())
		seen[key] = c

		iter := v.MapRange()
		for iter.Next() {
			c.SetMapIndex(iter.Key(), deepCopy(iter.Value(), seen))
		}

		return c
	}

	return v
}

// copyFields replaces the fields of the addressable struct v, which starts as
// a shallow copy, by their deep copies. Unexported fields cannot be set via
// reflection and stay shallow copies, but the exported fields of embedded
// unexported struct types are settable and are copied as well.
func copyFields(v reflect.Value, seen map[copyKey]reflect.Value) {
	for i := range v.NumField() {
		f := v.Field(i)

		switch {
		case f.CanSet():
			f.Set(deepCopy(f, seen))
		case v.Type().Field(i).Anonymous && f.Kind() == reflect.Struct:
			copyFields(f, seen)
		}
	}
}
