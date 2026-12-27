// Simple IDCT and the IDCT of Windows Media Video 8
// Copyright (c) 2001 Michael Niedermayer <michaelni@gmx.at>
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
// Translated from simple_idct.c, simple_idct_template.c and wmv2dsp.c to Go
// and changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

// blockTransform is an inverse 8x8 transform.
type blockTransform struct {
	// block transforms a block in place, and flat is what it makes all of
	// a block with a DC coefficient alone.
	block func(b *[blockCoefs]int16)
	flat  func(dc int16) int32
}

func clip(v int32) uint8 {
	if uint32(v) <= 0xff {
		return uint8(v)
	}
	return uint8(^v >> 31)
}

// put fills a block with a value.
func put(dst []uint8, stride int, v int32) {
	word := clip(v)
	for y := range blockSize {
		row := dst[y*stride:][:blockSize]
		for x := range row {
			row[x] = word
		}
	}
}

// add adds a value to a block.
func add(dst []uint8, stride int, v int32) {
	if v == 0 {
		return
	}
	for y := range blockSize {
		row := dst[y*stride:][:blockSize]
		for x := range row {
			row[x] = clip(int32(row[x]) + v)
		}
	}
}

func putBlock(dst []uint8, stride int, b *[blockCoefs]int16) {
	for y := range blockSize {
		row, c := dst[y*stride:][:blockSize], b[y*blockSize:][:blockSize]
		for x := range row {
			row[x] = clip(int32(c[x]))
		}
	}
}

func addBlock(dst []uint8, stride int, b *[blockCoefs]int16) {
	for y := range blockSize {
		row, c := dst[y*stride:][:blockSize], b[y*blockSize:][:blockSize]
		for x := range row {
			row[x] = clip(int32(row[x]) + int32(c[x]))
		}
	}
}

// The coefficients of the simple IDCT, cos(i*pi/16)*sqrt(2) in units of
// 1<<14, and the fractional bits its passes drop.
const (
	simple1 = 22725
	simple2 = 21407
	simple3 = 19266
	simple4 = 16383
	simple5 = 12873
	simple6 = 8867
	simple7 = 4520

	simpleRowShift    = 11
	simpleColumnShift = 20
	simpleDCShift     = 3
	simpleColumnBias  = 1 << (simpleColumnShift - 1) / simple4
)

var simpleTransform = blockTransform{block: simpleBlock, flat: simpleFlat}

func simpleFlat(dc int16) int32 {
	return simple4 * (int32(dc<<simpleDCShift) + simpleColumnBias) >> simpleColumnShift
}

func simpleBlock(b *[blockCoefs]int16) {
	for y := 0; y < blockCoefs; y += blockSize {
		simpleRow((*[blockSize]int16)(b[y:]))
	}
	for x := range blockSize {
		simpleColumn(b, x)
	}
}

func simpleRow(b *[blockSize]int16) {
	if b[1]|b[2]|b[3]|b[4]|b[5]|b[6]|b[7] == 0 {
		if b[0] != 0 {
			dc := b[0] << simpleDCShift
			*b = [blockSize]int16{dc, dc, dc, dc, dc, dc, dc, dc}
		}
		return
	}
	c0, c1, c2, c3 := int32(b[0]), int32(b[1]), int32(b[2]), int32(b[3])
	dc := simple4*c0 + 1<<(simpleRowShift-1)
	a0, a1, a2, a3 := dc+simple2*c2, dc+simple6*c2, dc-simple6*c2, dc-simple2*c2
	b0, b1 := simple1*c1+simple3*c3, simple3*c1-simple7*c3
	b2, b3 := simple5*c1-simple1*c3, simple7*c1-simple5*c3
	if b[4]|b[5]|b[6]|b[7] != 0 {
		c4, c5, c6, c7 := int32(b[4]), int32(b[5]), int32(b[6]), int32(b[7])
		a0 += simple4*c4 + simple6*c6
		a1 += -simple4*c4 - simple2*c6
		a2 += -simple4*c4 + simple2*c6
		a3 += simple4*c4 - simple6*c6
		b0 += simple5*c5 + simple7*c7
		b1 += -simple1*c5 - simple5*c7
		b2 += simple7*c5 + simple3*c7
		b3 += simple3*c5 - simple1*c7
	}
	b[0], b[7] = int16((a0+b0)>>simpleRowShift), int16((a0-b0)>>simpleRowShift)
	b[1], b[6] = int16((a1+b1)>>simpleRowShift), int16((a1-b1)>>simpleRowShift)
	b[2], b[5] = int16((a2+b2)>>simpleRowShift), int16((a2-b2)>>simpleRowShift)
	b[3], b[4] = int16((a3+b3)>>simpleRowShift), int16((a3-b3)>>simpleRowShift)
}

