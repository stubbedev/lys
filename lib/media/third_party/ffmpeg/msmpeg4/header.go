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
// Translated from msmpeg4dec.c, wmv2dec.c, wmv2.h and h263dec.c to Go and
// changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/internal/msmpeg4head"
)

const (
	maxQuant      = 31
	startCodeBits = 8 * len(msmpeg4head.StartCode)
	rateUnit      = 1024
	// Version 7 names coefficient tables by macroblock over tableRate, and
	// up to blendRate predicts the DC of intra blocks in small P pictures
	// from the samples beside them.
	tableRate   = 50 * rateUnit
	blendRate   = 128 * rateUnit
	blendPixels = 320 * 240
)

// header is what a picture's header states, and what of an earlier one's
// goes on applying.
type header struct {
	intra bool
	quant int
	// sliceRows is how many macroblock rows a slice has. Only I pictures of
	// versions 1 to 7 state it.
	sliceRows int
	// skips is whether each macroblock has a bit for having nothing coded.
	skips bool
	// The indices of the coefficient tables, unless each macroblock names
	// its own, and those of the DC and motion tables.
	lumaAC, chromaAC int
	tablesPerMB      bool
	dc, motion       int
	// truncates is whether motion compensation rounds halves down, which
	// alternates over P pictures where alternates is set.
	truncates, alternates bool
	bitRate               int
	// blends is whether the DC of an intra block is predicted from samples.
	blends bool

	wmv2 wmv2Header
}

// transform is how the residual of an inter block is transformed.
type transform int

const (
	transform8x8 transform = iota
	transform8x4
	transform4x8
)

// wmv2Header is what only the headers of version 8 have.
type wmv2Header struct {
	config wmv2Config
	// x8 is whether an I picture is coded in blocks predicted from the
	// samples beside them.
	x8       bool
	mspel    bool
	patterns int
	// transform is that of all blocks unless transformPerMB is set.
	transform      transform
	transformPerMB bool
}

// wmv2Config is the configuration of version 8 in a container.
type wmv2Config struct {
	mspel, filters, transforms, x8, choosesMotion, tablesPerMB bool
}

const wmv2ConfigSize = 4

// configure reads the configuration of version 8.
func (h *header) configure(config []byte, mbh int) error {
	if len(config) < wmv2ConfigSize {
		return invalid("a configuration of %d bytes, %d short", len(config), wmv2ConfigSize-len(config))
	}
	const frameRateBits = 5
	var r msb.Reader
	r.Reset(config[:wmv2ConfigSize])
	r.Skip(frameRateBits)
	h.bitRate = r.Int(11) * rateUnit
	h.wmv2.config = wmv2Config{
		mspel: r.Flag(), filters: r.Flag(), transforms: r.Flag(),
		x8: r.Flag(), choosesMotion: r.Flag(), tablesPerMB: r.Flag(),
	}
	return h.slice(mbh, max(r.Int(3), 1))
}

// slice cuts the mbh rows of a picture into slices.
func (h *header) slice(mbh, slices int) error {
	if slices > mbh {
		return invalid("%d slices of %d rows", slices, mbh)
	}
	h.sliceRows = mbh / slices
	return nil
}

// enough reports whether what is left of a packet can hold the macroblocks
// of a picture. Under an eighth of a bit for each is not a picture.
func (p *picture) enough() error {
	if left := p.r.Left(); left*8 < p.mbw*p.mbh {
		return invalid("%d bits of %d macroblocks", left, p.mbw*p.mbh)
	}
	return nil
}

// readHeader reads the header of a picture of versions 1 to 7.
func (p *picture) readHeader() error {
	h, r := &p.h, &p.r
	if err := p.enough(); err != nil {
		return err
	}
	if p.codec == msmpeg4head.MSMPEG4v1 {
		if c := r.Read(uint(startCodeBits)); c != 0x100 {
			return invalid("start code %#x", c)
		}
		const frameNumberBits = 5
		r.Skip(frameNumberBits)
	}
	typ := r.Int(2)
	if typ > 1 {
		return invalid("picture type %d", typ)
	}
	h.intra = typ == 0
	if err := h.readQuant(r); err != nil {
		return err
	}
	if h.intra {
		return p.readIntraHeader()
	}
	p.readInterHeader()
	return nil
}

