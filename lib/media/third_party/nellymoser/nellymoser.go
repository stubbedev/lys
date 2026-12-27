// NellyMoser audio decoder
// Copyright (c) 2007 a840bda5870ba11f19698ff6eb9581dfb0f95fa5,
//                    539459aeb7d425140b62a3ec7dbf6dc8e408a306, and
//                    520e17cd55896441042b14df2566a6eb610ed444
// Copyright (c) 2007 Loic Minier <lool at dooz.org>
//                    Benjamin Larsson
//
// Permission is hereby granted, free of charge, to any person obtaining a
// copy of this software and associated documentation files (the "Software"),
// to deal in the Software without restriction, including without limitation
// the rights to use, copy, modify, merge, publish, distribute, sublicense,
// and/or sell copies of the Software, and to permit persons to whom the
// Software is furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL
// THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.
//
// Translated to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: MIT

// Package nellymoser decodes Nellymoser Asao, the mono speech codec of Flash
// (FLV sound formats 4, 5 and 6), to 16-bit PCM. Its blocks are the same at
// every sample rate, which only the container knows.
package nellymoser

import (
	"errors"
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/media/internal/pcm"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

const (
	// BlockSize is the bytes of a block; a packet is one or more of them.
	BlockSize = 64
	// BlockSamples is the samples a block decodes to.
	BlockSamples = halves * halfSamples
	// Delay is how many samples later than it was coded sound comes out: a
	// block's first half overlaps the last of the block before, which is
	// also all that a block takes from it.
	Delay = halfSamples

	halves      = 2
	halfSamples = 128
	// coefficients is how many of a half's coefficients are coded, those
	// above them being zero.
	coefficients = 124
	bands        = len(bandSizes)

	headerBits = 116
	detailBits = 198
	firstBits  = 6
	deltaBits  = 5

	// powerScale is the scale of a block's powers, 11 bits an octave.
	powerScale = 2048
	fullScale  = 32768
	amplitude  = 1.0 / (fullScale * 8)
)

// ErrInvalid is a packet that is no run of whole blocks.
var ErrInvalid = errors.New("malformed Nellymoser packet")

// Decoder decodes the packets of one stream, in order. It belongs to one
// goroutine.
type Decoder struct {
	transform *transform
	// negate picks the sign of a coefficient that is coded as its power
	// alone.
	negate func() bool
	// overlap is what the half before leaves for the next.
	overlap [halfSamples / 2]float32
}

// NewDecoder makes a decoder.
func NewDecoder() *Decoder {
	n := noise(1)
	return newDecoder(n.negate)
}

func newDecoder(negate func() bool) *Decoder {
	return &Decoder{transform: sharedTransform(), negate: negate}
}

// Reset prepares the decoder for a packet that does not follow the last.
func (d *Decoder) Reset() { d.overlap = [halfSamples / 2]float32{} }

// Decode appends the samples of packet to dst. A block always decodes, so a
// packet fails by its length alone, and adds nothing if it does.
func (d *Decoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	if len(packet) == 0 || len(packet)%BlockSize != 0 {
		return dst, fmt.Errorf("nellymoser: %w: %d bytes, in blocks of %d", ErrInvalid, len(packet), BlockSize)
	}
	for ; len(packet) > 0; packet = packet[BlockSize:] {
		dst = d.decodeBlock(dst, (*[BlockSize]byte)(packet))
	}
	return dst, nil
}

func (d *Decoder) decodeBlock(dst []int16, block *[BlockSize]byte) []int16 {
	powers := readPowers(block)
	widths := allocate(&powers)
	var scales [coefficients]float32
	at := 0
	for _, n := range bandSizes {
		scale := float32(gomath.Exp2(float64(powers[at])/powerScale) * amplitude)
		for range n {
			scales[at] = scale
			at++
		}
	}
	for half := range halves {
		var spectrum [halfSamples]float32
		r := bitReader{block: block, at: headerBits + half*detailBits}
		for i, width := range widths {
			if width > 0 {
				spectrum[i] = dequantized[1<<width-1+r.read(width)] * scales[i]
				continue
			}
			spectrum[i] = scales[i] * (math.Sqrt2 / 2)
			if d.negate() {
				spectrum[i] = -spectrum[i]
			}
		}
		var samples [halfSamples]float32
		d.transform.synthesize(&samples, &spectrum, &d.overlap)
		for _, v := range samples {
			dst = append(dst, pcm.FullScale(v))
		}
	}
	return dst
}

// readPowers is the power of each coefficient, one for a band, as the
// block's header has them: the first band's and the steps between them.
func readPowers(block *[BlockSize]byte) (powers [coefficients]int32) {
	r := bitReader{block: block}
	at, power := 0, int32(0)
	for band, n := range bandSizes {
		if band == 0 {
			power = firstPowers[r.read(firstBits)]
		} else {
			power += powerDeltas[r.read(deltaBits)]
		}
		for range n {
			powers[at] = power
			at++
		}
	}
	return powers
}

// bitReader reads a block from bit at on, the lowest of a byte first.
type bitReader struct {
	block *[BlockSize]byte
	at    int
}

// read is the next n bits, up to 8.
func (r *bitReader) read(n int) int {
	i := r.at / 8
	v := int(r.block[i])
	if i+1 < len(r.block) {
		v |= int(r.block[i+1]) << 8
	}
	v = v >> (r.at % 8) & (1<<n - 1)
	r.at += n
	return v
}

// noise is the state of a xorshift generator, never zero.
type noise uint32

func (n *noise) negate() bool {
	*n ^= *n << 13
	*n ^= *n >> 17
	*n ^= *n << 5
	return *n&1 != 0
}
