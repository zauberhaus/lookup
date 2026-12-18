// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package lookup

import "errors"

var (
	// ErrInvalidPath is returned for a path with an empty field name or
	// malformed brackets.
	ErrInvalidPath = errors.New("invalid path")
	// ErrInvalidIndex is returned for an index that isn't a number from 0 to
	// MaxIndex.
	ErrInvalidIndex = errors.New("invalid index")
	// ErrNotIndexable is returned for an index or key on a value that isn't a
	// slice, array or map.
	ErrNotIndexable = errors.New("field is not a slice, array or map")

	// Deprecated: no longer returned; maps with any key type are supported.
	ErrUnsupportedMap = errors.New("only maps with string keys are supported")
	// Deprecated: no longer returned; see ErrInvalidIndex and ErrNotIndexable.
	ErrNotMap = errors.New("field is not a map")
	// Deprecated: no longer returned; see ErrNotIndexable.
	ErrNotSlice = errors.New("field is not an array or slice")
)

// NotFoundError is returned for a field name that the struct doesn't have.
type NotFoundError struct {
	Name string
}

func (e *NotFoundError) Error() string {
	return "field not found: " + e.Name
}
