// MSMPEG4 backend for encoder and decoder
// Copyright (c) 2000, 2001 Fabrice Bellard
// Copyright (c) 2002-2013 Michael Niedermayer <michaelni@gmx.at>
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
// Translated from msmpeg4dec.c, msmpeg4.c, mpeg4videodec.c and
// mpegvideo_unquantize.c to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import "github.com/stubbedev/lys/lib/media/internal/msmpeg4head"

const (
	// dcStart is the DC coefficient, scaled, of a block there is none of.
	dcStart = 1024
	// dcEscape is the DC difference that stands for one stated in full.
	dcEscape = 119
	// dcRange is the most a DC coefficient is in units of its scale.
	dcRange = 256
	lineACs = blockSize
)

// intraMB is what the macroblocks beside and below an intra one are
// predicted from. Those of any other are as of noMB.
type intraMB struct {
	intra bool
	coded [lumaBlocks]uint8
	dc    [mbBlocks]int16
	// left and top are the first column and row of each block's
	// coefficients.
	left, top [mbBlocks][lineACs]int16
}

var noMB = intraMB{dc: [mbBlocks]int16{dcStart, dcStart, dcStart, dcStart, dcStart, dcStart}}

func (m *intraMB) predictor() *intraMB {
	if m.intra {
		return m
	}
	return &noMB
}

// predictPattern is the pattern of an intra macroblock whose code differs
// from that of its neighbours.
func (p *picture) predictPattern(x, pattern int) int {
	left, above, corner := &p.row[x].coded, &p.above[x+1].coded, &p.above[x].coded
	if !p.row[x].intra {
		left = &noMB.coded
	}
	if !p.above[x+1].intra {
		above, corner = &noMB.coded, &noMB.coded
	}
	if !p.above[x].intra {
		corner = &noMB.coded
	}
	cur := &p.row[x+1].coded
	predicted := func(a, b, c uint8) uint8 {
		if b == c {
			return a
		}
		return c
	}
	bit := func(n int) uint8 { return uint8(pattern >> (mbBlocks - 1 - n) & 1) }
	cur[0] = bit(0) ^ predicted(left[1], corner[3], above[2])
	cur[1] = bit(1) ^ predicted(cur[0], above[2], above[3])
	cur[2] = bit(2) ^ predicted(left[3], left[1], cur[0])
	cur[3] = bit(3) ^ predicted(cur[2], cur[0], cur[1])
	const chroma = 3
	return int(cur[0])<<5 | int(cur[1])<<4 | int(cur[2])<<3 | int(cur[3])<<2 | pattern&chroma
}

// The sides samples predict a DC from, as flags.
const (
	blendLumaAbove = 1 << iota
	blendChromaAbove
)

// intraBlock is an intra block to be read: which of its macroblock mb, and
// the macroblocks it is predicted from.
type intraBlock struct {
	mb, left, above, corner *intraMB
	x, y, n                 int
	sides                   int
	coded, predictsAC       bool
}

// neighbours are the DC coefficients left, above left and above.
func (b *intraBlock) neighbours() (left, corner, above int) {
	cur := &b.mb.dc
	switch n := b.n; n {
	case 0:
		return int(b.left.dc[1]), int(b.corner.dc[3]), int(b.above.dc[2])
	case 1:
		return int(cur[0]), int(b.above.dc[2]), int(b.above.dc[3])
	case 2:
		return int(b.left.dc[3]), int(b.left.dc[1]), int(cur[0])
	case 3:
		return int(cur[2]), int(cur[0]), int(cur[1])
	default:
		return int(b.left.dc[n]), int(b.corner.dc[n]), int(b.above.dc[n])
	}
}

// leftACs are the coefficients left of the block.
func (b *intraBlock) leftACs() *[lineACs]int16 {
	switch b.n {
	case 0, 2:
		return &b.left.left[b.n+1]
	case 1, 3:
		return &b.mb.left[b.n-1]
	default:
		return &b.left.left[b.n]
	}
}

