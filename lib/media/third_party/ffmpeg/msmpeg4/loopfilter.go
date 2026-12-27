// The loop filter of H.263
// Copyright (c) 2000, 2001 Fabrice Bellard
// Copyright (c) 2001 Juan J. Sierralta P
// Copyright (c) 2002-2004 Michael Niedermayer <michaelni@gmx.at>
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
// Translated from h263dsp.c and h263.c to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

// filterStrengths are how much the filter changes at most, by quantizer.
var filterStrengths = [maxQuant + 1]uint8{
	0, 1, 1, 2, 2, 3, 3, 4, 4, 4, 5, 5, 6, 6, 7, 7,
	7, 8, 8, 8, 9, 9, 9, 10, 10, 10, 11, 11, 11, 12, 12, 12,
}

// filter smooths the edges of the blocks of a picture, but for those
// between macroblocks with nothing coded. The order is FFmpeg's, a
// macroblock's edges with those of the ones above left of it that it had to
// wait for.
func (p *picture) filter() {
	strength := int(filterStrengths[p.h.quant])
	for y := range p.mbh {
		for x := range p.mbw {
			p.filterMB(x, y, strength)
		}
	}
}

func (p *picture) codedMB(x, y int) bool { return p.h.intra || !p.skips[y*p.mbw+x] }

func (p *picture) filterMB(x, y, strength int) {
	coded := p.codedMB(x, y)
	luma, cb, cr := &p.frame.planes[0], &p.frame.planes[1], &p.frame.planes[2]
	at, atC := (y*luma.stride+x)*mbSize, (y*cb.stride+x)*blockSize
	if coded {
		luma.filterAbove(at+blockSize*luma.stride, strength)
		luma.filterAbove(at+blockSize*luma.stride+blockSize, strength)
	}
	if y > 0 {
		above := p.codedMB(x, y-1)
		if coded || above {
			luma.filterAbove(at, strength)
			luma.filterAbove(at+blockSize, strength)
			cb.filterAbove(atC, strength)
			cr.filterAbove(atC, strength)
		}
		if above {
			luma.filterLeft(at-blockSize*luma.stride+blockSize, strength)
		}
		if x > 0 && (above || p.codedMB(x-1, y-1)) {
			luma.filterLeft(at-blockSize*luma.stride, strength)
			cb.filterLeft(atC-blockSize*cb.stride, strength)
			cr.filterLeft(atC-blockSize*cr.stride, strength)
		}
	}
	bottom := y+1 == p.mbh
	if coded {
		luma.filterLeft(at+blockSize, strength)
		if bottom {
			luma.filterLeft(at+blockSize*luma.stride+blockSize, strength)
		}
	}
	if x > 0 && (coded || p.codedMB(x-1, y)) {
		luma.filterLeft(at, strength)
		if bottom {
			luma.filterLeft(at+blockSize*luma.stride, strength)
			cb.filterLeft(atC, strength)
			cr.filterLeft(atC, strength)
		}
	}
}

// filterAbove smooths the edge above the block at an index, and filterLeft
// the one left of it.
func (pl *plane) filterAbove(at, strength int) { smooth(pl.pix, at, pl.stride, 1, strength) }
func (pl *plane) filterLeft(at, strength int)  { smooth(pl.pix, at, 1, pl.stride, strength) }

// smooth changes two samples each side of an edge, those across it step
// apart and those along it next apart.
func smooth(pix []uint8, at, step, next, strength int) {
	for range blockSize {
		p0, p1, p2, p3 := int(pix[at-2*step]), int(pix[at-step]), int(pix[at]), int(pix[at+step])
		d := (p0 - p3 + 4*(p2-p1)) / 8
		switch {
		case d < -2*strength || d >= 2*strength:
			d = 0
		case d < -strength:
			d = -2*strength - d
		case d >= strength:
			d = 2*strength - d
		}
		pix[at-step], pix[at] = clip(int32(p1+d)), clip(int32(p2-d))
		most := abs(d) >> 1
		d = min(max((p0-p3)/4, -most), most)
		pix[at-2*step], pix[at+step] = uint8(p0-d), uint8(p3+d)
		at += next
	}
}
