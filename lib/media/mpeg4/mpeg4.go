// Package mpeg4 implements an MPEG-4 Part 2 Visual decoder.
package mpeg4

import "errors"

var (
	// ErrInvalid reports malformed data.
	ErrInvalid = errors.New("mpeg4: invalid data")
	// ErrUnsupported reports a well-formed stream that uses a tool this package does not decode.
	ErrUnsupported = errors.New("mpeg4: unsupported")
)

// Bounds of a picture this decoder allocates for: as wide and tall as
// 8K, and no more pixels than 8K UHD.
const (
	MaxWidth  = 8192
	MaxHeight = 8192
	MaxPixels = 8192 * 4320
)
