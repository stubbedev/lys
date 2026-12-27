// WMA compatible codec
// Copyright (c) 2002-2007 The FFmpeg Project
//
// WMA compatible decoder
// Copyright (c) 2002 The FFmpeg Project
//
// Translated to Go from FFmpeg 9.1's wma.c and wmadec.c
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

import "math"

// noiseLength is how many numbers the noise repeats after.
const noiseLength = 1 << 13

// highGainBias is added to the coded difference of the gains of two bands.
const highGainBias = 18

// noise fills what the coefficients leave out of a spectrum.
type noise struct {
	table [noiseLength]float32
	next  int
	// amplitude is that of table, before the root of three.
	amplitude float32
	// powers is that of each band of the block being filled.
	powers [len(criticalFrequencies) + 1]float32
}

// noiseBand is a band that may be noise, and its gain in decibels when it is.
type noiseBand struct {
	noise bool
	gain  int
}

func newNoise(codedExponents bool) *noise {
	n := &noise{amplitude: 0.04}
	if codedExponents {
		n.amplitude = 0.02
	}
	scale := float32(float64(math.Sqrt(3)/(1<<31)) * float64(n.amplitude))
	seed := uint32(1)
	for i := range n.table {
		seed = seed*314159 + 1
		n.table[i] = float32(int32(seed)) * scale
	}
	return n
}

// take is the next number.
func (n *noise) take() float32 {
	v := n.table[n.next%noiseLength]
	n.next = (n.next + 1) % noiseLength
	return v
}

// fill sets the spectrum of a channel to its levels under its envelope, scaled,
// from coefficient start on, with noise added, and to noise where it has none.
func (n *noise) fill(c *standardChannel, size *blockSize, e envelope, start int, scale, norm float32) {
	spectrum, levels := c.spectrum[:size.length], c.levels
	for i := range start {
		spectrum[i] = float32(n.take()*e.at(i)) * scale
	}
	loudest := n.measure(c, size, e)

	e.skip(start)
	n.add(spectrum[start:size.noiseStart], levels, e, scale)
	levels = levels[size.noiseStart-start:]
	e.skip(size.noiseStart - start)
	at := size.noiseStart
	for j, width := range size.noiseBands {
		band := spectrum[at : at+width]
		if c.bands[j].noise {
			share := float32(math.Sqrt(float64(n.powers[j] / loudest)))
			gain := float32(float64(share)*decibels(c.bands[j].gain)) / float32(c.exponents.highest*n.amplitude) * norm
			for i := range band {
				band[i] = float32(n.take()*e.at(i)) * gain
			}
		} else {
			n.add(band, levels, e, scale)
			levels = levels[width:]
		}
		e.skip(width)
		at += width
	}
	scale *= e.last()
	for i := range spectrum[at:] {
		spectrum[at+i] = n.take() * scale
	}
}

// add sets the spectrum to the levels and noise, scaled.
func (n *noise) add(spectrum, levels []float32, e envelope, scale float32) {
	levels = levels[:len(spectrum)]
	for i, level := range levels {
		spectrum[i] = float32((level+n.take())*e.at(i)) * scale
	}
}

// measure sets the powers of the bands that are noise and returns that of the
// last, which the gains are relative to.
func (n *noise) measure(c *standardChannel, size *blockSize, e envelope) float32 {
	last := float32(1)
	e.skip(size.noiseStart)
	for j, width := range size.noiseBands {
		if c.bands[j].noise {
			var sum float32
			for i := range width {
				v := e.at(i)
				sum += float32(v * v)
			}
			last = sum / float32(width)
			n.powers[j] = last
		}
		e.skip(width)
	}
	return last
}

// envelope is the exponents of a channel seen from a block that may be of
// another size than the one they came with.
type envelope struct {
	values []float32
	start  int
	// up and down are the shifts of the block's size and the exponents'.
	up, down uint
}

// at is the exponent of the coefficient i after the start.
func (e *envelope) at(i int) float32 { return e.values[e.start+i<<e.up>>e.down] }

// skip moves the start by n coefficients.
func (e *envelope) skip(n int) { e.start += n << e.up >> e.down }

// last is the exponent before the start.
func (e *envelope) last() float32 { return e.values[e.start+(-1<<e.up)>>e.down] }

// scale sets the spectrum to the levels under the envelope, scaled.
func (e envelope) scale(spectrum, levels []float32, scale float32) {
	levels = levels[:len(spectrum)]
	for i, level := range levels {
		spectrum[i] = float32(level*e.at(i)) * scale
	}
}
