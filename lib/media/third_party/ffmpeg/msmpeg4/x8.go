// IntraX8 (J-Frame) subdecoder, used by WMV2 and VC-1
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
// Translated from intrax8.c to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import (
	"fmt"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// x8Coarse is the quantizer from which a picture's codes are of the sets for
// coarse ones.
const x8Coarse = 13

// The edges of a picture a block is at, as flags.
const (
	edgeLeft = 1 << iota
	edgeTop
	edgeRight
)

// The predictions that go straight on from the samples above and from those
// left of a block, which the ones after it are expected from.
const (
	x8Above = 4
	x8Left  = 8
)

// x8Block is what the blocks right of and below a luma block are predicted
// from: how many coefficients it had, and a direction.
type x8Block struct {
	run uint8
	// toward is 1 where the block was predicted straight from above, 2
	// where straight from the left, and 0 where neither.
	toward uint8
}

// x8Picture decodes intra pictures whose blocks are predicted from the
// samples beside them.
type x8Picture struct {
	t   *tables
	r   *msb.Reader
	mbw int

	quant, chromaQuant int
	// The quantizers' inverses, in units of 1<<16.
	inverse, chromaInverse int
	fine                   int
	weighs, filters        bool

	// The code sets of a picture, each named where it is first needed.
	ac     [4]vlc
	dc     [3]vlc
	orient vlc

	// rows are the blocks of the last two rows, by whether those are odd.
	rows [2][]x8Block

	x, y  int
	edges int
	// run is how many coefficients the block is expected to have.
	run int
	// orientation is the direction of the prediction, and coded the one
	// that was read.
	orientation, coded int
	flat               bool
	flatDC             int

	around [x8Around]uint8
	block  [blockCoefs]int16
}

func (p *x8Picture) init(t *tables, mbw int) {
	p.t, p.mbw = t, mbw
	for i := range p.rows {
		p.rows[i] = make([]x8Block, 2*mbw)
	}
}

func (p *x8Picture) read(r *msb.Reader, f *frame, mbh, quant int, filters bool) error {
	p.begin(r, quant, filters)
	for p.y = 0; p.y < 2*mbh; p.y++ {
		if r.Left() < 1 {
			return invalid("a row past the end")
		}
		for p.x = 0; p.x < 2*p.mbw; p.x++ {
			if err := p.readBlocks(f); err != nil {
				return fmt.Errorf("block %d, %d: %w", p.x, p.y, err)
			}
		}
	}
	if r.Overrun() {
		return invalid("%d bits past the end", -r.Left())
	}
	return nil
}

func (p *x8Picture) begin(r *msb.Reader, quant int, filters bool) {
	const one = 1 << 16
	p.r, p.quant, p.filters = r, quant, filters
	p.weighs = r.Flag()
	p.chromaQuant = quant
	if quant >= 5 {
		p.chromaQuant += (quant + 3) >> 3
	}
	p.inverse, p.chromaInverse = (one+quant/2)/quant, (one+p.chromaQuant/2)/p.chromaQuant
	p.fine = 0
	if quant < x8Coarse {
		p.fine = 1
	}
	p.ac, p.dc, p.orient = [4]vlc{}, [3]vlc{}, nil
}

// readBlocks reads a luma block, and the chroma ones of a macroblock behind
// its last.
func (p *x8Picture) readBlocks(f *frame) error {
	luma := &f.planes[0]
	at := (p.y*luma.stride + p.x) * blockSize
	p.expect()
	if err := p.orientLuma(luma, at); err != nil {
		return err
	}
	if err := p.readBlock(luma, at, false); err != nil {
		return err
	}
	if p.x&p.y&1 == 0 {
		return nil
	}
	orientation := p.expectChroma()
	for i := 1; i < len(f.planes); i++ {
		pl := &f.planes[i]
		at := (p.y/2*pl.stride + p.x/2) * blockSize
		p.orientation = orientation
		p.surround(pl, at, p.chromaQuant)
		if err := p.readBlock(pl, at, true); err != nil {
			return err
		}
	}
	return nil
}

func (p *x8Picture) edgesOf(x, y int) int {
	edges := 0
	if x == 0 {
		edges = edgeLeft
	}
	if y == 0 {
		edges |= edgeTop
	}
	if p.x >= 2*p.mbw-1 {
		edges |= edgeRight
	}
	return edges
}

