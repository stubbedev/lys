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
)

// quarterTurn is how many steps of the angles of a rotation make a right angle.
const quarterTurn = 32

// channelGroup is channels coded as mixes of each other.
type channelGroup struct {
	channels [maxProChannels]int
	count    int
	mixed    bool
	// bands says which scale factor bands are mixed.
	bands [maxBands]bool
	// matrix has a row of count factors for each channel.
	matrix [maxProChannels * maxProChannels]float32
}

// readGroups reads which channels of the subframe are mixed and how.
func (p *pro) readGroups(size *subframeSize) error {
	p.groups = p.groups[:0]
	if len(p.channels) == 1 {
		return nil
	}
	r := &p.frame
	if r.Flag() {
		return fmt.Errorf("channel transform bit: %w", errors.ErrUnsupported)
	}
	for _, i := range p.current {
		p.channels[i].grouped = false
	}
	for left := len(p.current); left > 0 && len(p.groups) < len(p.current); {
		p.groups = p.groups[:len(p.groups)+1]
		g := &p.groups[len(p.groups)-1]
		g.count = 0
		for _, i := range p.current {
			if c := &p.channels[i]; !c.grouped && (left <= 2 || r.Flag()) {
				c.grouped = true
				g.channels[g.count] = i
				g.count++
			}
		}
		if err := p.readMix(g); err != nil {
			return err
		}
		if g.mixed {
			all := r.Flag()
			for b := range len(size.edges) - 1 {
				g.bands[b] = all || r.Flag()
			}
		}
		left -= g.count
	}
	return nil
}

// readMix reads the matrix of a group, if it is mixed.
func (p *pro) readMix(g *channelGroup) error {
	r := &p.frame
	g.mixed = false
	switch {
	case g.count == 2:
		if r.Flag() {
			if r.Flag() {
				return fmt.Errorf("transform of two channels: %w", errors.ErrUnsupported)
			}
			return nil
		}
		copy(g.matrix[:], fixedDecorrelation[2])
		if len(p.channels) == 2 {
			copy(g.matrix[:], []float32{1, -1, 1, 1})
		}
	case g.count < 2 || !r.Flag():
		return nil
	case r.Flag():
		p.readRotations(g)
	case g.count >= len(fixedDecorrelation):
		return fmt.Errorf("transform of %d channels: %w", g.count, errors.ErrUnsupported)
	default:
		copy(g.matrix[:], fixedDecorrelation[g.count])
	}
	g.mixed = true
	return nil
}

// readRotations reads the matrix of a group as the angles between each two of
// its channels.
func (p *pro) readRotations(g *channelGroup) {
	r, n := &p.frame, g.count
	var angles [maxProChannels * (maxProChannels - 1) / 2]int
	for i := range n * (n - 1) / 2 {
		angles[i] = r.Int(6)
	}
	clear(g.matrix[:n*n])
	for i := range n {
		g.matrix[i*n+i] = -1
		if r.Flag() {
			g.matrix[i*n+i] = 1
		}
	}
	next := 0
	for i := 1; i < n; i++ {
		row := g.matrix[i*n : i*n+i+1]
		for x := range i {
			sine, cosine := p.tables.angle(angles[next])
			next++
			other := g.matrix[x*n : x*n+i+1]
			for y, a := range other {
				b := row[y]
				other[y] = float32(a*sine) - float32(b*cosine)
				row[y] = float32(a*cosine) + float32(b*sine)
			}
		}
	}
}

// angle is the sine and cosine of an angle of the first half of a turn.
func (t *proTables) angle(steps int) (sine, cosine float32) {
	if steps < quarterTurn {
		return t.sines[steps], t.sines[quarterTurn-steps]
	}
	return t.sines[2*quarterTurn-steps], -t.sines[steps-quarterTurn]
}

// unmixGroup turns the mixes of a group into its channels.
func (p *pro) unmixGroup(g *channelGroup, size *subframeSize) {
	// plainGain is about the root of two, what the mix of two channels is
	// louder by.
	const plainGain = 181.0 / 128
	if !g.mixed {
		return
	}
	for b := range len(size.edges) - 1 {
		start, end := size.edges[b], size.edges[b+1]
		switch {
		case g.bands[b] && g.count == 2:
			first := p.channels[g.channels[0]].subframe[start:end]
			second := p.channels[g.channels[1]].subframe[start:end]
			unmixPair(first, second, [4]float32(g.matrix[:4]))
		case g.bands[b]:
			p.unmixBand(g, start, end)
		case len(p.channels) == 2:
			for _, i := range g.channels[:g.count] {
				band := p.channels[i].subframe[start:end]
				for k := range band {
					band[k] *= plainGain
				}
			}
		}
	}
}

func unmixPair(first, second []float32, m [4]float32) {
	second = second[:len(first)]
	for k, a := range first {
		b := second[k]
		first[k] = float32(a*m[0]) + float32(b*m[1])
		second[k] = float32(a*m[2]) + float32(b*m[3])
	}
}

// unmixBand multiplies the coefficients from start up to end by the matrix.
func (p *pro) unmixBand(g *channelGroup, start, end int) {
	n := g.count
	var planes [maxProChannels][]float32
	for i, channel := range g.channels[:n] {
		planes[i] = p.channels[channel].subframe[start:end]
	}
	var mix [maxProChannels]float32
	for k := range end - start {
		for i := range n {
			mix[i] = planes[i][k]
		}
		for i := range n {
			var sum float32
			for j, factor := range g.matrix[i*n : i*n+n] {
				sum += float32(mix[j] * factor)
			}
			planes[i][k] = sum
		}
	}
}
