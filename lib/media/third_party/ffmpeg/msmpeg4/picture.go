// MSMPEG4 backend for encoder and decoder
// Copyright (c) 2001 Fabrice Bellard
// Copyright (c) 2002-2013 Michael Niedermayer <michaelni@gmx.at>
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
// Translated from msmpeg4dec.c, msmpeg4.c, h263dec.c, h263.c,
// mpegvideo_dec.c and wmv2dec.c to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import (
	"fmt"

	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/internal/msmpeg4head"
)

const (
	mbSize     = 16
	blockSize  = 8
	blockCoefs = blockSize * blockSize
	lumaBlocks = 4
	mbBlocks   = 6
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidFrame, fmt.Sprintf(format, args...))
}

// dialect is what differs between the codecs below the headers.
type dialect struct {
	readHeader func(p *picture) error
	readMB     func(p *picture, x, y int) error

	lumaScale, chromaScale *[maxQuant + 1]uint8
	// The order of the coefficients of inter and of intra blocks, and of
	// intra ones whose AC is predicted from the left and from above.
	interScan, intraScan, leftScan, aboveScan *[blockCoefs]uint8

	escape escapeCoding
	// intraStep and interStep are what the second escape adds to a run
	// besides the table's.
	intraStep, interStep int
	// slicesApart is whether blocks are not predicted from the slice above,
	// and tiesAbove whether the DC is from above where neither side is
	// nearer.
	slicesApart, tiesAbove bool

	transform blockTransform
}

func dialectOf(c msmpeg4head.Codec) *dialect {
	d := &dialect{
		readHeader: (*picture).readHeader, readMB: (*picture).readOldMB,
		lumaScale: &oldDCScale, chromaScale: &oldDCScale,
		interScan: &zigzag, intraScan: &zigzag, leftScan: &alternateVertical, aboveScan: &alternateHorizontal,
		escape: escapeFixed, interStep: 1, slicesApart: true, tiesAbove: true,
		transform: simpleTransform,
	}
	switch c {
	case msmpeg4head.MSMPEG4v1:
		d.escape = escapeOnly
	case msmpeg4head.MSMPEG4v2:
		d.interStep = 0
	case msmpeg4head.MSMPEG4v3:
		d.readMB = (*picture).readMB
		d.lumaScale, d.chromaScale = &lumaDCScale3, &chromaDCScale
	case msmpeg4head.WMV2:
		d.readHeader, d.readMB = (*picture).readWMV2Header, (*picture).readWMV2MB
		d.transform = wmv2Transform
		d.windowsMedia()
	case msmpeg4head.WMV1:
		d.readMB = (*picture).readMB
		d.windowsMedia()
	}
	return d
}

// windowsMedia is what versions 7 and 8 share.
func (d *dialect) windowsMedia() {
	d.lumaScale, d.chromaScale = &lumaDCScale, &chromaDCScale
	d.interScan, d.intraScan, d.leftScan, d.aboveScan = &wmvInterScan, &wmvIntraScan, &wmvVerticalScan, &wmvHorizontalScan
	d.escape, d.intraStep = escapeSized, 1
	d.slicesApart, d.tiesAbove = false, false
}

// picture decodes the pictures of a stream, one after the other.
type picture struct {
	codec         msmpeg4head.Codec
	dialect       *dialect
	width, height int
	mbw, mbh      int
	t             *tables
	h             header
	r             msb.Reader

	frame, ref *frame
	// skipped is whether the picture is all of the one before.
	skipped bool
	// skips are the macroblocks with nothing coded, by raster order.
	skips []bool

	// The macroblocks of the row above and of this one, both behind one of
	// neither, and their vectors, which have one more at the end.
	above, row               []intraMB
	aboveVectors, rowVectors []vector
	firstRow                 bool
	// lastDC are the DC coefficients version 1 predicts from.
	lastDC [3]int

	// levelBits and runBits are the sizes the third escape states once.
	levelBits, runBits uint

	block [blockCoefs]int16
	edge  [edgeSize * edgeSize]uint8
	x8    x8Picture
}