// topACs are the coefficients above the block.
func (b *intraBlock) topACs() *[lineACs]int16 {
	switch b.n {
	case 0, 1:
		return &b.above.top[b.n+2]
	case 2, 3:
		return &b.mb.top[b.n-2]
	default:
		return &b.above.top[b.n]
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// unscale divides scaled DC coefficients, rounding as FFmpeg does: by a
// multiplication that takes a negative one down.
func unscale(scale, a, b, c int) (int, int, int) {
	const shift = 32
	inverse, half := (1<<shift+scale-1)/scale, scale/2
	return (a + half) * inverse >> shift, (b + half) * inverse >> shift, (c + half) * inverse >> shift
}

// predictDC is the DC coefficient a block's is a difference from, and
// whether it comes from above.
func (p *picture) predictDC(b *intraBlock, scale int) (dc int, fromAbove bool) {
	left, corner, above := b.neighbours()
	left, corner, above = unscale(scale, left, corner, above)
	if p.h.blends {
		return p.blendDC(b, scale, left, corner, above)
	}
	across, down := abs(left-corner), abs(corner-above)
	if across < down || across == down && p.dialect.tiesAbove {
		return above, true
	}
	return left, false
}

func (p *picture) blendDC(b *intraBlock, scale, left, corner, above int) (dc int, fromAbove bool) {
	switch b.n {
	case 1:
		return left, false
	case 2:
		return above, true
	case 3:
		if abs(left-corner) < abs(corner-above) {
			return above, true
		}
		return left, false
	}
	side := blendLumaAbove
	if b.n >= lumaBlocks {
		side = blendChromaAbove
	}
	pl, at := p.frame.at(b.x, b.y, b.n)
	mean := (dcStart + scale/2) / scale
	if b.sides&side != 0 {
		if b.y > 0 {
			mean = pl.dcOf(at-blockSize*pl.stride, scale)
		}
		return mean, true
	}
	if b.x > 0 {
		mean = pl.dcOf(at-blockSize, scale)
	}
	return mean, false
}

// dcOf is the DC coefficient of the block of samples at an index.
func (p *plane) dcOf(at, scale int) int {
	sum := 0
	for y := range blockSize {
		for _, v := range p.pix[at+y*p.stride:][:blockSize] {
			sum += int(v)
		}
	}
	scale *= blockSize
	return (sum + scale/2) / scale
}

// readDC reads the DC coefficient of a block, and reports whether it was
// predicted from above.
func (p *picture) readDC(b *intraBlock, scale int) (dc int, fromAbove bool, err error) {
	component := min(b.n/lumaBlocks, 1)
	if p.codec <= msmpeg4head.MSMPEG4v2 {
		dc, err = p.readOldDC(component)
	} else {
		dc, err = p.readDCDifference(component)
	}
	if err != nil {
		return 0, false, err
	}
	if p.codec == msmpeg4head.MSMPEG4v1 {
		last := &p.lastDC[max(b.n-lumaBlocks+1, 0)]
		*last += dc
		return *last, false, nil
	}
	predicted, fromAbove := p.predictDC(b, scale)
	dc += predicted
	b.mb.dc[b.n] = int16(dc * scale)
	return dc, fromAbove, nil
}

func (p *picture) readDCDifference(component int) (int, error) {
	r := &p.r
	dc := p.t.dc[p.h.dc][component].read(r)
	switch dc {
	case noCode:
		return 0, invalid("a DC difference that is no code")
	case 0:
		return 0, nil
	case dcEscape:
		dc = r.Int(8)
	}
	if r.Flag() {
		return -dc, nil
	}
	return dc, nil
}

// readOldDC reads a DC difference of versions 1 and 2: its size, and its
// bits, a negative one's inverted. The one of 9 bits is -256, and has a
// marker behind it.
func (p *picture) readOldDC(component int) (int, error) {
	const (
		longest    = 9
		lowestBits = 0xff<<1 | 1
	)
	r := &p.r
	size := p.t.oldDC[component].read(r)
	switch {
	case size < 0 || size > longest:
		return 0, invalid("a DC difference that is no code")
	case size == 0:
		return 0, nil
	case size == longest:
		if v := r.Read(longest + 1); v != lowestBits {
			return 0, invalid("a DC difference of %d bits, %#x", longest, v)
		}
		return -dcRange, nil
	}
	v := r.Int(uint(size))
	if v>>(size-1) == 0 {
		v -= 1<<size - 1
	}
	return v, nil
}

// readIntraBlock reads an intra block and puts its samples.
func (p *picture) readIntraBlock(b *intraBlock) error {
	h, d := &p.h, p.dialect
	table, set := d.lumaScale, p.t.lumaAC[h.lumaAC]
	if b.n >= lumaBlocks {
		table, set = d.chromaScale, p.t.ac[h.chromaAC]
	}
	scale := int(table[h.quant])
	dc, fromAbove, err := p.readDC(b, scale)
	if err != nil {
		return err
	}
	if h.blends {
		dc = max(dc, 0)
	} else if dc > dcRange*scale {
		return invalid("DC coefficient %d", dc)
	}
	c := &p.block
	if b.coded {
		scan := d.intraScan
		switch {
		case b.predictsAC && fromAbove:
			scan = d.aboveScan
		case b.predictsAC:
			scan = d.leftScan
		}
		if _, err := p.readCoefs(set, scan, coefCoding{mul: 1, step: d.intraStep}); err != nil {
			return err
		}
	}
	if b.predictsAC {
		b.predictACs(c, fromAbove)
	}
	b.keepACs(c)
	dst, stride := p.frame.block(b.x, b.y, b.n)
	c[0] = int16(int(int16(dc)) * scale)
	if !b.coded && !b.predictsAC {
		put(dst, stride, d.transform.flat(c[0]))
		c[0] = 0
		return nil
	}
	dequantize(c, int32(h.quant))
	d.transform.block(c)
	putBlock(dst, stride, c)
	clear(c[:])
	return nil
}

// predictACs adds the coefficients of the block the DC was predicted from.
// All of a picture have the same quantizer, so they need no scaling.
func (b *intraBlock) predictACs(c *[blockCoefs]int16, fromAbove bool) {
	if fromAbove {
		top := b.topACs()
		for i := 1; i < lineACs; i++ {
			c[i] += top[i]
		}
		return
	}
	left := b.leftACs()
	for i := 1; i < lineACs; i++ {
		c[i*blockSize] += left[i]
	}
}

func (b *intraBlock) keepACs(c *[blockCoefs]int16) {
	left, top := &b.mb.left[b.n], &b.mb.top[b.n]
	for i := 1; i < lineACs; i++ {
		left[i], top[i] = c[i*blockSize], c[i]
	}
}

// dequantize scales the coefficients behind the DC. In a row that has any a
// zero stays one by a mask, in place of a branch no processor predicts.
func dequantize(c *[blockCoefs]int16, quant int32) {
	mul, bias := 2*quant, (quant-1)|1
	dc := c[0]
	for y := 0; y < blockCoefs; y += blockSize {
		row := (*[blockSize]int16)(c[y:])
		if row[0]|row[1]|row[2]|row[3]|row[4]|row[5]|row[6]|row[7] == 0 {
			continue
		}
		for i := range row {
			v := int32(row[i])
			sign, nonzero := v>>31, (v|-v)>>31
			row[i] = int16((v*mul + (bias ^ sign - sign)) & nonzero)
		}
	}
	c[0] = dc
}

// escapeCoding is how a coefficient without a code is stated.
type escapeCoding int

const (
	// escapeOnly states it in bits of a fixed size, escapeFixed behind two
	// bits that tell that from a code with a higher level or a longer run,
	// and escapeSized so in bits whose size the first one of a picture
	// states.
	escapeOnly escapeCoding = iota
	escapeFixed
	escapeSized
)

// coefCoding is how the coefficients of a block are coded: how a level is
// dequantized, what the second escape adds to a run, and the index before
// the first.
type coefCoding struct {
	mul, bias   int32
	step, start int
}

func (p *picture) readInterCoefs(scan *[blockCoefs]uint8) (int, error) {
	q := int32(p.h.quant)
	return p.readCoefs(p.t.ac[p.h.lumaAC], scan, coefCoding{mul: 2 * q, bias: (q - 1) | 1, step: p.dialect.interStep, start: -1})
}

// readCoefs reads the coefficients of a block into p.block and returns the
// index of the last. A run past the end of the block ends it, as FFmpeg has
// it: encoders make such blocks.
func (p *picture) readCoefs(set *acSet, scan *[blockCoefs]uint8, coding coefCoding) (int, error) {
	r := &p.r
	i := coding.start
	for {
		w := uint32(r.Peek(codeWindow))
		e, n := set.at(w)
		var level int32
		if e.level != 0 {
			i += int(e.run)
			level = int32(e.level)*coding.mul + coding.bias
			if int32(w<<n) < 0 {
				level = -level
			}
			r.Skip(n + 1)
		} else {
			if e.size == 0 {
				return 0, invalid("a coefficient that is no code")
			}
			r.Skip(n)
			var run int
			var err error
			if run, level, err = p.readEscape(set, coding); err != nil {
				return 0, err
			}
			i += run
		}
		if i >= blockCoefs-1 {
			i -= lastRun
			if uint(i) >= blockCoefs {
				if r.Overrun() {
					return 0, invalid("coefficients past the end")
				}
				return blockCoefs - 1, nil
			}
			p.block[scan[i]] = int16(level)
			return i, nil
		}
		p.block[scan[i]] = int16(level)
	}
}

// readEscape reads a coefficient behind the escape: its run and its level,
// dequantized.
func (p *picture) readEscape(set *acSet, coding coefCoding) (run int, level int32, err error) {
	r := &p.r
	higher := p.dialect.escape != escapeOnly && r.Flag()
	if p.dialect.escape == escapeOnly || !higher && !r.Flag() {
		run, level = p.readRaw(coding)
		return run, level, nil
	}
	e, n := set.at(uint32(r.Peek(codeWindow)))
	if e.level == 0 {
		return 0, 0, invalid("a coefficient that is no code")
	}
	r.Skip(n)
	run = int(e.run)
	k := run >> lastRunBits
	level = int32(e.level)*coding.mul + coding.bias
	if higher {
		level += int32(set.topLevels[k][(run-1)&runMask]) * coding.mul
	} else {
		run += int(set.topRuns[k][e.level]) + coding.step
	}
	if r.Flag() {
		level = -level
	}
	return run, level, nil
}

// readRaw reads a coefficient stated in full.
func (p *picture) readRaw(coding coefCoding) (run int, level int32) {
	r := &p.r
	last := r.Flag()
	if p.dialect.escape == escapeSized {
		if p.levelBits == 0 {
			p.readRawSizes()
		}
		run = r.Int(p.runBits)
		negative := r.Flag()
		if level = int32(r.Read(p.levelBits)); negative {
			level = -level
		}
	} else {
		run = r.Int(6)
		level = int32(r.Signed(8))
	}
	if level *= coding.mul; level > 0 {
		level += coding.bias
	} else {
		level -= coding.bias
	}
	run++
	if last {
		run += lastRun
	}
	return run, level
}

// readRawSizes reads how many bits levels and runs have in this picture.
func (p *picture) readRawSizes() {
	const (
		fineQuant   = 8
		longestCode = 8
		leastRun    = 3
	)
	r := &p.r
	if p.h.quant < fineQuant {
		if p.levelBits = uint(r.Read(3)); p.levelBits == 0 {
			p.levelBits = longestCode + uint(r.Read(1))
		}
	} else {
		p.levelBits = 2
		for p.levelBits < longestCode && !r.Flag() {
			p.levelBits++
		}
	}
	p.runBits = leastRun + uint(r.Read(2))
}
