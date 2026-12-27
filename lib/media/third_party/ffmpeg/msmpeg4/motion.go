// Motion vectors and half-sample motion compensation
// Copyright (c) 2000, 2001 Fabrice Bellard
// Copyright (c) 2001 Juan J. Sierralta P
// Copyright (c) 2002-2004 Michael Niedermayer <michaelni@gmx.at>
// Copyright (c) 2002-2012 Michael Niedermayer
// Copyright (c) 2012 Ronald S. Bultje
// Copyright (c) 2002 The FFmpeg Project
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
// Translated from h263.c, msmpeg4dec.c, wmv2dec.c, mpegvideo_motion.c,
// hpeldsp.c, hpel_template.c and videodsp_template.c to Go and changed for
// lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import "encoding/binary"

// vector is a motion vector in half samples of luma.
type vector struct{ x, y int }

// vectorRange is what a vector stays under either way.
const vectorRange = 64

func wrapped(v int) int {
	switch {
	case v <= -vectorRange:
		return v + vectorRange
	case v >= vectorRange:
		return v - vectorRange
	}
	return v
}

func median(a, b, c int) int { return max(min(a, b), min(max(a, b), c)) }

// predictVector is the vector the one of macroblock x is a difference from.
func (p *picture) predictVector(x int) vector {
	left := p.rowVectors[x]
	if p.firstRow {
		return left
	}
	above, next := p.aboveVectors[x+1], p.aboveVectors[x+2]
	return vector{median(left.x, above.x, next.x), median(left.y, above.y, next.y)}
}

// predictWMV2Vector is predictVector for version 8, where a picture may
// choose between neighbours that differ.
func (p *picture) predictWMV2Vector(x int) vector {
	const far = 8
	if w := &p.h.wmv2; x > 0 && !p.firstRow && !w.mspel && w.config.choosesMotion {
		left, above := p.rowVectors[x], p.aboveVectors[x+1]
		if max(abs(left.x-above.x), abs(left.y-above.y)) >= far {
			if p.r.Flag() {
				return above
			}
			return left
		}
	}
	return p.predictVector(x)
}

// readMotion reads a vector as its difference from pred.
func (p *picture) readMotion(pred vector) (vector, error) {
	const (
		escape        = 0
		componentBits = 6
		bias          = 1 << (componentBits - 1)
	)
	r := &p.r
	symbol := p.t.motion[p.h.motion].read(r)
	var v vector
	switch symbol {
	case noCode:
		return v, invalid("a motion vector that is no code")
	case escape:
		v = vector{r.Int(componentBits), r.Int(componentBits)}
	default:
		v = vector{symbol >> 8, symbol & 0xff}
	}
	return vector{wrapped(v.x + pred.x - bias), wrapped(v.y + pred.y - bias)}, nil
}

// readOldMotion reads a component of a vector of versions 1 and 2.
func (p *picture) readOldMotion(pred int) (int, error) {
	v := p.t.h263Motion.read(&p.r)
	if v <= 0 {
		if v == noCode {
			return 0, invalid("a motion vector that is no code")
		}
		return pred, nil
	}
	if p.r.Flag() {
		v = -v
	}
	return wrapped(v + pred), nil
}

// edgeSize is the most samples either way a prediction reads.
const edgeSize = mbSize + 3

// window is the w x h samples of a plane at (x, y), those outside of it the
// nearest inside, with their stride.
func (pl *plane) window(edge *[edgeSize * edgeSize]uint8, x, y, w, h int) ([]uint8, int) {
	if x >= 0 && y >= 0 && x+w <= pl.w && y+h <= pl.h {
		return pl.pix[y*pl.stride+x:], pl.stride
	}
	for i := range h {
		src := pl.pix[min(max(y+i, 0), pl.h-1)*pl.stride:][:pl.w]
		dst := edge[i*edgeSize:][:w]
		for k := range dst {
			dst[k] = src[min(max(x+k, 0), pl.w-1)]
		}
	}
	return edge[:], edgeSize
}

// The halves of a sample a prediction is off by, as flags.
const (
	halfRight = 1 << iota
	halfDown
)

// halvesOf are the halves in the last bit of a vector.
func halvesOf(v vector) int { return v.y&1*halfDown | v.x&1 }

// compensate predicts macroblock (x, y) from the reference.
func (p *picture) compensate(x, y int, v vector) {
	luma := vector{x*mbSize + v.x>>1, y*mbSize + v.y>>1}
	p.interpolate(0, x, y, luma, halvesOf(v))
	p.compensateChroma(x, y, vector{luma.x >> 1, luma.y >> 1}, v)
}

func (p *picture) compensateChroma(x, y int, at, v vector) {
	halves := 0
	if v.x&3 != 0 {
		halves |= halfRight
	}
	if v.y&3 != 0 {
		halves |= halfDown
	}
	p.interpolate(1, x, y, at, halves)
	p.interpolate(2, x, y, at, halves)
}

// interpolate predicts a component of macroblock (x, y) from what the
// reference has at a place and halves of a sample off it.
func (p *picture) interpolate(component, x, y int, at vector, halves int) {
	dst, ref := &p.frame.planes[component], &p.ref.planes[component]
	size := componentSize(component)
	src, stride := ref.window(&p.edge, at.x, at.y, size+halves&halfRight, size+halves/halfDown)
	d := dst.pix[y*size*dst.stride+x*size:]
	for i := 0; i < size; i += blockSize {
		predict(d[i:], dst.stride, src[i:], stride, size, halves, p.h.truncates)
	}
}

// Masks of what shifts leave of 8 samples in a word.
const (
	each1  = 0x0101010101010101
	halved = 0x7f * each1
	low2   = 0x03 * each1
	high6  = 0x3f * each1
	low4   = 0x0f * each1
)

