// WMA compatible codec
// Copyright (c) 2002-2007 The FFmpeg Project
//
// Translated to Go from FFmpeg 9.1's wma.c
// and changed for lys in 2026.
//
// This file is part of FFmpeg.
//
// FFmpeg is free software; you can redistribute it and/or
// modify it under the terms of the GNU Lesser General Public
// License as published by the Free Software Foundation; either
// version 2.1 of the License, or (at your option) any later version.
//
// FFmpeg is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU
// Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public
// License along with FFmpeg; if not, write to the Free Software
// Foundation, Inc., 51 Franklin Street, Fifth Floor, Boston, MA 02110-1301 USA
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// spectralCodebook is the codes of the runs of zeros and levels of the
// coefficients: the escape, the end of the block, then for each level from one
// up the runs from none up, as many as runs has for the level.
type spectralCodebook struct {
	codes   []uint32
	lengths []uint8
	runs    []uint16
}

// The values of a spectral code are its run in the high half and its level in
// the low one. Level zero marks the two codes that stand for neither.
const (
	spectralEscape = 0
	spectralEnd    = 1 << spectralRunShift

	spectralRunShift  = 16
	spectralLevelMask = 1<<spectralRunShift - 1
)

func (b *spectralCodebook) lookup() *lookup {
	values := make([]uint32, 0, len(b.codes))
	values = append(values, spectralEscape, spectralEnd)
	for i, runs := range b.runs {
		for run := range uint32(runs) {
			values = append(values, run<<spectralRunShift|uint32(i+1))
		}
	}
	return newLookup(b.codes, b.lengths, values)
}

// escape reads a coefficient too large or too far for a code of its own, up to
// its sign: its level and the zeros before it.
type escape interface {
	read(r *msb.Reader) (level uint32, run int, err error)
}

// readSpectrum reads the coefficients from index from up to the end of
// coefficients, which are zero.
func readSpectrum[E escape](r *msb.Reader, codes *lookup, escaped E, coefficients []float32, from int) error {
	for at := from; at < len(coefficients); at++ {
		code := codes.read(r)
		level, run := code&spectralLevelMask, int(code>>spectralRunShift)
		if level == 0 {
			if code == spectralEnd {
				return nil
			}
			var err error
			if level, run, err = escaped.read(r); err != nil {
				return err
			}
		}
		at += run
		if at >= len(coefficients) {
			return fmt.Errorf("coefficient %d of %d: %w", at, len(coefficients), ErrInvalid)
		}
		coefficients[at] = signed(float32(level), r)
	}
	return nil
}

// signed gives v the sign the next bit is, negative for a zero.
func signed(v float32, r *msb.Reader) float32 {
	const signBit = 31
	return math.Float32frombits(math.Float32bits(v) ^ uint32(r.Read(1)^1)<<signBit)
}

// readLarge reads a number of 8, 16, 24 or 31 bits.
func readLarge(r *msb.Reader) uint32 {
	size := uint(8)
	switch {
	case !r.Flag():
	case !r.Flag():
		size = 16
	case !r.Flag():
		size = 24
	default:
		size = 31
	}
	return uint32(r.Read(size))
}