func simpleColumn(b *[blockCoefs]int16, x int) {
	c := b[x:][:7*blockSize+1]
	c1, c2, c3 := int32(c[8]), int32(c[16]), int32(c[24])
	dc := simple4 * (int32(c[0]) + simpleColumnBias)
	a0, a1, a2, a3 := dc+simple2*c2, dc+simple6*c2, dc-simple6*c2, dc-simple2*c2
	b0, b1 := simple1*c1+simple3*c3, simple3*c1-simple7*c3
	b2, b3 := simple5*c1-simple1*c3, simple7*c1-simple5*c3
	if c[32]|c[40]|c[48]|c[56] != 0 {
		c4, c5, c6, c7 := int32(c[32]), int32(c[40]), int32(c[48]), int32(c[56])
		a0 += simple4*c4 + simple6*c6
		a1 += -simple4*c4 - simple2*c6
		a2 += -simple4*c4 + simple2*c6
		a3 += simple4*c4 - simple6*c6
		b0 += simple5*c5 + simple7*c7
		b1 += -simple1*c5 - simple5*c7
		b2 += simple7*c5 + simple3*c7
		b3 += simple3*c5 - simple1*c7
	}
	c[0], c[56] = int16((a0+b0)>>simpleColumnShift), int16((a0-b0)>>simpleColumnShift)
	c[8], c[48] = int16((a1+b1)>>simpleColumnShift), int16((a1-b1)>>simpleColumnShift)
	c[16], c[40] = int16((a2+b2)>>simpleColumnShift), int16((a2-b2)>>simpleColumnShift)
	c[24], c[32] = int16((a3+b3)>>simpleColumnShift), int16((a3-b3)>>simpleColumnShift)
}

// The coefficients of the 4-point IDCT: those of its columns in units of
// 1<<12 and those of its rows of 1<<15, times sqrt(2).
const (
	column4C1    = 3784
	column4C2    = 1567
	column4C3    = 2896
	column4Shift = 17

	row4C1    = 30274
	row4C2    = 12540
	row4C3    = 23170
	row4Shift = 11
)

// add8x4 adds the transform of the upper half of b to 8x4 samples.
func add8x4(dst []uint8, stride int, b *[blockCoefs]int16) {
	for y := 0; y < blockCoefs/2; y += blockSize {
		simpleRow((*[blockSize]int16)(b[y:]))
	}
	for x := range blockSize {
		a0, a1, a2, a3 := int32(b[x]), int32(b[x+8]), int32(b[x+16]), int32(b[x+24])
		c0 := (a0+a2)*column4C3 + 1<<(column4Shift-1)
		c2 := (a0-a2)*column4C3 + 1<<(column4Shift-1)
		c1, c3 := a1*column4C1+a3*column4C2, a1*column4C2-a3*column4C1
		addTo(&dst[x], (c0+c1)>>column4Shift)
		addTo(&dst[stride+x], (c2+c3)>>column4Shift)
		addTo(&dst[2*stride+x], (c2-c3)>>column4Shift)
		addTo(&dst[3*stride+x], (c0-c1)>>column4Shift)
	}
}

func addTo(sample *uint8, v int32) { *sample = clip(int32(*sample) + v) }

// add4x8 adds the transform of the left half of b to 4x8 samples.
func add4x8(dst []uint8, stride int, b *[blockCoefs]int16) {
	const width = blockSize / 2
	for y := 0; y < blockCoefs; y += blockSize {
		c := b[y:][:width]
		a0, a1, a2, a3 := int32(c[0]), int32(c[1]), int32(c[2]), int32(c[3])
		c0 := (a0+a2)*row4C3 + 1<<(row4Shift-1)
		c2 := (a0-a2)*row4C3 + 1<<(row4Shift-1)
		c1, c3 := a1*row4C1+a3*row4C2, a1*row4C2-a3*row4C1
		c[0], c[1] = int16((c0+c1)>>row4Shift), int16((c2+c3)>>row4Shift)
		c[2], c[3] = int16((c2-c3)>>row4Shift), int16((c0-c1)>>row4Shift)
	}
	for x := range width {
		simpleColumn(b, x)
		for y := range blockSize {
			addTo(&dst[y*stride+x], int32(b[y*blockSize+x]))
		}
	}
}

// The coefficients of the IDCT of version 8, cos(i*pi/16)*sqrt(2) in units
// of 1<<11, the fractional bits its passes drop, and those its columns drop
// first.
const (
	wmv1 = 2841
	wmv2 = 2676
	wmv3 = 2408
	wmv4 = 2048
	wmv5 = 1609
	wmv6 = 1108
	wmv7 = 565

	wmvRowShift    = 8
	wmvColumnShift = 14
	wmvEarlyShift  = 3
	// wmvHalfRoot is the square root of a half in units of 1<<8.
	wmvHalfRoot = 181
)

