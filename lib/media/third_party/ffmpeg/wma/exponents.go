// WMA compatible decoder
// Copyright (c) 2002 The FFmpeg Project
//
// Translated to Go from FFmpeg 9.1's wmadec.c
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

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The exponents coded one by one are sixteenths of a decade.
const (
	exponentBias    = 60
	exponentsDecade = 16
	lowestExponent  = -60
	exponentCount   = 156
	// firstExponentV1 is added to the first exponent of version 1, and
	// firstExponentV2 the one the first of version 2 is a difference to.
	firstExponentV1 = 10
	firstExponentV2 = 36
)

// exponents are the envelope of a channel's spectrum, which its coefficients
// are multiplied by.
type exponents struct {
	values []float32
	// highest is the largest of values.
	highest float32
	// shift is that of the block size they were sent for.
	shift int
	valid bool
}

// readExponents reads the exponents of a block in the way the stream has them.
func (s *standard) readExponents(e *exponents, size *blockSize) error {
	if s.codedExponents {
		return s.readBands(e, size)
	}
	s.readCurve(e, size)
	return nil
}

// readBands reads the exponents of a block one band after the other.
func (s *standard) readBands(e *exponents, size *blockSize) error {
	r := &s.bits
	exponent, bands, at := firstExponentV2, size.bands, 0
	e.highest = 0
	set := func(width int) {
		v := s.tables.powers[exponent-lowestExponent]
		e.highest = max(e.highest, v)
		band := e.values[at : at+width]
		for i := range band {
			band[i] = v
		}
		at += width
	}
	if s.version == V1 {
		exponent = r.Int(5) + firstExponentV1
		set(bands[0])
		bands = bands[1:]
	}
	for _, width := range bands {
		exponent += int(s.tables.exponents.read(r)) - exponentBias
		if exponent < lowestExponent || exponent >= lowestExponent+exponentCount {
			return fmt.Errorf("exponent %d: %w", exponent, ErrInvalid)
		}
		set(width)
	}
	return nil
}

// lspCoefficients is how many line spectral pair coefficients an envelope is
// coded as.
const lspCoefficients = 10

// readCurve reads the exponents of a block as the line spectral pairs of a
// filter whose response they are.
func (s *standard) readCurve(e *exponents, size *blockSize) {
	var pairs [lspCoefficients]float32
	for i, values := range lspCodebook {
		pairs[i] = values[s.bits.Int(uint(log2(len(values))))]
	}
	e.highest = 0
	for i, w := range s.curve.cosines[:size.length] {
		p, q := float32(0.5), float32(0.5)
		for j := 0; j < lspCoefficients; j += 2 {
			q *= w - pairs[j]
			p *= w - pairs[j+1]
		}
		p = float32(p * float32(p*(2-w)))
		q = float32(q * float32(q*(2+w)))
		v := s.curve.inverseFourthRoot(p + q)
		e.highest = max(e.highest, v)
		e.values[i] = v
	}
}

// The inverse fourth root is looked up by the exponent of a float32 and the
// highest bits of its mantissa, and interpolated by the rest.
const (
	floatMantissaBits = 23
	floatExponents    = 256
	floatOne          = 127 << floatMantissaBits
	rootBits          = 7
)

// curveTables are what the response of a filter is computed with.
type curveTables struct {
	// cosines are twice the cosines of the coefficients' frequencies.
	cosines []float32
	scale   [floatExponents]float32
	base    [1 << rootBits]float32
	slope   [1 << rootBits]float32
}

func newCurveTables(frameLength int) *curveTables {
	t := &curveTables{cosines: make([]float32, frameLength)}
	step := float32(math.Pi / float64(frameLength))
	for i := range t.cosines {
		t.cosines[i] = float32(2 * gomath.Cos(float64(step*float32(i))))
	}
	for i := range t.scale {
		t.scale[i] = float32(gomath.Exp2(float64(i-126) * -0.25))
	}
	next := float32(1)
	for i := len(t.base) - 1; i >= 0; i-- {
		m := float64(len(t.base)+i) * (0.5 / float64(len(t.base)))
		root := float32(1 / math.Sqrt(math.Sqrt(float64(float32(m)))))
		t.base[i], t.slope[i] = float32(2*root)-next, next-root
		next = root
	}
	return t
}

// inverseFourthRoot is x to the power of -1/4, for x from zero.
func (t *curveTables) inverseFourthRoot(x float32) float32 {
	b := math.Float32bits(x)
	m := b >> (floatMantissaBits - rootBits) & (1<<rootBits - 1)
	rest := math.Float32frombits(b<<rootBits&(1<<floatMantissaBits-1) | floatOne)
	return t.scale[b>>floatMantissaBits&(floatExponents-1)] * (t.base[m] + float32(t.slope[m]*rest))
}
