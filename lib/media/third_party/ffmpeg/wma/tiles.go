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
	"math/bits"
)

// readTiles reads how the frame is split into subframes, for each channel on
// its own. The channels with the least samples yet say for the next size, in
// turn, whether it is theirs.
func (p *pro) readTiles() error {
	r, frame := &p.frame, p.frameLength()
	shortest := p.sizes[len(p.sizes)-1].length
	for i := range p.channels {
		p.channels[i].count = 0
	}
	shared := len(p.sizes) == 1 || r.Flag()
	var filled [maxProChannels]int
	for least, behind := 0, len(p.channels); least < frame; {
		var takes [maxProChannels]bool
		for i := range p.channels {
			if filled[i] == least {
				takes[i] = shared || behind == 1 || least == frame-shortest || r.Flag()
			}
		}
		shift := len(p.sizes) - 1
		if least != frame-shortest {
			var err error
			if shift, err = p.readSubframeSize(); err != nil {
				return err
			}
		}
		length := p.sizes[shift].length
		least += length
		for i := range p.channels {
			c := &p.channels[i]
			switch {
			case takes[i]:
				filled[i] += length
				if c.count == maxSubframes || filled[i] > frame {
					return fmt.Errorf("subframes of %d samples in a frame of %d: %w", filled[i], frame, ErrInvalid)
				}
				c.subframes[c.count] = uint8(shift)
				c.count++
			case filled[i] < least:
				least, behind = filled[i], 1
			case filled[i] == least:
				behind++
			}
		}
	}
	return nil
}

// readSubframeSize reads the size of a subframe, as an index into the sizes.
func (p *pro) readSubframeSize() (int, error) {
	r, halvings := &p.frame, len(p.sizes)-1
	if r.Pos() >= p.end {
		return 0, fmt.Errorf("subframe past the end: %w", ErrInvalid)
	}
	size := uint(bits.Len(uint(halvings)))
	shift := 0
	if halvings == 2 || halvings == 4 {
		if r.Flag() {
			shift = 1 + r.Int(size-1)
		}
	} else {
		shift = r.Int(size)
	}
	if shift > halvings {
		return 0, fmt.Errorf("subframe size %d of %d: %w", shift, halvings+1, ErrInvalid)
	}
	return shift, nil
}

// selectSubframe finds the channels that have the next subframe, the earliest
// of the frame, and reports whether there is one.
func (p *pro) selectSubframe() bool {
	at, shift := p.frameLength(), uint8(0)
	for i := range p.channels {
		if c := &p.channels[i]; c.at < at {
			at, shift = c.at, c.subframes[c.next]
		}
	}
	if at == p.frameLength() {
		return false
	}
	p.shift = int(shift)
	size := &p.sizes[shift]
	p.current = p.current[:0]
	for i := range p.channels {
		c := &p.channels[i]
		if c.at != at || c.subframes[c.next] != shift {
			continue
		}
		p.current = append(p.current, i)
		start := p.frameLength()/2 + at
		c.subframe = c.output[start : start+size.length]
		c.first = c.next == 0
		c.next++
		c.at += size.length
	}
	return true
}
