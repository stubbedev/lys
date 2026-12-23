// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package png

import "image/color"

// MaxShift is the largest scale-down DecodeScaled takes, 1/256: the
// 16-bit samples of a block that large still sum in 32 bits.
const MaxShift = 8

// scaledSide is the length of a side scaled down by 1<<shift.
func scaledSide(side int, shift uint) int { return (side-1)>>shift + 1 }

// scaler averages rows of width pixels into rows scaled down by
// 1<<shift: sums holds, for each scaled pixel, the sum of its channels
// so far, 16 bits deep and premultiplied by alpha.
type scaler struct {
	shift   uint
	width   int
	pixels  pixels
	palette [][4]uint32
	sums    []uint32
	rows    int
}

// premultiplied is a palette's colors as add sums them.
func premultiplied(p color.Palette) [][4]uint32 {
	p = p[:cap(p)]
	out := make([][4]uint32, len(p))
	for i, c := range p {
		out[i][0], out[i][1], out[i][2], out[i][3] = c.RGBA()
	}
	return out
}

// add adds a row of pixels to the sums.
func (s *scaler) add(line []byte) {
	s.rows++
	switch s.pixels {
	case gray:
		for x, y := range line {
			s.sums[x>>s.shift] += uint32(y) * 0x101
		}
	case gray16:
		for x := range s.width {
			s.sums[x>>s.shift] += be16(line[2*x:])
		}
	case paletted:
		for x, index := range line {
			c := &s.palette[index]
			s.sum(x, c[0], c[1], c[2], c[3])
		}
	case rgba:
		for x := range s.width {
			p := line[4*x:][:4]
			s.sum(x, uint32(p[0])*0x101, uint32(p[1])*0x101, uint32(p[2])*0x101, 0xffff)
		}
	case nrgba:
		for x := range s.width {
			p := line[4*x:][:4]
			s.sumStraight(x, uint32(p[0])*0x101, uint32(p[1])*0x101, uint32(p[2])*0x101, uint32(p[3])*0x101)
		}
	case rgba64, nrgba64:
		for x := range s.width {
			p := line[8*x:][:8]
			s.sumStraight(x, be16(p), be16(p[2:]), be16(p[4:]), be16(p[6:]))
		}
	}
}

func be16(b []byte) uint32 { return uint32(b[0])<<8 | uint32(b[1]) }

// sumStraight adds pixel x, its color not yet premultiplied by alpha.
func (s *scaler) sumStraight(x int, r, g, b, a uint32) {
	if a != 0xffff {
		r, g, b = r*a/0xffff, g*a/0xffff, b*a/0xffff
	}
	s.sum(x, r, g, b, a)
}

func (s *scaler) sum(x int, r, g, b, a uint32) {
	sum := s.sums[x>>s.shift*4:][:4]
	sum[0] += r
	sum[1] += g
	sum[2] += b
	sum[3] += a
}

// flush stores the means of the rows added since the last flush, 8 bits
// deep and rounded half up, as a row of the scaled image.
func (s *scaler) flush(dst []byte) {
	channels := s.pixels.scaled().bytes()
	for x := range len(dst) / channels {
		columns := min(1<<s.shift, s.width-x<<s.shift)
		whole := uint64(columns) * uint64(s.rows) * 0x101
		for c := range channels {
			dst[x*channels+c] = uint8((uint64(s.sums[x*channels+c]) + whole/2) / whole)
		}
	}
	clear(s.sums)
	s.rows = 0
}
