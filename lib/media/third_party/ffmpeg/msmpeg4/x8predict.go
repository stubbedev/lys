// IntraX8 frame subdecoder image manipulation routines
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
// Translated from intrax8dsp.c and intrax8.c to Go and changed for lys in
// 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import "encoding/binary"

// The samples around a block, one after the other: the second column left
// of it and the first, both from the bottom up, the one above that, the row
// above on to the right, and the row above that.
const (
	aroundLeft2  = 0
	aroundLeft   = aroundLeft2 + blockSize
	aroundCorner = aroundLeft + blockSize
	aroundTop    = aroundCorner + 1
	aroundRight  = aroundTop + blockSize
	aroundTop2   = aroundRight + blockSize
	x8Around     = aroundTop2 + blockSize
)

// surround collects the samples around the block at an index of a plane,
// making up those the picture has none of, and returns how far they spread.
// Where that is not much for a quantizer the block is predicted without a
// direction, and where they are all but the same, flat.
func (p *x8Picture) surround(pl *plane, at, quant int) int {
	const (
		middle = 0x80
		// even is the least spread that is not flat, and share a nineteenth
		// in units of 1<<17, one for each sample of the sum.
		even    = 3
		share   = 6899
		samples = 19
	)
	a := &p.around
	spread, sum := 0, middle*samples
	if p.edges&(edgeLeft|edgeTop) == edgeLeft|edgeTop {
		fill(a[:], middle)
	} else {
		spread, sum = p.collect(pl, at)
	}
	if p.flat = spread < even; p.flat {
		p.flatDC = (sum + samples/2) * share >> 17
	}
	if spread < max(quant, even) {
		p.orientation = 0
	}
	return spread
}

func fill(dst []uint8, v uint8) {
	for i := range dst {
		dst[i] = v
	}
}

func (p *x8Picture) collect(pl *plane, at int) (spread, sum int) {
	a := &p.around
	low, high := uint8(0xff), uint8(0)
	count := func(v uint8) {
		low, high = min(low, v), max(high, v)
		sum += int(v)
	}
	if p.edges&edgeLeft == 0 {
		for i := range blockSize {
			s := pl.pix[at+i*pl.stride-2:][:2]
			a[aroundLeft-1-i], a[aroundCorner-1-i] = s[0], s[1]
			count(s[1])
		}
	}
	if p.edges&edgeTop == 0 {
		top := pl.pix[at-pl.stride:]
		copy(a[aroundTop:aroundRight], top)
		for _, v := range a[aroundTop:aroundRight] {
			count(v)
		}
		if p.edges&edgeRight != 0 {
			fill(a[aroundRight:aroundTop2], a[aroundRight-1])
		} else {
			copy(a[aroundRight:aroundTop2], top[blockSize:])
		}
		copy(a[aroundTop2:], pl.pix[at-2*pl.stride:])
	}
	if p.edges&(edgeLeft|edgeTop) == 0 {
		a[aroundCorner] = pl.pix[at-pl.stride-1]
		sum += int(a[aroundCorner])
	} else {
		mean := (sum + blockSize/2) / blockSize
		if p.edges&edgeLeft != 0 {
			fill(a[:aroundTop], uint8(mean))
		} else {
			fill(a[aroundCorner:], uint8(mean))
		}
		sum += mean * (blockSize + 1)
	}
	return int(high - low), sum + int(a[aroundRight]) + int(a[aroundRight+1])
}

// x8Predictions make a block of the samples around it, by orientation.
var x8Predictions = [12]func(a *[x8Around]uint8, dst []uint8, stride int){
	predictSmooth, predictSteepRight, predictRight, predictSlightRight,
	predictAbove, predictSlightLeft, predictLeft, predictSteepLeft,
	predictAcross, predictUp, blendRight, blendDown,
}

// smoothWeights are those of the row above and of the column left of a
// block for its samples in predictSmooth, in units of 1<<16.
var smoothWeights = [blockSize][blockSize][2]uint16{
	{{640, 640}, {669, 480}, {708, 354}, {748, 257}, {792, 198}, {760, 143}, {808, 101}, {772, 72}},
	{{480, 669}, {537, 537}, {598, 416}, {661, 316}, {719, 250}, {707, 185}, {768, 134}, {745, 97}},
	{{354, 708}, {416, 598}, {488, 488}, {564, 388}, {634, 317}, {642, 241}, {716, 179}, {706, 132}},
	{{257, 748}, {316, 661}, {388, 564}, {469, 469}, {543, 395}, {571, 311}, {655, 238}, {660, 180}},
	{{198, 792}, {250, 719}, {317, 634}, {395, 543}, {469, 469}, {507, 380}, {597, 299}, {616, 231}},
	{{161, 855}, {206, 788}, {266, 710}, {340, 623}, {411, 548}, {455, 455}, {548, 366}, {576, 288}},
	{{122, 972}, {159, 914}, {211, 842}, {276, 758}, {341, 682}, {389, 584}, {483, 483}, {520, 390}},
	{{110, 1172}, {144, 1107}, {193, 1028}, {254, 932}, {317, 846}, {366, 731}, {458, 611}, {499, 499}},
}

// spreadSide sums the samples of a side for each of 8 places along it, each
// sample halved by every second step away, and weighted by the square root
// of a half where the steps are odd. Those past the eighth reach only the
// last places.
func spreadSide(side *[12]uint8) [blockSize]uint32 {
	const halfRoot = 181
	var sums [2][blockSize]uint32
	for i, v := range side {
		first := 0
		switch {
		case i >= 10:
			first = 7
		case i >= blockSize:
			first = 5
		}
		for at := first; at < blockSize; at++ {
			away := abs(i - at)
			sums[away&1][at] += uint32(v) << 4 >> (away >> 1)
		}
	}
	for at := range sums[0] {
		sums[0][at] += (sums[1][at]*halfRoot + 1<<7) >> 8
	}
	return sums[0]
}