func newPicture(c msmpeg4head.Codec, width, height int) *picture {
	p := &picture{
		codec: c, dialect: dialectOf(c), t: sharedTables(),
		width: width, height: height,
		mbw: (width + mbSize - 1) / mbSize, mbh: (height + mbSize - 1) / mbSize,
	}
	p.h.sliceRows = p.mbh
	return p
}

// allocate makes what decoding the first picture needs.
func (p *picture) allocate() {
	if p.above != nil {
		return
	}
	p.above, p.row = make([]intraMB, p.mbw+1), make([]intraMB, p.mbw+1)
	p.aboveVectors, p.rowVectors = make([]vector, p.mbw+2), make([]vector, p.mbw+2)
	if p.codec == msmpeg4head.WMV2 {
		p.skips = make([]bool, p.mbw*p.mbh)
		p.x8.init(p.t, p.mbw)
	}
}

// read decodes the picture whose header has been read into p.frame.
func (p *picture) read() error {
	if p.h.intra && p.h.wmv2.x8 {
		return p.x8.read(&p.r, p.frame, p.mbh, p.h.quant, p.h.wmv2.config.filters)
	}
	p.begin()
	for y := range p.mbh {
		if err := p.readRow(y); err != nil {
			return err
		}
	}
	if p.r.Overrun() {
		return invalid("%d bits past the end", -p.r.Left())
	}
	if p.h.intra {
		p.readTrailer()
	}
	if p.h.wmv2.config.filters {
		p.filter()
	}
	return nil
}

// begin forgets the picture before.
func (p *picture) begin() {
	p.levelBits, p.runBits = 0, 0
	clear(p.block[:])
	for x := range p.above {
		p.above[x].intra = false
	}
}

func (p *picture) readRow(y int) error {
	p.startRow(y)
	if p.firstRow && p.r.Overrun() {
		return invalid("a slice past the end")
	}
	for x := range p.mbw {
		if err := p.dialect.readMB(p, x, y); err != nil {
			return fmt.Errorf("macroblock %d, %d: %w", x, y, err)
		}
	}
	p.endRow()
	return nil
}

func (p *picture) startRow(y int) {
	const start = dcStart / blockSize
	p.firstRow = y%p.h.sliceRows == 0
	p.lastDC = [...]int{start, start, start}
}

func (p *picture) endRow() {
	p.above, p.row = p.row, p.above
	p.aboveVectors, p.rowVectors = p.rowVectors, p.aboveVectors
}

// skipMB repeats a macroblock of the reference.
func (p *picture) skipMB(x, y int) {
	p.interMB(x, vector{})
	p.compensate(x, y, vector{})
}

func (p *picture) interMB(x int, v vector) {
	p.row[x+1].intra = false
	p.rowVectors[x+1] = v
}

// codedBlock reports whether block n is coded in a pattern.
func codedBlock(pattern, n int) bool { return pattern>>(mbBlocks-1-n)&1 != 0 }

// intraType is set in the type of an intra macroblock of versions 1 and 2,
// above its chroma pattern.
const intraType = 4

// readOldMB reads a macroblock of versions 1 and 2.
func (p *picture) readOldMB(x, y int) error {
	const (
		allChroma  = 3
		luma       = 0x3c
		chromaBits = 2
	)
	r := &p.r
	if !p.h.intra && p.h.skips && r.Flag() {
		p.skipMB(x, y)
		return nil
	}
	typ, err := p.readOldType()
	if err != nil {
		return err
	}
	pattern, intra := typ&allChroma, typ&intraType != 0
	predictsAC := intra && p.codec == msmpeg4head.MSMPEG4v2 && r.Flag()
	coded := p.t.h263Luma.read(r)
	if coded < 0 {
		return invalid("a luma pattern that is no code")
	}
	inverts := !intra && (p.codec == msmpeg4head.MSMPEG4v1 || pattern != allChroma) ||
		intra && p.codec == msmpeg4head.MSMPEG4v1 && !p.h.intra
	pattern |= coded << chromaBits
	if inverts {
		pattern ^= luma
	}
	if intra {
		return p.readIntraBlocks(x, y, pattern, predictsAC, 0)
	}
	v := p.predictVector(x)
	if v.x, err = p.readOldMotion(v.x); err != nil {
		return err
	}
	if v.y, err = p.readOldMotion(v.y); err != nil {
		return err
	}
	return p.readInterBlocks(x, y, v, pattern)
}

