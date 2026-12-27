// Wmapro compatible decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2011 Sascha Sommer, Benjamin Larsson
//
// Translated to Go from FFmpeg 9.1's wmaprodec.c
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
	"slices"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// scaleFactorBias is added to the coded difference of two scale factors, and
// firstScaleFactor what the first is a difference to, in units of the step.
const (
	scaleFactorBias  = 60
	firstScaleFactor = 45
)

// scaleFactors are those of a channel, in units of step decibels.
type scaleFactors struct {
	// buffers hold in turn the last that were sent, in the one at index kept for
	// a subframe of the size at index size, and those taken over from them.
	buffers [2][maxBands]int
	kept    int
	size    int
	// current are those of the subframe.
	current []int
	step    int
	highest int
	// sent says some were in this frame.
	sent bool
}

// readScaleFactors reads the scale factors of a channel, or takes the last.
func (p *pro) readScaleFactors(c *proChannel, size *subframeSize) error {
	r, s := &p.frame, &c.scale
	bands := len(size.edges) - 1
	s.current = s.buffers[1-s.kept][:bands]
	if s.sent {
		for b, source := range size.sources[s.size] {
			s.current[b] = s.buffers[s.kept][source]
		}
	}
	if c.first || r.Flag() {
		if s.sent {
			if err := p.changeScaleFactors(s.current); err != nil {
				return err
			}
		} else {
			s.step = r.Int(2) + 1
			factor := firstScaleFactor / s.step
			for b := range s.current {
				factor += int(p.tables.scaleFactors.read(r)) - scaleFactorBias
				s.current[b] = factor
			}
		}
		s.kept, s.size, s.sent = 1-s.kept, p.shift, true
	}
	s.highest = slices.Max(s.current)
	return nil
}

// The escape of a change to a scale factor: the change, the bands before it
// that keep theirs and the sign.
const (
	changeBits     = 8
	changeSkipBits = 5
)

// changeScaleFactors reads the differences to the scale factors taken over.
func (p *pro) changeScaleFactors(factors []int) error {
	r := &p.frame
	for b := 0; b < len(factors); b++ {
		code := p.tables.scaleFactorRuns.read(r)
		if code == spectralEnd {
			return nil
		}
		change, skip := int(code&spectralLevelMask), int(code>>spectralRunShift)
		if code == spectralEscape {
			change, skip = r.Int(changeBits), r.Int(changeSkipBits)
		}
		if b += skip; b >= len(factors) {
			return fmt.Errorf("scale factor %d of %d: %w", b, len(factors), ErrInvalid)
		}
		if !r.Flag() {
			change = -change
		}
		factors[b] += change
	}
	return nil
}

// proEscape is an escaped coefficient of Pro.
type proEscape struct{ runBits uint }

func (e proEscape) read(r *msb.Reader) (level uint32, run int, err error) {
	level = readLarge(r)
	switch {
	case !r.Flag():
	case !r.Flag():
		run = r.Int(2) + 1
	case !r.Flag():
		run = r.Int(e.runBits) + 4
	default:
		return 0, 0, fmt.Errorf("escape of a coefficient: %w", ErrInvalid)
	}
	return level, run, nil
}

// readCoefficients reads the coefficients of a channel into its subframe, which
// is zero: the first in vectors of four, the rest as runs of zeros and levels.
func (p *pro) readCoefficients(c *proChannel) error {
	r := &p.frame
	book := p.tables.spectral[r.Int(1)]
	enough := len(c.subframe) >> 8
	at, zeros, sparse := 0, 0, false
	for at+3 < c.vectors && (p.vectorsStated || !sparse) {
		vector := p.readVector()
		for i, v := range vector {
			if v == 0 {
				zeros++
				sparse = sparse || zeros > enough
				continue
			}
			c.subframe[at+i] = signed(float32(v), r)
			zeros = 0
		}
		at += 4
	}
	return readSpectrum(r, book, proEscape{runBits: uint(log2(len(c.subframe)-1)) + 1}, c.subframe, at)
}

// readVector reads the sizes of four coefficients.
func (p *pro) readVector() [4]uint32 {
	r := &p.frame
	if symbol := p.tables.quads.read(r); symbol != 0 {
		v := symbol - 1
		return [4]uint32{v >> 12, v >> 8 & 15, v >> 4 & 15, v & 15}
	}
	a, b := p.readPair()
	c, d := p.readPair()
	return [4]uint32{a, b, c, d}
}

func (p *pro) readPair() (a, b uint32) {
	if symbol := p.tables.pairs.read(&p.frame); symbol != 0 {
		return (symbol - 1) >> 4, (symbol - 1) & 15
	}
	return p.readSingle(), p.readSingle()
}

func (p *pro) readSingle() uint32 {
	v := p.tables.singles.read(&p.frame)
	if v == uint32(len(singleCodes)-1) {
		v += readLarge(&p.frame)
	}
	return v
}
