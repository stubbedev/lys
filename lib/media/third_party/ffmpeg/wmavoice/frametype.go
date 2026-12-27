// Windows Media Audio Voice decoder.
// Copyright (c) 2009 Ronald S. Bultje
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

import "github.com/stubbedev/lys/lib/media/internal/msb"

// excitationKind is what a frame's excitation is made of.
type excitationKind uint8

const (
	// excitationSilence is noise of one low gain for the frame,
	// excitationNoise of one for each block.
	excitationSilence excitationKind = iota
	excitationNoise
	// excitationWindow is a pitch earlier's signal and pulses in windows
	// a pitch apart, excitationPulses that and pulses on five tracks.
	excitationWindow
	excitationPulses
)

// frameType is how a frame is coded: in blocks, whose pitch glides over
// the frame or is each one's own.
type frameType struct {
	blocks     int
	glides     bool
	excitation excitationKind
	// pairs is how many of the five tracks have two pulses.
	pairs int
}

func (t frameType) pitched() bool { return t.excitation >= excitationWindow }

const frameTypes = 17

var frameTypeList = [frameTypes]frameType{
	{1, false, excitationSilence, 0},
	{2, false, excitationNoise, 0},
	{2, true, excitationWindow, 0},
	{2, true, excitationPulses, 2},
	{2, true, excitationPulses, 5},
	{4, true, excitationPulses, 0},
	{4, true, excitationPulses, 2},
	{4, true, excitationPulses, 5},
	{2, false, excitationPulses, 0},
	{2, false, excitationPulses, 2},
	{2, false, excitationPulses, 5},
	{4, false, excitationPulses, 0},
	{4, false, excitationPulses, 2},
	{4, false, excitationPulses, 5},
	{8, false, excitationPulses, 0},
	{8, false, excitationPulses, 2},
	{8, false, excitationPulses, 5},
}

const (
	// typesPerLength is how many codes each length has but the last,
	// which has one more, and typeLengths how many lengths there are.
	typesPerLength = 3
	typeLengths    = 7
	noType         = -1
)

// typeCodes are the frame types of the codes, two bits longer each time.
type typeCodes [typesPerLength*typeLengths + 4]int8

// readTypeCodes reads for each frame type the length of its code.
func readTypeCodes(b []byte) (typeCodes, error) {
	var codes typeCodes
	for i := range codes {
		codes[i] = noType
	}
	var r msb.Reader
	r.Reset(b)
	var used [typeLengths + 1]int
	for kind := range frameTypes {
		length := r.Int(3)
		if used[length] > typesPerLength {
			return codes, invalid("more than %d frame types with codes of %d bits", typesPerLength+1, 2*(length+1))
		}
		codes[length*typesPerLength+used[length]] = int8(kind)
		used[length]++
	}
	return codes, nil
}

// read reads a frame's type; it returns false for a code of none.
func (c *typeCodes) read(r *msb.Reader) (frameType, bool) {
	const longer = 3
	at := 0
	for range typeLengths - 1 {
		pair := r.Int(2)
		if pair != longer {
			at += pair
			return c.kind(at)
		}
		at += typesPerLength
	}
	return c.kind(at + r.Int(2))
}

func (c *typeCodes) kind(code int) (frameType, bool) {
	kind := c[code]
	if kind == noType {
		return frameType{}, false
	}
	return frameTypeList[kind], true
}

// pitchCoding is how the pitch, in samples, is coded at a sample rate:
// from min up to max, exclusive. A block's own is coded in quarters,
// halves and wholes of a sample as it grows.
type pitchCoding struct {
	min, max  int
	frameSize uint

	// halves and wholes are the pitches those start at.
	halves, wholes int
	blockSize      uint
	blockRange     int
	// deltaRange is the most a block's code goes below that of the block
	// before, deltaSize the bits of the difference.
	deltaRange int
	deltaSize  uint
}

func newPitchCoding(sampleRate int) (pitchCoding, error) {
	c := pitchCoding{
		min: (sampleRate<<8/400 + 50) >> 8,
		max: (sampleRate<<8*37/2000 + 50) >> 8,
	}
	span := c.max - c.min
	if span <= 0 {
		return c, invalid("a sample rate of %d", sampleRate)
	}
	if c.min < 1 || c.max+historyMargin > maxHistory {
		return c, unsupported("a sample rate of %d", sampleRate)
	}
	c.halves, c.wholes = span*25>>6, span*44>>6
	c.deltaRange = span >> 3 &^ 0xf
	if c.deltaRange <= 0 {
		return c, invalid("a sample rate of %d", sampleRate)
	}
	c.frameSize = ceilLog2(span)
	c.deltaSize = 1 + ceilLog2(c.deltaRange)
	c.blockRange = c.wholes + c.max + 2*(c.halves-2*c.min)
	c.blockSize = ceilLog2(c.blockRange)
	return c, nil
}

func (c *pitchCoding) readFrame(r *msb.Reader) int {
	return min(c.min+r.Int(c.frameSize), c.max-1)
}

// readBlock reads the pitch of a block, in quarters of a sample. base is
// what it returned for the block before for the next to count from.
func (c *pitchCoding) readBlock(r *msb.Reader, block, base int) (next, quarters int) {
	code := 0
	if block == 0 {
		code = r.Int(c.blockSize)
	} else {
		code = base - c.deltaRange + r.Int(c.deltaSize)
	}
	next = min(max(code, c.deltaRange), c.blockRange-c.deltaRange)

	quarter, half := (c.halves-c.min)<<2, (c.wholes-c.halves)<<1
	switch {
	case code < quarter:
		quarters = c.min<<2 + code
	case code < quarter+half:
		quarters = c.halves<<2 + (code-quarter)<<1
	default:
		quarters = min(c.wholes+code-quarter-half, c.max-1) << 2
	}
	return next, quarters
}