// expect sets what a luma block is expected to be from those beside it. Its
// orientation is here one of three: flat, from above and from the left.
func (p *x8Picture) expect() {
	const startRun = 16
	p.edges = p.edgesOf(p.x, p.y)
	row, last := p.rows[p.y&1], p.rows[p.y&1^1]
	switch p.edges & (edgeLeft | edgeTop) {
	case edgeLeft | edgeTop:
		p.run, p.orientation = startRun, 0
		return
	case edgeLeft:
		p.run, p.orientation = int(last[0].run), 1
		return
	case edgeTop:
		p.run, p.orientation = int(row[p.x-1].run), 2
		return
	}
	above, left, corner := last[p.x], row[p.x-1], last[p.x-1]
	run := min(above.run, left.run)
	if p.x&p.y != 0 {
		run = min(run, corner.run)
	}
	p.run = int(run)
	// The directions by left and above, 3 where the corner decides, and by
	// whether the quantizer is fine and the corner.
	const undecided = 3
	either := [3][3]uint8{{0, 1, 0}, {0, 1, undecided}, {2, 2, 2}}
	corners := [2][3]uint8{{2, 2, 2}, {0, 2, 1}}
	towards := either[left.toward][above.toward]
	if towards == undecided {
		towards = corners[p.fine][corner.toward]
	}
	p.orientation = int(towards)
}

// expectChroma sets the edges of the chroma blocks and returns their
// orientation.
func (p *x8Picture) expectChroma() int {
	p.edges = p.edgesOf(p.x/2, p.y/2)
	p.coded = 0
	switch p.edges & (edgeLeft | edgeTop) {
	case edgeLeft:
		return x8Above
	case 0:
		return int(p.rows[0][p.x-1].toward) * x8Above
	}
	return x8Left
}

// orientLuma reads the direction a luma block is predicted in, unless the
// samples around it are too even for one.
func (p *x8Picture) orientLuma(pl *plane, at int) error {
	const (
		slantsAbove = 11
		slantsLeft  = 10
	)
	spread := p.surround(pl, at, p.quant)
	if spread < 2*p.quant {
		p.coded = 0
		switch {
		case p.edges&(edgeLeft|edgeTop) != 0:
			p.orientation = 0
		case p.orientation == 1:
			p.orientation = slantsAbove
		case p.orientation == 2:
			p.orientation = slantsLeft
		}
		return nil
	}
	if p.orient == nil {
		p.orient = p.t.x8Orient[p.fine][p.r.Read(uint(1+p.fine))]
	}
	if p.coded = p.orient.read(p.r); p.coded == noCode {
		return invalid("a direction that is no code")
	}
	p.orientation = int(x8Orders[p.orientation][p.coded])
	return nil
}

// x8Orders are the directions from the likeliest on, by the expected one.
var x8Orders = [3][12]uint8{
	{0, 8, 4, 10, 11, 2, 6, 9, 1, 3, 5, 7},
	{4, 0, 8, 11, 10, 3, 5, 2, 6, 9, 1, 7},
	{8, 0, 4, 10, 11, 1, 7, 2, 6, 9, 3, 5},
}

// The kinds of coefficients that have codes of their own: the DC of blocks
// expected to have no others, to have some, and of chroma, and the AC past
// the direction, of chroma, of blocks expected to have more, and the rest.
const (
	dcAlone = iota
	dcFirst
	dcChroma
)

const (
	acDirected = iota
	acChroma
	acExpected
	acRest
)

func (p *x8Picture) acCodes(kind int) vlc {
	if p.ac[kind] == nil {
		p.ac[kind] = p.t.x8AC[p.fine][kind>>1][p.r.Read(3)]
	}
	return p.ac[kind]
}

// x8Extended are the runs and levels of coefficients that state more bits
// of the one or the other.
var x8Extended = [...]struct {
	bits, run, level uint8
	toRun            bool
}{
	{3, 16, 0, true}, {3, 24, 0, true}, {2, 4, 1, true}, {3, 8, 1, true},
	{5, 32, 0, true}, {4, 16, 1, true},
	{2, 0, 4, false}, {2, 0, 8, false}, {2, 0, 12, false}, {3, 0, 16, false}, {3, 0, 24, false},
	{2, 1, 3, false}, {3, 1, 7, false},
	{2, 16, 0, true}, {2, 20, 0, true}, {2, 24, 0, true}, {2, 28, 0, true}, {4, 32, 0, true}, {4, 48, 0, true},
	{2, 4, 1, true}, {3, 8, 1, true}, {4, 16, 1, true},
	{2, 0, 4, false}, {3, 0, 8, false}, {4, 0, 16, false},
	{2, 1, 3, false}, {3, 1, 7, false},
}

// x8Mixed are runs, above four bits of level, by five bits.
var x8Mixed = [32]uint8{
	0x22, 0x32, 0x33, 0x53, 0x23, 0x42, 0x43, 0x63,
	0x24, 0x52, 0x34, 0x73, 0x25, 0x62, 0x44, 0x83,
	0x26, 0x72, 0x35, 0x54, 0x27, 0x82, 0x45, 0x64,
	0x28, 0x92, 0x36, 0x74, 0x29, 0xa2, 0x46, 0x84,
}