// readOldType reads the chroma pattern of a macroblock, and bit 2 where it
// is intra.
func (p *picture) readOldType() (int, error) {
	r := &p.r
	var typ int
	switch {
	case p.h.intra && p.codec == msmpeg4head.MSMPEG4v1:
		typ = p.t.h263IntraChroma.read(r)
	case p.h.intra:
		typ = p.t.oldIntraChroma.read(r)
	case p.codec == msmpeg4head.MSMPEG4v1:
		typ = p.t.h263Types.read(r)
	default:
		typ = p.t.oldTypes.read(r)
	}
	if p.h.intra && typ >= 0 {
		if typ >= intraType {
			return 0, invalid("macroblock type %d in an I picture", typ)
		}
		return typ | intraType, nil
	}
	if typ < 0 || typ >= 2*intraType {
		return 0, invalid("macroblock type %d", typ)
	}
	return typ, nil
}

// readMB reads a macroblock of versions 3 and 7.
func (p *picture) readMB(x, y int) error {
	r := &p.r
	if r.Left() <= 0 {
		return invalid("a macroblock past the end")
	}
	if !p.h.intra && p.h.skips && r.Flag() {
		p.skipMB(x, y)
		return nil
	}
	const plainPatterns = len(interPatterns) - 1
	pattern, intra, err := p.readPattern(x, plainPatterns)
	if err != nil {
		return err
	}
	if intra {
		return p.readIntraMB(x, y, pattern)
	}
	p.readMBTables(pattern)
	v, err := p.readMotion(p.predictVector(x))
	if err != nil {
		return err
	}
	return p.readInterBlocks(x, y, v, pattern)
}

// readPattern reads which blocks of a macroblock are coded, and whether it
// is intra.
func (p *picture) readPattern(x, patterns int) (pattern int, intra bool, err error) {
	const interType = 0x40
	if p.h.intra {
		pattern = p.t.intraPattern.read(&p.r)
		if pattern < 0 {
			return 0, false, invalid("a coded block pattern that is no code")
		}
		return p.predictPattern(x, pattern), true, nil
	}
	pattern = p.t.interPatterns[patterns].read(&p.r)
	if pattern < 0 {
		return 0, false, invalid("a coded block pattern that is no code")
	}
	return pattern &^ interType, pattern&interType == 0, nil
}

func (p *picture) readIntraMB(x, y, pattern int) error {
	predictsAC := p.r.Flag()
	sides := 0
	if p.h.blends {
		sides = p.readBlend()
	}
	p.readMBTables(pattern)
	return p.readIntraBlocks(x, y, pattern, predictsAC, sides)
}

// readBlend reads which sides the DC of luma and of chroma is predicted
// from where samples predict it.
func (p *picture) readBlend() int {
	if !p.r.Flag() {
		return 0
	}
	if !p.r.Flag() {
		return blendLumaAbove
	}
	return blendChromaAbove | p.r.Int(1)
}

// readMBTables reads the coefficient tables of a macroblock that names its
// own.
func (p *picture) readMBTables(pattern int) {
	if p.h.tablesPerMB && pattern != 0 {
		p.h.nameTables(&p.r)
	}
}