func (h *header) readQuant(r *msb.Reader) error {
	if h.quant = r.Int(5); h.quant == 0 {
		return invalid("quantizer 0")
	}
	return nil
}

func (p *picture) readIntraHeader() error {
	h, r := &p.h, &p.r
	const (
		slicesBits = 5
		// oneSlice is the code of one slice from version 2 on.
		oneSlice = 0x17
	)
	switch c := r.Int(slicesBits); {
	case p.codec == msmpeg4head.MSMPEG4v1:
		if c == 0 || c > p.mbh {
			return invalid("slices of %d rows in a picture of %d", c, p.mbh)
		}
		h.sliceRows = c
	case c < oneSlice:
		return invalid("slice code %#x", c)
	default:
		if err := h.slice(p.mbh, c-oneSlice+1); err != nil {
			return err
		}
	}
	if p.codec == msmpeg4head.WMV1 {
		h.readRate(r)
		h.tablesPerMB = h.bitRate > tableRate && r.Flag()
	}
	h.readIntraTables(p.codec, r)
	h.truncates, h.blends = true, false
	return nil
}

// oldTable is the coefficient table of versions 1 and 2.
const oldTable = 2

func (h *header) readIntraTables(c msmpeg4head.Codec, r *msb.Reader) {
	if c <= msmpeg4head.MSMPEG4v2 {
		h.chromaAC, h.lumaAC = oldTable, oldTable
		return
	}
	if !h.tablesPerMB {
		h.chromaAC, h.lumaAC = ternary(r), ternary(r)
	}
	h.dc = r.Int(1)
}

func (p *picture) readInterHeader() {
	h, r := &p.h, &p.r
	h.skips = p.codec == msmpeg4head.MSMPEG4v1 || r.Flag()
	if p.codec <= msmpeg4head.MSMPEG4v2 {
		h.lumaAC, h.chromaAC = oldTable, oldTable
	} else {
		if p.codec == msmpeg4head.WMV1 {
			h.tablesPerMB = h.bitRate > tableRate && r.Flag()
		}
		h.readInterTables(r)
	}
	h.truncates = h.alternates && !h.truncates
	h.blends = p.codec == msmpeg4head.WMV1 && p.width*p.height < blendPixels && h.bitRate <= blendRate
}

func (h *header) readInterTables(r *msb.Reader) {
	if !h.tablesPerMB {
		h.nameTables(r)
	}
	h.dc, h.motion = r.Int(1), r.Int(1)
}

func (h *header) nameTables(r *msb.Reader) {
	h.lumaAC = ternary(r)
	h.chromaAC = h.lumaAC
}

// readRate reads the frame rate and the bit rate a stream was made for, and
// whether its rounding alternates.
func (h *header) readRate(r *msb.Reader) {
	const frameRateBits = 5
	r.Skip(frameRateBits)
	h.bitRate = r.Int(11) * rateUnit
	h.alternates = r.Flag()
}

// readTrailer reads what follows the macroblocks of an I picture of
// versions 1 to 3, which only version 3 has a use for.
func (p *picture) readTrailer() {
	const size = 17
	if p.codec != msmpeg4head.MSMPEG4v3 {
		return
	}
	switch left := p.r.Left(); {
	case left < size:
		p.h.alternates = false
	case left < size+8:
		p.h.readRate(&p.r)
	}
}

// skipCoding is how a picture of version 8 states which macroblocks have
// nothing coded.
type skipCoding int

const (
	skipNone skipCoding = iota
	skipEach
	skipRows
	skipColumns
)