// readAC reads the run before a coefficient, its level less one, and
// whether it is the block's last.
func (p *x8Picture) readAC(codes vlc) (run, level int, last bool, err error) {
	const (
		plainLast    = 23
		extended     = 46
		extendedLast = extended + 13
		mixed        = extended + len(x8Extended)
		raw          = mixed + 2
	)
	r := p.r
	i := codes.read(r)
	switch {
	case i < 0:
		return 0, 0, false, invalid("a coefficient that is no code")
	case i < extended:
		if last = i >= plainLast; last {
			i -= plainLast
		}
		switch {
		case i < 16:
			return i, 0, last, nil
		case i < 20:
			return i - 16, 1, last, nil
		case i < 22:
			return i - 20, 2, last, nil
		}
		return 0, 3, last, nil
	case i < mixed:
		e := &x8Extended[i-extended]
		run, level = int(e.run), int(e.level)
		if more := r.Int(uint(e.bits)); e.toRun {
			run += more
		} else {
			level += more
		}
		return run, level, i >= extendedLast, nil
	case i < raw:
		m := x8Mixed[r.Read(5)]
		return int(m >> 4), int(m & 0xf), i&1 == 0, nil
	}
	const runBits = 6
	levelBits := uint(7)
	if i&1 != 0 {
		levelBits = 4
	}
	level = r.Int(levelBits)
	return r.Int(runBits), level, r.Flag(), nil
}

// x8DCs are the lowest DC coefficients of each code.
var x8DCs = [17]uint8{0, 1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193}

// readDC reads the DC coefficient of a block and whether it is alone.
func (p *x8Picture) readDC(kind int) (dc int, alone bool, err error) {
	r := p.r
	if p.dc[kind] == nil {
		p.dc[kind] = p.t.x8DC[p.fine][r.Read(3)]
	}
	i := p.dc[kind].read(r)
	if i == noCode {
		return 0, false, invalid("a DC coefficient that is no code")
	}
	if alone = i >= len(x8DCs); alone {
		i -= len(x8DCs)
	}
	if i == 0 {
		return 0, alone, nil
	}
	bits := (i + 1) / 2
	if bits > 1 {
		bits--
	}
	more := r.Int(uint(bits))
	dc = int(x8DCs[i]) + more>>1
	if more&1 != 0 {
		dc = -dc
	}
	return dc, alone, nil
}

// x8Weights scale the coefficients of a block by their index, in units of
// 1<<8.
var x8Weights = [blockCoefs]int16{
	256, 256, 256, 256, 256, 256, 259, 262,
	265, 269, 272, 275, 278, 282, 285, 288,
	292, 295, 299, 303, 306, 310, 314, 317,
	321, 325, 329, 333, 337, 341, 345, 349,
	353, 358, 362, 366, 371, 375, 379, 384,
	389, 393, 398, 403, 408, 413, 417, 422,
	428, 433, 438, 443, 448, 454, 459, 465,
	470, 476, 482, 488, 493, 499, 505, 511,
}

// x8Scans are the orders of coefficients by direction.
var x8Scans = [12]*[blockCoefs]uint8{
	&wmvInterScan, &wmvVerticalScan, &wmvInterScan, &wmvHorizontalScan,
	&wmvHorizontalScan, &wmvHorizontalScan, &wmvInterScan, &wmvVerticalScan,
	&wmvVerticalScan, &wmvInterScan, &wmvHorizontalScan, &wmvVerticalScan,
}

// readACs reads the coefficients behind the DC and returns how many there
// are.
func (p *x8Picture) readACs(chroma bool) (int, error) {
	kind, expected, weighs := acChroma, blockCoefs, p.weighs
	if !chroma {
		weighs = weighs && p.coded >= 3
		switch {
		case p.coded > 4:
			kind = acDirected
		case p.run > 1:
			kind, expected = acExpected, p.run
		default:
			kind = acRest
		}
	}
	codes := p.acCodes(kind)
	scan := x8Scans[p.orientation]
	at := 0
	for n := 1; ; n++ {
		if n >= expected {
			codes = p.acCodes(acRest)
		}
		run, level, last, err := p.readAC(codes)
		if err != nil {
			return 0, err
		}
		if at += run + 1; at >= blockCoefs {
			return 0, invalid("coefficient %d", at)
		}
		level = 2*(level+1)*p.quant + ((p.quant - 1) | 1)
		if p.r.Flag() {
			level = -level
		}
		if weighs {
			level = level * int(x8Weights[at]) >> 8
		}
		p.block[scan[at]] = int16(level)
		if last {
			return n, nil
		}
	}
}