func (p *picture) readIntraBlocks(x, y, pattern int, predictsAC bool, sides int) error {
	p.rowVectors[x+1] = vector{}
	mb := &p.row[x+1]
	mb.intra = true
	b := intraBlock{mb: mb, x: x, y: y, sides: sides, predictsAC: predictsAC}
	b.left, b.above, b.corner = p.row[x].predictor(), p.above[x+1].predictor(), p.above[x].predictor()
	if p.dialect.slicesApart && p.firstRow {
		b.above, b.corner = &noMB, &noMB
	}
	for n := range mbBlocks {
		b.n, b.coded = n, codedBlock(pattern, n)
		if err := p.readIntraBlock(&b); err != nil {
			return fmt.Errorf("intra block %d: %w", n, err)
		}
	}
	return nil
}

func (p *picture) readInterBlocks(x, y int, v vector, pattern int) error {
	p.interMB(x, v)
	p.compensate(x, y, v)
	for n := range mbBlocks {
		if !codedBlock(pattern, n) {
			continue
		}
		if err := p.readInterBlock(x, y, n); err != nil {
			return fmt.Errorf("inter block %d: %w", n, err)
		}
	}
	return nil
}

func (p *picture) readInterBlock(x, y, n int) error {
	last, err := p.readInterCoefs(p.dialect.interScan)
	if err != nil {
		return err
	}
	dst, stride := p.frame.block(x, y, n)
	if last == 0 {
		add(dst, stride, p.dialect.transform.flat(p.block[0]))
		p.block[0] = 0
		return nil
	}
	p.dialect.transform.block(&p.block)
	addBlock(dst, stride, &p.block)
	clear(p.block[:])
	return nil
}

// readWMV2MB reads a macroblock of version 8.
func (p *picture) readWMV2MB(x, y int) error {
	if !p.h.intra && p.skips[y*p.mbw+x] {
		p.skipMB(x, y)
		return nil
	}
	r := &p.r
	if r.Left() <= 0 {
		return invalid("a macroblock past the end")
	}
	pattern, intra, err := p.readPattern(x, p.h.wmv2.patterns)
	if err != nil {
		return err
	}
	if intra {
		return p.readIntraMB(x, y, pattern)
	}
	v := p.predictWMV2Vector(x)
	p.readMBTables(pattern)
	perBlock := false
	if pattern != 0 && p.h.wmv2.transformPerMB {
		if perBlock = r.Flag(); !perBlock {
			p.h.wmv2.transform = transform(ternary(r))
		}
	}
	if v, err = p.readMotion(v); err != nil {
		return err
	}
	p.interMB(x, v)
	if p.h.wmv2.mspel {
		p.compensateMspel(x, y, v, (v.x|v.y)&1 != 0 && r.Flag())
	} else {
		p.compensate(x, y, v)
	}
	return p.readWMV2Blocks(x, y, pattern, perBlock)
}

func (p *picture) readWMV2Blocks(x, y, pattern int, perBlock bool) error {
	w := &p.h.wmv2
	for n := range mbBlocks {
		if !codedBlock(pattern, n) {
			continue
		}
		if perBlock {
			w.transform = transform(ternary(&p.r))
		}
		var err error
		if w.transform == transform8x8 {
			err = p.readInterBlock(x, y, n)
		} else {
			err = p.readHalves(x, y, n)
		}
		if err != nil {
			return fmt.Errorf("inter block %d: %w", n, err)
		}
	}
	return nil
}

// readHalves reads an inter block of two transforms, one or both of them
// coded.
func (p *picture) readHalves(x, y, n int) error {
	const (
		first  = 1
		second = 2
	)
	halves := [...]int{second, first | second, first}[ternary(&p.r)]
	dst, stride := p.frame.block(x, y, n)
	scan, addHalf, next := &wmv2Scan8x4, add8x4, stride*blockSize/2
	if p.h.wmv2.transform == transform4x8 {
		scan, addHalf, next = &wmv2Scan4x8, add4x8, blockSize/2
	}
	for i, half := range [...]int{first, second} {
		if halves&half == 0 {
			continue
		}
		if _, err := p.readInterCoefs(scan); err != nil {
			return err
		}
		addHalf(dst[i*next:], stride, &p.block)
		clear(p.block[:])
	}
	return nil
}