func predictSmooth(a *[x8Around]uint8, dst []uint8, stride int) {
	var left [12]uint8
	for i := range blockSize {
		left[i] = a[aroundCorner-1-i]
	}
	above, beside := spreadSide((*[12]uint8)(a[aroundTop:])), spreadSide(&left)
	for y := range blockSize {
		row := dst[y*stride:][:blockSize]
		for x := range row {
			w := &smoothWeights[y][x]
			row[x] = uint8((above[x]*uint32(w[0]) + beside[y]*uint32(w[1]) + 1<<15) >> 16)
		}
	}
}

func copyBlockRow(dst []uint8, src []uint8) {
	binary.LittleEndian.PutUint64(dst, binary.LittleEndian.Uint64(src))
}

func predictSteepRight(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		row := dst[y*stride:][:blockSize]
		for x := range row {
			row[x] = a[aroundTop+min(2*y+x+2, 2*blockSize-1)]
		}
	}
}

func predictRight(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		copyBlockRow(dst[y*stride:], a[aroundTop+1+y:])
	}
}

func predictSlightRight(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		copyBlockRow(dst[y*stride:], a[aroundTop+(y+1)>>1:])
	}
}

func predictAbove(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		average(dst[y*stride:], stride, a[aroundTop:], 0, a[aroundTop2:], 0, 1)
	}
}

func predictSlightLeft(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		row := dst[y*stride:][:blockSize]
		for x := range row {
			if 2*x < y {
				row[x] = a[aroundTop+2*x-y]
			} else {
				row[x] = a[aroundTop+x-(y+1)>>1]
			}
		}
	}
}

func predictLeft(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		copyBlockRow(dst[y*stride:], a[aroundCorner-y:])
	}
}

func predictSteepLeft(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		row := dst[y*stride:][:blockSize]
		for x := range row {
			if at := aroundCorner + x - 2*y; x > 2*y {
				row[x] = uint8((int(a[at-1]) + int(a[at]) + 1) >> 1)
			} else {
				row[x] = a[aroundCorner-y+x>>1]
			}
		}
	}
}

func predictAcross(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		v := (int(a[aroundLeft-1-y]) + int(a[aroundCorner-1-y]) + 1) >> 1
		fill(dst[y*stride:][:blockSize], uint8(v))
	}
}

func predictUp(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		row := dst[y*stride:][:blockSize]
		for x := range row {
			row[x] = a[aroundCorner-2-min(x+y, 6)]
		}
	}
}

// blend is the mean of two samples, b weighted by an eighth for each part.
func blend(a, b uint8, part int) uint8 {
	return uint8((int(a)*(blockSize-part) + int(b)*part + blockSize/2) >> 3)
}

func blendRight(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		row := dst[y*stride:][:blockSize]
		for x := range row {
			row[x] = blend(a[aroundCorner-1-y], a[aroundTop+x], x)
		}
	}
}

func blendDown(a *[x8Around]uint8, dst []uint8, stride int) {
	for y := range blockSize {
		row := dst[y*stride:][:blockSize]
		for x := range row {
			row[x] = blend(a[aroundTop+x], a[aroundCorner-1-y], y)
		}
	}
}

// x8Smooth smooths 8 samples along an edge, those across it step apart and
// those along it next apart.
func x8Smooth(pix []uint8, at, step, next, quant int) {
	for range blockSize {
		var p [10]int
		for i := range p {
			p[i] = int(pix[at+(i-5)*step])
		}
		if x8Even(&p, quant) {
			pix[at-2*step] = uint8((4*p[2] + 3*p[3] + p[7] + 4) >> 3)
			pix[at-step] = uint8((3*p[2] + 3*p[4] + 2*p[7] + 4) >> 3)
			pix[at] = uint8((2*p[2] + 3*p[5] + 3*p[7] + 4) >> 3)
			pix[at+step] = uint8((p[2] + 3*p[6] + 4*p[7] + 4) >> 3)
		} else if d := x8Step(&p, quant); d != 0 {
			pix[at-step] = uint8(p[4] - d)
			pix[at] = uint8(p[5] + d)
		}
		at += next
	}
}

// x8Even reports whether the samples across an edge change so little that
// it is smoothed over two of them each side.
func x8Even(p *[10]int, quant int) bool {
	const enough = 6
	limit := (quant + 10) >> 3
	near := 0
	for i := range len(p) - 1 {
		if abs(p[i]-p[i+1]) <= limit {
			near++
		}
	}
	if near < enough {
		return false
	}
	low, high := p[1], p[1]
	for _, v := range p[2:9] {
		low, high = min(low, v), max(high, v)
	}
	return high-low < 2*quant
}

// x8Step is how much nearer the two samples at an edge get where the step
// between them stands out from the ones beside it.
func x8Step(p *[10]int, quant int) int {
	bend := func(i int) int { return (2*p[i] - 5*p[i+1] + 5*p[i+2] - 2*p[i+3] + 4) >> 3 }
	here := bend(3)
	if abs(here) >= quant {
		return 0
	}
	more := abs(here) - min(abs(bend(1)), abs(bend(5)))
	step := p[4] - p[5]
	if more <= 0 || (step^here) >= 0 {
		return 0
	}
	d := min(5*more>>3, abs(step)>>1)
	if step < 0 {
		return -d
	}
	return d
}