// readBlock reads a block and puts its samples at an index of a plane.
func (p *x8Picture) readBlock(pl *plane, at int, chroma bool) error {
	kind, quant, inverse := dcAlone, p.quant, p.inverse
	switch {
	case chroma:
		kind, quant, inverse = dcChroma, p.chromaQuant, p.chromaInverse
	case p.run > 0:
		kind = dcFirst
	}
	dc, alone, err := p.readDC(kind)
	if err != nil {
		return err
	}
	dst := pl.pix[at:]
	n, empty := 0, alone && dc == 0
	clear(p.block[:])
	if !alone {
		if n, err = p.readACs(chroma); err != nil {
			return err
		}
	}
	if alone && p.flat && abs(dc) <= 1 {
		dc += (p.flatDC*inverse + 1<<12) >> 13
		put(dst, pl.stride, int32((dc*quant+4)>>3))
		empty = false
	} else {
		p.reconstruct(dst, pl.stride, dc, quant, empty)
	}
	if !chroma {
		b := &p.rows[p.y&1][p.x]
		b.run, b.toward = uint8(n), 0
		switch p.orientation {
		case x8Above:
			b.toward = 1
		case x8Left:
			b.toward = 2
		}
	}
	if p.filters {
		p.filterEdges(pl, at, empty)
	}
	return nil
}

// filterEdges smooths the edges above and left of a block, but for one an
// empty block's prediction went straight on over.
func (p *x8Picture) filterEdges(pl *plane, at int, empty bool) {
	goesOn := func(straight int) bool { return empty && (p.orientation == 0 || p.orientation == straight) }
	if p.edges&edgeTop == 0 && !goesOn(x8Above) {
		x8Smooth(pl.pix, at, pl.stride, 1, p.quant)
	}
	if p.edges&edgeLeft == 0 && !goesOn(x8Left) {
		x8Smooth(pl.pix, at, 1, pl.stride, p.quant)
	}
}

// reconstruct puts the prediction of a block and adds what was read.
func (p *x8Picture) reconstruct(dst []uint8, stride, dc, quant int, empty bool) {
	p.block[0] = int16(dc * quant)
	if abs(dc) > 1 && p.edges&(edgeLeft|edgeTop) != edgeLeft|edgeTop {
		for _, s := range slopesOf(p.orientation) {
			s.level(&p.block, int(p.block[0]))
		}
	}
	if p.flat {
		put(dst, stride, int32(p.flatDC))
	} else {
		x8Predictions[p.orientation](&p.around, dst, stride)
	}
	if !empty {
		wmv2Block(&p.block)
		addBlock(dst, stride, &p.block)
	}
}

// slope is a share of the DC coefficient, in units of 1<<16, that is taken
// from the coefficients less and added to those of more.
type slope struct {
	share      int
	less, more []uint8
}

func (s *slope) level(b *[blockCoefs]int16, dc int) {
	v := int16((s.share*dc + 1<<15) >> 16)
	for _, i := range s.less {
		b[i] -= v
	}
	for _, i := range s.more {
		b[i] += v
	}
}

// What a DC coefficient changes the AC ones by, so that a step in brightness
// from the samples around a block becomes a slope: where the prediction is
// from both sides, from above, and from the left.
var (
	slopesBoth = [...]slope{
		{share: 3811, less: []uint8{1, 8}},
		{share: 487, less: []uint8{2, 16}},
		{share: 506, less: []uint8{3, 24}},
		{share: 135, less: []uint8{4, 32}, more: []uint8{10, 17, 11, 25}},
		{share: 173, less: []uint8{5, 40}},
		{share: 61, less: []uint8{6, 48}, more: []uint8{13, 41}},
		{share: 42, less: []uint8{7, 56}, more: []uint8{12, 33, 36}},
		{share: 1084, more: []uint8{9}},
	}
	slopesAbove = [...]slope{
		{share: 6269, less: []uint8{8}},
		{share: 708, less: []uint8{24}},
		{share: 172, less: []uint8{40}},
		{share: 73, less: []uint8{56}},
	}
	slopesLeft = [...]slope{
		{share: 6269, less: []uint8{1}},
		{share: 708, less: []uint8{3}},
		{share: 172, less: []uint8{5}},
		{share: 73, less: []uint8{7}},
	}
)

func slopesOf(orientation int) []slope {
	switch orientation {
	case 0, 5, 6, 7:
		return slopesBoth[:]
	case 3, 4, 11:
		return slopesAbove[:]
	case 8, 9, 10:
		return slopesLeft[:]
	}
	return nil
}