// readWMV2Header reads the header of a picture of version 8. A P picture all of
// whose macroblocks are skipped is one, and ends there.
func (p *picture) readWMV2Header() error {
	h, r := &p.h, &p.r
	h.intra = !r.Flag()
	if h.intra {
		const unusedBits = 7
		r.Skip(unusedBits)
	}
	if err := h.readQuant(r); err != nil {
		return err
	}
	if h.intra {
		return p.readWMV2Intra()
	}
	return p.readWMV2Inter()
}

func (p *picture) readWMV2Intra() error {
	h, r := &p.h, &p.r
	c := &h.wmv2.config
	h.truncates = true
	if h.wmv2.x8 = c.x8 && r.Flag(); h.wmv2.x8 {
		return nil
	}
	h.tablesPerMB = c.tablesPerMB && r.Flag()
	h.readIntraTables(p.codec, r)
	return p.enough()
}

// patternTables are what a P picture means by a pattern table, by whether
// its quantizer is over 10 and over 20.
var patternTables = [3][3]int{{0, 2, 1}, {1, 0, 2}, {2, 1, 0}}

func (p *picture) readWMV2Inter() error {
	h, r := &p.h, &p.r
	w := &h.wmv2
	if err := p.readSkips(); err != nil || p.skipped {
		return err
	}
	coarse := 0
	if h.quant > 10 {
		coarse++
	}
	if h.quant > 20 {
		coarse++
	}
	w.patterns = patternTables[coarse][ternary(r)]
	w.mspel = w.config.mspel && r.Flag()
	w.x8, w.transform, w.transformPerMB = false, transform8x8, false
	if w.config.transforms {
		if w.transformPerMB = !r.Flag(); !w.transformPerMB {
			w.transform = transform(ternary(r))
		}
	}
	h.tablesPerMB = w.config.tablesPerMB && r.Flag()
	h.readInterTables(r)
	if r.Overrun() {
		return invalid("a header past the end")
	}
	h.truncates = !h.truncates
	return nil
}

// readSkips reads which macroblocks have nothing coded.
func (p *picture) readSkips() error {
	r := &p.r
	coding := skipCoding(r.Int(2))
	if (coding == skipRows || coding == skipColumns) && p.allSkipped(coding) {
		p.skipped = true
		return nil
	}
	p.skips = p.skips[:p.mbw*p.mbh]
	switch coding {
	case skipNone:
		clear(p.skips)
	case skipEach:
		readSkipLine(r, p.skips, len(p.skips), 1)
	case skipRows:
		for y := range p.mbh {
			p.readSkipRun(y*p.mbw, p.mbw, 1)
		}
	case skipColumns:
		for x := range p.mbw {
			p.readSkipRun(x, p.mbh, p.mbw)
		}
	}
	coded := 0
	for _, skip := range p.skips {
		if !skip {
			coded++
		}
	}
	if left := r.Left(); coded > left {
		return invalid("%d bits of %d macroblocks", left, coded)
	}
	return nil
}

// allSkipped reports whether every row or column is skipped as one,
// consuming nothing.
func (p *picture) allSkipped(coding skipCoding) bool {
	r := p.r
	left := p.mbh
	if coding == skipColumns {
		left = p.mbw
	}
	for left > 0 {
		n := min(left, codeWindow)
		if ones := bits.OnesCount64(r.Read(uint(n))); ones != n {
			return false
		}
		left -= n
	}
	return true
}

// readSkipRun reads the n macroblocks step apart from at on, all skipped by
// one bit or with a bit each.
func (p *picture) readSkipRun(at, n, step int) {
	if !p.r.Flag() {
		readSkipLine(&p.r, p.skips[at:], n, step)
		return
	}
	for i := range n {
		p.skips[at+i*step] = true
	}
}

func readSkipLine(r *msb.Reader, skips []bool, n, step int) {
	for i := range n {
		skips[i*step] = r.Flag()
	}
}
