// Windows Media Audio Lossless decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2011 Sascha Sommer, Benjamin Larsson
// Copyright (c) 2011 Andreas Öman
// Copyright (c) 2011 - 2012 Mashiat Sarker Shakkhar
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

package wmalossless

import (
	"errors"
	"math/bits"
	"slices"
)

const (
	maxSubframes = 32
	// maxPaddingBits is the size of the count of a tile's low zero bits.
	maxPaddingBits = 5
	drcBits        = 8
)

// errUnseekable is a frame that goes on from one the decoder did not
// decode.
var errUnseekable = errors.New("no seekable tile yet")

// tiling is how a channel's samples of the frame split into subframes.
type tiling struct {
	lengths [maxSubframes]int
	count   int
	// next is the subframe decoded next, done the samples before it.
	next, done int
}

// decodeFrame decodes the frame at the frame window and appends its
// samples; on an error it appends none. It reports whether another frame
// follows.
func (d *Decoder) decodeFrame(dst []int16) (_ []int16, more bool, err error) {
	r := &d.frame
	base, size := len(dst), d.samplesPerFrame*d.channels
	if base+size > d.limit {
		return dst, false, invalid("more than %d samples in a packet", maxPacketSamples)
	}
	length := 0
	if d.lengthPrefixed {
		length = r.Int(d.sizeBits)
	}
	if err := d.readTiling(); err != nil {
		return dst, false, err
	}
	if d.dynamicRange {
		r.Skip(drcBits)
	}
	samples, err := d.readSkips()
	if err != nil {
		return dst, false, err
	}
	out := slices.Grow(dst, size)[:base+size]
	for whole := false; !whole; {
		if whole, err = d.decodeSubframe(out[base:]); err != nil {
			return dst, false, err
		}
	}
	const trailer = 2
	if d.lengthPrefixed {
		if got := r.read() + trailer; got != length {
			return dst, false, invalid("a frame of %d bits that states %d", got, length)
		}
		r.Skip(trailer - 1)
	}
	more = r.Flag()
	if r.left() < 0 {
		return dst, false, invalid("a frame cut short by %d bits", -r.left())
	}
	return out[:base+samples*d.channels], more, nil
}

// readSkips reads the samples to skip at the frame's start, which are part
// of what FFmpeg gives too, and at its end, and returns those that remain.
func (d *Decoder) readSkips() (int, error) {
	r := &d.frame
	if !r.Flag() {
		return d.samplesPerFrame, nil
	}
	size := uint(bits.Len(uint(d.samplesPerFrame)))
	if r.Flag() {
		r.Skip(size)
	}
	if !r.Flag() {
		return d.samplesPerFrame, nil
	}
	skip := r.Int(size)
	if skip >= d.samplesPerFrame {
		return 0, invalid("%d of a frame's %d samples skipped", skip, d.samplesPerFrame)
	}
	return d.samplesPerFrame - skip, nil
}

// readTiling reads how the frame splits into subframes: again and again
// the length of one and which of the channels that have the fewest samples
// so far have it.
func (d *Decoder) readTiling() error {
	r := &d.frame
	tiles := d.tiles[:d.channels]
	clear(tiles)
	aligned := r.Flag() || d.maxSubframes == 1
	candidates, shortest := d.channels, 0
	last := d.samplesPerFrame - d.minSubframe
	for shortest < d.samplesPerFrame {
		var has [maxChannels]bool
		used := false
		for c := range tiles {
			if tiles[c].done == shortest {
				has[c] = aligned || candidates == 1 || shortest == last || r.Flag()
				used = used || has[c]
			}
		}
		if !used {
			return invalid("a subframe of no channel")
		}
		length := d.minSubframe
		if shortest != last {
			length *= r.Int(uint(bits.Len(uint(d.maxSubframes-1)))) + 1
		}
		shortest += length
		for c := range tiles {
			t := &tiles[c]
			switch {
			case has[c]:
				if t.count == maxSubframes || t.done+length > d.samplesPerFrame {
					return invalid("subframes of more than the %d samples of a frame", d.samplesPerFrame)
				}
				t.lengths[t.count] = length
				t.count++
				t.done += length
			case t.done < shortest:
				candidates, shortest = 1, t.done
			case t.done == shortest:
				candidates++
			}
		}
	}
	for c := range tiles {
		tiles[c].done = 0
	}
	return nil
}

// nextSubframe marks the channels that have the subframe to decode next as
// having decoded it. It returns where that starts and ends, its channels,
// and whether it is the frame's last.
func (d *Decoder) nextSubframe() (start, end int, has [maxChannels]bool, last bool) {
	tiles := d.tiles[:d.channels]
	start = d.samplesPerFrame
	for c := range tiles {
		if t := &tiles[c]; t.done < start {
			start, end = t.done, t.done+t.lengths[t.next]
		}
	}
	last = true
	for c := range tiles {
		t := &tiles[c]
		if t.done == start && t.lengths[t.next] == end-start {
			has[c] = true
			t.next++
			t.done = end
		}
		last = last && t.done == d.samplesPerFrame
	}
	return start, end, has, last
}

// decodeSubframe decodes a subframe to its place in out, a frame of
// samples, and reports whether it was the frame's last.
func (d *Decoder) decodeSubframe(out []int16) (last bool, err error) {
	r := &d.frame
	start, end, has, last := d.nextSubframe()
	seekable := r.Flag()
	if seekable {
		if err := d.pred.readParameters(r); err != nil {
			return false, err
		}
	}
	raw := r.Flag()
	if !raw && !d.pred.ready {
		return false, errUnseekable
	}
	var coded [maxChannels]bool
	if !raw {
		for c := range d.channels {
			coded[c] = r.Flag()
		}
		if d.v3RTM && r.Flag() {
			return false, unsupported("linear prediction")
		}
	}
	padding := uint(0)
	if r.Flag() {
		padding = uint(r.Read(maxPaddingBits))
	}
	switch n := end - start; {
	case padding > d.bitDepth || raw && padding == d.bitDepth:
		return false, invalid("%d low zero bits of %d", padding, d.bitDepth)
	case raw:
		d.pred.readRaw(r, n, d.bitDepth-padding)
	default:
		if err := d.pred.decode(r, n, coded[:d.channels], seekable); err != nil {
			return false, err
		}
	}
	if r.left() < 0 {
		return false, invalid("a subframe cut short by %d bits", -r.left())
	}
	for c := range d.channels {
		if has[c] {
			d.store(out[start*d.channels+c:], d.pred.residues[c][:end-start], padding)
		}
	}
	return last, nil
}

// store writes a channel's samples, padding low zero bits put back, to
// every channel-th of out, at 16 bits.
func (d *Decoder) store(out []int16, samples []int32, padding uint) {
	drop := d.bitDepth - 16
	stride, at := d.channels, 0
	const depth = 32
	for _, v := range samples {
		out[at] = int16(v << (depth - d.bitDepth + padding) >> (depth - d.bitDepth + drop))
		at += stride
	}
}
