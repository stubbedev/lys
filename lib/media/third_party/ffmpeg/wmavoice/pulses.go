// Windows Media Audio Voice decoder.
// Copyright (c) 2009 Ronald S. Bultje
//
// The adding of the pulses:
// adaptive and fixed codebook vector operations for ACELP-based codecs
// Copyright (c) 2008 Vladimir Voroshilov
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
// Translated to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package wmavoice

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

const (
	// halfFrame is the block of the frames whose pulses are in windows.
	halfFrame = frameSize / 2
	maxPulses = 10
	// tracks is how many interleaved tracks pulses are spread over.
	tracks = 5
)

// pulses are the fixed part of a block's excitation. Those whose bit
// in once is clear come back every lag samples.
type pulses struct {
	at   [maxPulses]int
	size [maxPulses]float32
	n    int
	lag  int
	once uint
}

func (p *pulses) put(at int, negative bool) {
	p.at[p.n], p.size[p.n] = at, 1
	if negative {
		p.size[p.n] = -1
	}
	p.n++
}

// add adds the pulses to a block.
func (p *pulses) add(out []float32) {
	for i, at := range p.at[:p.n] {
		if p.once>>i&1 != 0 {
			out[at] += p.size[i]
			continue
		}
		for ; at < len(out); at += p.lag {
			out[at] += p.size[i]
		}
	}
}

// read reads one or two pulses for each track.
func (p *pulses) read(r *msb.Reader, kind frameType) {
	p.once = 1<<maxPulses - 1
	size := uint(bits.Len(uint(halfFrame / tracks / kind.blocks)))
	for track := range tracks {
		negative := !r.Flag()
		first := r.Int(size)
		p.put(track+tracks*first, negative)
		if track < kind.pairs {
			second := r.Int(size)
			p.put(track+tracks*second, negative != (first < second))
		}
	}
}

// pulseWindow is where the pulses of a frame of two blocks may be: within
// span samples of places a pitch apart.
type pulseWindow struct {
	span int
	// long is set where the first block's pulses take fewer bits, the
	// window's place having taken more.
	long bool
	// count is how many windows start in each block, start where the
	// first does from the block's start.
	count, start [2]int
	// next is where in the second block the window after the first one's
	// last pulse is.
	next int
}

// read reads where the first window of a frame lies, whose blocks have the
// pitches given.
func (w *pulseWindow) read(r *msb.Reader, first, second int) {
	const short, step = 54, 4
	place := r.Int(6)
	w.long = place >= short
	if w.long {
		place += (place-short)*(step-1) + r.Int(2)
	}
	offset := int(windowPlaces[place])
	w.span = 16
	if min(first, second) > 32 {
		w.span = 24
	}
	at := offset
	for at < 0 {
		at += first
	}
	w.count[0] = (first - 1 + halfFrame - at) / first
	w.start[0] = at - w.span/2
	at += w.count[0] * first
	w.count[1] = (second - 1 + frameSize - at) / second
	w.start[1] = at - (frameSize+w.span)/2
	if offset < halfFrame {
		w.start[1] = w.earliest(w.start[1], second)
	}
	if offset < 0 {
		w.start[0] = w.earliest(w.start[0], first)
	}
}

// earliest is the first window that reaches into the block where one of
// those pitch apart starts at start.
func (w *pulseWindow) earliest(start, pitch int) int {
	for start-pitch+w.span > 0 {
		start -= pitch
	}
	return start
}

// windowPlaces are the samples the coded places of a window stand for.
var windowPlaces = [94]int16{
	-11, -9, -7, -5, -3, -1, 1, 3, 5, 7, 9, 11,
	13, 15, 18, 17, 19, 20, 21, 22, 23, 24, 25, 26,
	27, 28, 29, 30, 31, 32, 33, 35, 37, 39, 41, 43,
	45, 47, 49, 51, 53, 55, 57, 59, 61, 63, 65, 67,
	69, 71, 73, 75, 77, 79, 81, 83, 85, 87, 89, 91,
	93, 95, 97, 99, 101, 103, 105, 107, 109, 111, 113, 115,
	117, 119, 121, 123, 125, 127, 129, 131, 133, 135, 137, 139,
	141, 143, 145, 147, 149, 151, 153, 155, 157, 159,
}

// first reads the pulses in a block's first window, or two of a block that
// no window starts in.
func (w *pulseWindow) first(r *msb.Reader, block int, p *pulses) {
	size := uint(12)
	if w.long && block == 0 {
		size = 10
	}
	code := r.Int(size)
	if w.count[block] <= 0 {
		p.readPair(code)
		return
	}
	n, field := 4, 3
	if w.span == 24 {
		n, field = 3, 4
	}
	sign := 1 << (field - 1)
	for i := n - 1; i >= 0; i-- {
		at := (code&(sign-1))*n + i + w.start[block]
		for at < 0 {
			at += p.lag
		}
		if at < halfFrame {
			p.put(at, code&sign != 0)
		}
		code >>= field
	}
}

// readPair puts the two pulses of a code, 1, 3, 5 or 7 samples apart.
func (p *pulses) readPair(code int) {
	place := code & 0x1ff >> 1
	apart, taken := 1, 0
	for apart < 7 && place >= taken+halfFrame-apart {
		taken += halfFrame - apart
		apart += 2
	}
	at := place - taken
	negative := code&0x200 != 0
	p.once |= 3 << p.n
	p.put(at, negative)
	p.put(at+apart, negative != (code&1 != 0))
}

// mask is a set of the samples of a block of halfFrame, with room for the
// windows that reach past either end.
type mask [halfFrame + 2*maskMargin]bool

const maskMargin = 32

// drop takes n samples from the one at on out of the set.
func (m *mask) drop(at, n int) { clear(m[maskMargin+at:][:n]) }

func (m *mask) has(at int) bool { return m[maskMargin+at] }

// first is the first sample in the set, -1 for none.
func (m *mask) first() int {
	for at := range halfFrame {
		if m.has(at) {
			return at
		}
	}
	return -1
}

// second reads the pulse of a block outside its windows. It returns false
// where the code counts past the last place there is for it.
func (w *pulseWindow) second(r *msb.Reader, block int, p *pulses) bool {
	at := w.start[block]
	windows := w.count[block] > 0
	if windows {
		for at+w.span < 1 {
			at += p.lag
		}
	}
	around, size := 16, uint(4)
	if w.count[0] > 0 {
		around, size = 32, 5
		if block == 1 {
			around, size = 8, 3
			if windows {
				at = w.next
			}
		}
	}
	var free mask
	for i := range halfFrame {
		free[maskMargin+i] = true
	}
	place := 0
	if windows {
		place = at - around/2
		for ; at < halfFrame; at += p.lag {
			free.drop(at, w.span)
		}
	}
	at = 0
	for left := r.Int(size) + 1; left > 0; place++ {
		candidate := place
		for candidate < 0 {
			candidate += p.lag
		}
		if candidate >= halfFrame {
			if candidate = free.first(); candidate < 0 {
				return false
			}
		}
		if free.has(candidate) {
			free.drop(candidate, 1)
			at = candidate
			left--
		}
	}
	p.put(at, r.Flag())
	w.next = 0
	if past := (halfFrame - at) % p.lag; past != 0 {
		w.next = p.lag - past
	}
	return true
}