var wmv2Transform = blockTransform{block: wmv2Block, flat: wmv2Flat}

func wmv2Flat(dc int16) int32 {
	row := int32(int16((wmv4*int32(dc) + 1<<(wmvRowShift-1)) >> wmvRowShift))
	return (wmv4*row>>wmvEarlyShift + 1<<(wmvColumnShift-1)) >> wmvColumnShift
}

func wmv2Block(b *[blockCoefs]int16) {
	for y := 0; y < blockCoefs; y += blockSize {
		wmv2Row((*[blockSize]int16)(b[y:]))
	}
	for x := range blockSize {
		wmv2Column(b, x)
	}
}

func byHalfRoot(v int32) int32 { return (wmvHalfRoot*v + 1<<7) >> 8 }

func wmv2Row(b *[blockSize]int16) {
	if b[1]|b[2]|b[3]|b[4]|b[5]|b[6]|b[7] == 0 {
		if b[0] != 0 {
			dc := int16((wmv4*int32(b[0]) + 1<<(wmvRowShift-1)) >> wmvRowShift)
			*b = [blockSize]int16{dc, dc, dc, dc, dc, dc, dc, dc}
		}
		return
	}
	c0, c1, c2, c3 := int32(b[0]), int32(b[1]), int32(b[2]), int32(b[3])
	c4, c5, c6, c7 := int32(b[4]), int32(b[5]), int32(b[6]), int32(b[7])
	a1, a7 := wmv1*c1+wmv7*c7, wmv7*c1-wmv1*c7
	a5, a3 := wmv5*c5+wmv3*c3, wmv3*c5-wmv5*c3
	a2, a6 := wmv2*c2+wmv6*c6, wmv6*c2-wmv2*c6
	const half = 1 << (wmvRowShift - 1)
	a0, a4 := wmv4*c0+wmv4*c4+half, wmv4*c0-wmv4*c4+half
	s1, s2 := byHalfRoot(a1-a5+a7-a3), byHalfRoot(a1-a5-a7+a3)
	b[0], b[7] = int16((a0+a2+a1+a5)>>wmvRowShift), int16((a0+a2-a1-a5)>>wmvRowShift)
	b[1], b[6] = int16((a4+a6+s1)>>wmvRowShift), int16((a4+a6-s1)>>wmvRowShift)
	b[2], b[5] = int16((a4-a6+s2)>>wmvRowShift), int16((a4-a6-s2)>>wmvRowShift)
	b[3], b[4] = int16((a0-a2+a7+a3)>>wmvRowShift), int16((a0-a2-a7-a3)>>wmvRowShift)
}

func wmv2Column(b *[blockCoefs]int16, x int) {
	c := b[x:][:7*blockSize+1]
	c0, c1, c2, c3 := int32(c[0]), int32(c[8]), int32(c[16]), int32(c[24])
	c4, c5, c6, c7 := int32(c[32]), int32(c[40]), int32(c[48]), int32(c[56])
	const early, half = 1 << (wmvEarlyShift - 1), 1 << (wmvColumnShift - 1)
	a1, a7 := (wmv1*c1+wmv7*c7+early)>>wmvEarlyShift, (wmv7*c1-wmv1*c7+early)>>wmvEarlyShift
	a5, a3 := (wmv5*c5+wmv3*c3+early)>>wmvEarlyShift, (wmv3*c5-wmv5*c3+early)>>wmvEarlyShift
	a2, a6 := (wmv2*c2+wmv6*c6+early)>>wmvEarlyShift, (wmv6*c2-wmv2*c6+early)>>wmvEarlyShift
	a0, a4 := (wmv4*c0+wmv4*c4)>>wmvEarlyShift+half, (wmv4*c0-wmv4*c4)>>wmvEarlyShift+half
	s1, s2 := byHalfRoot(a1-a5+a7-a3), byHalfRoot(a1-a5-a7+a3)
	c[0], c[56] = int16((a0+a2+a1+a5)>>wmvColumnShift), int16((a0+a2-a1-a5)>>wmvColumnShift)
	c[8], c[48] = int16((a4+a6+s1)>>wmvColumnShift), int16((a4+a6-s1)>>wmvColumnShift)
	c[16], c[40] = int16((a4-a6+s2)>>wmvColumnShift), int16((a4-a6-s2)>>wmvColumnShift)
	c[24], c[32] = int16((a0-a2+a7+a3)>>wmvColumnShift), int16((a0-a2-a7-a3)>>wmvColumnShift)
}
