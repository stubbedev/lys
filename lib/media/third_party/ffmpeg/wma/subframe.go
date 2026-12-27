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
	"errors"
	"fmt"
	"math/bits"
)

// decodeSubframe decodes the subframe selected into the outputs of its
// channels.
func (p *pro) decodeSubframe() error {
	r, size := &p.frame, &p.sizes[p.shift]
	if err := p.skipExtension(); err != nil {
		return err
	}
	if r.Flag() {
		return fmt.Errorf("reserved bit of a subframe: %w", errors.ErrUnsupported)
	}
	if err := p.readGroups(size); err != nil {
		return err
	}
	coded := false
	for _, i := range p.current {
		c := &p.channels[i]
		c.coded = r.Flag()
		coded = coded || c.coded
	}
	if coded {
		if err := p.readScales(size); err != nil {
			return err
		}
	}
	for _, i := range p.current {
		c := &p.channels[i]
		clear(c.subframe)
		if c.coded && r.Pos() < p.end {
			if err := p.readCoefficients(c); err != nil {
				return err
			}
		}
	}
	if coded {
		for i := range p.groups {
			p.unmixGroup(&p.groups[i], size)
		}
		for _, i := range p.current {
			c := &p.channels[i]
			p.scale(c, size)
			size.mdct.inverse(c.subframe, p.spectrum, p.work)
		}
	}
	for _, i := range p.current {
		c := &p.channels[i]
		c.overlap(p.frameLength()/2+c.at-size.length, size.length)
	}
	return nil
}

// skipExtension skips the bits of a subframe later versions may give a meaning.
func (p *pro) skipExtension() error {
	r := &p.frame
	if !r.Flag() {
		return nil
	}
	n := r.Int(2)
	if n == 0 {
		n = r.Int(uint(r.Int(4))) + 1
	}
	if r.Pos()+n > p.end {
		return fmt.Errorf("extension of %d bits past the end: %w", n, ErrInvalid)
	}
	r.Skip(uint(n))
	return nil
}

// readScales reads what the coefficients of a subframe are coded and scaled by.
func (p *pro) readScales(size *subframeSize) error {
	r := &p.frame
	stated := r.Flag()
	countBits := uint(bits.Len(uint((size.length + 3) / 4)))
	for _, i := range p.current {
		c := &p.channels[i]
		c.vectors = size.length
		if !stated {
			continue
		}
		if c.vectors = r.Int(countBits) * 4; c.vectors > size.length {
			return fmt.Errorf("%d coefficients in vectors of %d: %w", c.vectors, size.length, ErrInvalid)
		}
	}
	p.vectorsStated = stated
	step := p.readStep()
	modifierBits, modified := uint(0), len(p.current) > 1
	if modified {
		modifierBits = uint(r.Int(3))
	}
	for _, i := range p.current {
		c := &p.channels[i]
		c.step = step
		if modified && r.Flag() {
			c.step += r.Int(modifierBits) + 1
		}
	}
	for _, i := range p.current {
		if err := p.readScaleFactors(&p.channels[i], size); err != nil {
			return err
		}
	}
	return nil
}

// readStep reads the quantiser step the channels of a subframe start from.
func (p *pro) readStep() int {
	const (
		lowest, highest = -32, 31
		moreBits        = 5
		more            = 1<<moreBits - 1
	)
	r := &p.frame
	change := int(r.Signed(6))
	step := 90*p.bitsPerSample>>4 + change
	if change != lowest && change != highest {
		return step
	}
	extra := 0
	for r.Pos()+moreBits < p.end {
		v := r.Int(moreBits)
		extra += v
		if v != more {
			break
		}
	}
	if change == lowest {
		return step - extra
	}
	return step + extra
}

// scale turns the coefficients of a channel into the spectrum.
func (p *pro) scale(c *proChannel, size *subframeSize) {
	const fullScale = 1 << 15
	unit := fullScale / float64(size.length/2) / float64(uint64(1)<<(p.bitsPerSample-1))
	for b, factor := range c.scale.current {
		start, end := size.edges[b], size.edges[b+1]
		gain := c.step - (c.scale.highest-factor)*c.scale.step
		scale := float32(float64(float32(decibels(gain))) * unit)
		coefficients, spectrum := c.subframe[start:end], p.spectrum[start:end]
		for i, v := range coefficients {
			spectrum[i] = v * scale
		}
	}
}

// overlap joins the subframe of so many samples at sample at of the output with
// the end of the one before, over the shorter of the two.
func (c *proChannel) overlap(at, length int) {
	n := min(c.before, length)
	c.before = length
	half := n / 2
	window := blockOf(log2(n)).window
	before, after := c.output[at-half:at], c.output[at:at+half]
	low, high := window[:half], window[half:]
	for i := range before {
		j := half - 1 - i
		a, b := before[i], after[j]
		before[i] = float32(a*high[j]) - float32(b*low[i])
		after[j] = float32(a*low[i]) + float32(b*high[j])
	}
}
