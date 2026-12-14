// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package values

import (
	"reflect"

	"github.com/zauberhaus/lookup"
)

// Marshal returns the values of obj by path, as New collects them, so that
// Unmarshal can set them again.
func Marshal[P ~*T, T any](obj P) (map[string]any, error) {
	return lookup.Flatten(obj, lookup.SkipField(func(field reflect.StructField) bool {
		return field.Tag.Get("env") == "--"
	}))
}

// Unmarshal sets the values of obj by path, as Marshal returns them.
func Unmarshal[P ~*T, T any](values map[string]any, obj P, hooks ...lookup.ParserHook) error {
	for k, v := range values {
		_, err := lookup.Set(obj, k, v, hooks...)
		if err != nil {
			return err
		}
	}

	return nil
}