// predict makes h rows of 8 samples from those of src and their neighbours
// by the halves, in words of 8.
func predict(dst []uint8, dstStride int, src []uint8, srcStride, h, halves int, truncate bool) {
	words := binary.LittleEndian
	next := srcStride
	switch halves {
	case 0:
		for y := range h {
			words.PutUint64(dst[y*dstStride:], words.Uint64(src[y*srcStride:]))
		}
		return
	case halfRight | halfDown:
		predictFour(dst, dstStride, src, srcStride, h, truncate)
		return
	case halfRight:
		next = 1
	}
	if !truncate {
		average(dst, dstStride, src, srcStride, src[next:], srcStride, h)
		return
	}
	for y := range h {
		s := src[y*srcStride:]
		a, b := words.Uint64(s), words.Uint64(s[next:])
		words.PutUint64(dst[y*dstStride:], a&b+(a^b)>>1&halved)
	}
}

// average makes h rows of 8 samples, each the mean of one of a and of b.
func average(dst []uint8, dstStride int, a []uint8, strideA int, b []uint8, strideB, h int) {
	words := binary.LittleEndian
	for y := range h {
		v, w := words.Uint64(a[y*strideA:]), words.Uint64(b[y*strideB:])
		words.PutUint64(dst[y*dstStride:], v|w-(v^w)>>1&halved)
	}
}

// predictFour is predict for the mean of four samples.
func predictFour(dst []uint8, dstStride int, src []uint8, srcStride, h int, truncate bool) {
	words := binary.LittleEndian
	bias := uint64(2 * each1)
	if truncate {
		bias = each1
	}
	pair := func(y int) (low, high uint64) {
		s := src[y*srcStride:]
		a, b := words.Uint64(s), words.Uint64(s[1:])
		return a&low2 + b&low2, a>>2&high6 + b>>2&high6
	}
	low, high := pair(0)
	for y := range h {
		nextLow, nextHigh := pair(y + 1)
		words.PutUint64(dst[y*dstStride:], high+nextHigh+(low+nextLow+bias)>>2&low4)
		low, high = nextLow, nextHigh
	}
}

// compensateMspel is compensate where version 8 interpolates luma with four
// taps, and quarters of a sample are among the places a vector points to
// where shifted is set.
func (p *picture) compensateMspel(x, y int, v vector, shifted bool) {
	at := vector{
		min(max(x*mbSize+v.x>>1, -mbSize), p.width),
		min(max(y*mbSize+v.y>>1, -mbSize), p.height),
	}
	halves, right := halvesOf(v), 0
	if shifted {
		right = 1
	}
	if at.x <= -mbSize || at.x >= p.width {
		halves, right = halves&^halfRight, 0
	}
	if at.y <= -mbSize || at.y >= p.height {
		halves &^= halfDown
	}
	dst := &p.frame.planes[0]
	src, stride := p.ref.planes[0].window(&p.edge, at.x-1, at.y-1, edgeSize, edgeSize)
	d := dst.pix[(y*dst.stride+x)*mbSize:]
	for i := range lumaBlocks {
		bx, by := i&1*blockSize, i>>1*blockSize
		mspel(d[by*dst.stride+bx:], dst.stride, src[by*stride+bx:], stride, halves, right)
	}
	const size = mbSize / 2
	chroma := vector{min(max(x*size+v.x>>2, -size), p.width/2), min(max(y*size+v.y>>2, -size), p.height/2)}
	if chroma.x == p.width/2 {
		v.x = 0
	}
	if chroma.y == p.height/2 {
		v.y = 0
	}
	p.compensateChroma(x, y, chroma, v)
}

// mspel makes a block from the samples of src, which starts one left and
// above of the block's place. With right set a sample is halfway between
// its place by the halves and the whole one that is left or right of it.
func mspel(dst []uint8, dstStride int, src []uint8, stride, halves, right int) {
	const (
		rowsAcross = blockSize + 3
		size       = blockSize
	)
	var across [rowsAcross * size]uint8
	var other [size * size]uint8
	whole := src[stride+1:]
	switch {
	case halves == 0 && right == 0:
		predict(dst, dstStride, whole, stride, size, 0, false)
	case halves == 0:
		fourTap(other[:], size, src[stride:], stride, 1, size)
		average(dst, dstStride, whole, stride, other[:], size, size)
	case halves == halfRight:
		fourTap(dst, dstStride, src[stride:], stride, 1, size)
		if right != 0 {
			average(dst, dstStride, whole[1:], stride, dst, dstStride, size)
		}
	case halves == halfDown && right == 0:
		fourTap(dst, dstStride, src[1:], stride, stride, size)
	default:
		fourTap(across[:], size, src, stride, 1, rowsAcross)
		fourTap(dst, dstStride, across[:], size, size, size)
		if right == 0 && halves&halfRight != 0 {
			return
		}
		column := src[1:]
		if halves&halfRight != 0 {
			column = src[2:]
		}
		fourTap(other[:], size, column, stride, stride, size)
		average(dst, dstStride, other[:], size, dst, dstStride, size)
	}
}

// fourTap makes h rows of 8 samples, each halfway between two of src that
// are step apart. It starts one step before the first.
func fourTap(dst []uint8, dstStride int, src []uint8, srcStride, step, h int) {
	for y := range h {
		d := dst[y*dstStride:][:blockSize]
		a := src[y*srcStride:][:blockSize]
		b, c, e := src[y*srcStride+step:][:blockSize], src[y*srcStride+2*step:][:blockSize], src[y*srcStride+3*step:][:blockSize]
		for x := range d {
			d[x] = clip((9*(int32(b[x])+int32(c[x])) - int32(a[x]) - int32(e[x]) + 8) >> 4)
		}
	}
}
