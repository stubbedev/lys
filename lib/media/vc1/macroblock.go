package vc1

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// vector is a motion vector in quarter samples.
type vector struct{ x, y int16 }

// direction is which of a B picture's two references a vector leads into.
type direction uint8

const (
	forward direction = iota
	backward
)

// macroblock is what the bitstream says of one macroblock: how it is
// predicted, and which of its blocks have coefficients and where.
type macroblock struct {
	// mv are the vectors of its luma blocks, by direction.
	mv [2][lumaBlocks]vector
	// chroma are the vectors of its chroma blocks, by direction.
	chroma [2]vector
	// coefs is where in the picture's coefficients those of its first
	// block with any start.
	coefs int32
	// intra, coded and flat have a bit per block: whether it is intra,
	// whether it has coefficients besides an intra block's DC, and
	// whether those it has are but the DC.
	intra, coded, flat uint8
	// uses has a bit per direction it is predicted from.
	uses uint8
	// opposite has a bit per luma block and direction for vectors that
	// lead into the field of opposite parity, and chromaOpposite for the
	// chroma ones.
	opposite [2]uint8
	// four is whether its luma blocks have vectors of their own.
	four bool
	// fields is whether the vectors of an interlaced frame's macroblock
	// are those of its fields, the upper blocks' of the top one, and
	// switched whether the bottom field is predicted from the other
	// direction than uses says of the top one.
	fields, switched bool
	// fieldRows is whether its luma blocks hold every other row, the
	// upper ones the top field's (FIELDTX).
	fieldRows bool
	// overlap is whether its intra blocks are smoothed into others.
	overlap bool
	// quant is MQUANT and double the quantizer in halves.
	quant, double uint8
	// transforms are those of its inter blocks.
	transforms [blocksPerMB]transform
}

const chromaOpposite = 1 << lumaBlocks

const (
	usesForward  = 1 << forward
	usesBackward = 1 << backward
)

// stored reports whether block b has coefficients in the picture's.
func (mb *macroblock) stored(b int) bool { return (mb.intra|mb.coded)>>b&1 != 0 }

// picture is one picture being read and rebuilt.
type picture struct {
	r   msb.Reader
	t   *vlcs
	seq *sequence
	h   header

	// field is which field the picture is, if one, and halves whether its
	// vectors are in half samples.
	field  field
	halves bool

	cur *frame
	// planes are those of cur, or of the picture's field of it.
	planes [3]plane
	// refs are the frames it is predicted from, by direction and the
	// parity of the row.
	refs [2][2]*frame
	// scales are how vectors between fields scale by direction, and
	// zonedOpposite whether those to the opposite one take the zones.
	scales        [2]*fieldScale
	zonedOpposite [2]bool
	mbw, mbh      int
	mbs           []macroblock
	// colocated are the macroblocks of the picture a B picture's backward
	// reference is, whose vectors its direct ones are scaled from.
	colocated []macroblock
	// colocatedHalves is whether their vectors are in half samples.
	colocatedHalves bool

	coefs []int16
	// edgeRows are the intra blocks' edges of this row of macroblocks and
	// the one above, by the row's parity.
	edgeRows [2][]intraEdge
	// top is the slice's first row, y the row being read. sliceTop marks
	// the rows slices start at.
	top, y   int
	sliceTop []bool

	quant              quantization
	rate               int
	levelBits, runBits uint
	scans              *scans
	err                error
}

// field is one of the two fields of a frame, or the whole of it.
type field struct {
	// second is whether it is the second one coded, and bottom whether
	// its rows are the odd ones.
	second, bottom bool
}

func (f field) parity() int {
	if f.bottom {
		return 1
	}
	return 0
}

func (p *picture) mb(x, y int) *macroblock { return &p.mbs[y*p.mbw+x] }

// fail makes err the picture's unless it already has one.
func (p *picture) fail(err error) {
	if p.err == nil {
		p.err = err
	}
}

// begin readies the picture whose header has been read to be decoded into
// f.
func (p *picture) begin(f *frame, half field) {
	p.cur, p.err, p.field = f, nil, half
	p.planes = f.planes
	p.mbs = f.mbs[half.parity()]
	p.mbw, p.mbh = p.h.macroblocks(p.seq)
	p.mbs = p.mbs[:p.mbw*p.mbh]
	p.halves = false
	if p.h.coding == codedFieldInterlaced {
		for i := range p.planes {
			pl := &p.planes[i]
			pl.pix = pl.pix[half.parity()*pl.stride:]
			pl.stride *= 2
		}
		p.halves = !p.h.typ.intra() && p.h.mode.half()
		f.halves[half.parity()] = p.halves
	}
	p.coefs = p.coefs[:0]
	p.sliceTop = grow(p.sliceTop, p.mbh)
	clear(p.sliceTop)
	for i := range p.edgeRows {
		p.edgeRows[i] = grow(p.edgeRows[i], p.mbw*blocksPerMB)
	}
	p.scans = &mainScans
	switch {
	case p.h.coding != codedProgressive:
		p.scans = &interlacedScans
	case p.seq.profile == profileAdvanced:
		p.scans = &advancedScans
	}
	if !p.h.typ.intra() {
		p.setFieldScales()
	}
}

const sliceAddressBits = 9

// read reads the picture's macroblocks, the first of them behind its
// header and the rest in slices, if any. The rows of a second field are
// counted on from those of the first.
func (p *picture) read(slices []unit) error {
	first := 0
	if p.field.second {
		first = p.mbh
	}
	y := 0
	for {
		end := p.mbh
		if len(slices) > 0 {
			var r msb.Reader
			r.Reset(slices[0].data)
			if end = r.Int(sliceAddressBits) - first; end <= y || end >= p.mbh {
				return invalid("a slice at row %d of %d", end, p.mbh)
			}
		}
		if err := p.readRows(y, end); err != nil {
			return err
		}
		if len(slices) == 0 {
			return nil
		}
		p.r.Reset(slices[0].data)
		p.r.Skip(sliceAddressBits)
		if p.r.Flag() {
			if err := p.repeatHeader(); err != nil {
				return err
			}
		}
		y, slices = end, slices[1:]
	}
}

// repeatHeader reads the header again that a slice may repeat.
func (p *picture) repeatHeader() error {
	typ, coding := p.h.typ, p.h.coding
	err := p.h.readAdvanced(&p.r, p.t, p.seq)
	if err == nil && p.h.coding == codedFieldInterlaced {
		err = p.h.readField(&p.r, p.t, p.seq, p.field)
	}
	if err == nil && (p.h.typ != typ || p.h.coding != coding) {
		err = invalid("a slice of another picture")
	}
	return err
}

// startSlice resets what does not carry from one slice into the next.
func (p *picture) startSlice(y int) {
	p.top = y
	p.sliceTop[y] = true
	p.levelBits, p.runBits = 0, 0
	p.rate = rateClass(p.h.pquant)
}

// readRows reads the macroblocks of the rows from y to end.
func (p *picture) readRows(y, end int) error {
	p.startSlice(y)
	markers := p.seq.syncMarker && p.h.typ.anchor()
	for ; y < end; y++ {
		p.y = y
		for x := range p.mbw {
			if p.readMB(x); p.err != nil {
				return p.err
			}
		}
		if p.r.Overrun() {
			return invalid("macroblock row %d ends past the data", y)
		}
		if markers && y+1 < end {
			p.skipMarker()
		}
	}
	return nil
}

// readMB reads the macroblock at x of the current row.
func (p *picture) readMB(x int) {
	mb := p.mb(x, p.y)
	*mb = macroblock{coefs: int32(len(p.coefs))} //nolint:gosec // bounded by MaxPixels
	switch {
	case p.h.typ.intra():
		p.readIntraMB(mb, x)
	case p.h.coding == codedFieldInterlaced:
		p.readFieldMB(mb, x)
	case p.h.coding == codedFrameInterlaced:
		p.readFrameMB(mb, x)
	case p.h.typ == pictureB:
		p.readBidirectionalMB(mb, x)
	default:
		p.readForwardMB(mb, x)
	}
	if p.err == nil && mb.uses != 0 && !p.hasFrameVectors() {
		p.setChroma(mb, x)
	}
}

// hasFrameVectors reports whether the macroblocks have the vectors of an
// interlaced frame, whose chroma each is derived from as it is used.
func (p *picture) hasFrameVectors() bool { return p.h.coding == codedFrameInterlaced }

// skipMarker passes a sync marker and its payload where one follows a row
// (8.8).
func (p *picture) skipMarker() {
	const (
		markerBits   = 24
		longMarker   = 0xab
		shortPayload = 5 * 8
		longPayload  = 11 * 8
	)
	r := &p.r
	if r.Flag() {
		return
	}
	r.Align()
	if r.Read(markerBits) == longMarker {
		r.Skip(longPayload)
		return
	}
	r.Skip(shortPayload)
}

// quantOf is the quantizer the picture's header gives the macroblock at
// x: the alternative one at the edges it names.
func (p *picture) quantOf(x int) quantization {
	at := edges(0)
	if x == 0 {
		at |= edgeLeft
	}
	if p.y == 0 {
		at |= edgeTop
	}
	if x == p.mbw-1 {
		at |= edgeRight
	}
	if p.y == p.mbh-1 {
		at |= edgeBottom
	}
	if at&p.h.altEdges != 0 {
		return altered(p.h.altQuant)
	}
	return p.h.quantization()
}

// readQuant reads the macroblock's quantizer where each codes its own
// (figure 29).
func (p *picture) readQuant(mb *macroblock) {
	r := &p.r
	q := p.h.quantization()
	switch p.h.perMB {
	case quantNotCoded:
		return
	case quantTwoLevels:
		if r.Flag() {
			q = altered(p.h.altQuant)
		}
	case quantAnyLevel:
		if d := r.Int(3); d != quantEscape {
			q = altered(p.h.pquant + d)
		} else {
			q = altered(r.Int(5))
		}
	}
	if q.step < 1 || q.step > maxBlockQuant {
		p.fail(invalid("MQUANT %d", q.step))
		return
	}
	p.setQuant(mb, q)
}

// reverse6 turns a coded block pattern, whose highest bit is the first
// block, into a bit per block.
func reverse6(v uint32) uint8 {
	return uint8(v>>5&1 | v>>3&2 | v>>1&4 | v<<1&8 | v<<3&16 | v<<5&32) //nolint:gosec // 6 bits
}

// readIntraMB reads a macroblock of an I or BI picture (tables 27 and
// 28).
func (p *picture) readIntraMB(mb *macroblock, x int) {
	r := &p.r
	n := p.y*p.mbw + x
	mb.intra = allBlocks
	p.setQuant(mb, p.quantOf(x))
	if p.h.coding == codedFrameInterlaced {
		mb.fieldRows = p.h.fieldRows.at(r, n)
	}
	mb.coded = p.predictPattern(reverse6(p.t.cbpcyI.read(r)), x)
	mb.overlap = p.h.overlap == overlapAll
	var acPred bool
	if p.seq.profile == profileAdvanced {
		acPred = p.h.acPred.at(r, n)
		if p.h.overlap == overlapFlagged {
			mb.overlap = p.h.overlapped.at(r, n)
		}
		p.readQuant(mb)
	} else {
		acPred = r.Flag()
	}
	for b := range blocksPerMB {
		p.intraBlock(mb, x, b, acPred)
	}
}

// predictPattern undoes the prediction of an I picture's coded block
// pattern from its neighbours' (8.1.2.1).
func (p *picture) predictPattern(coded uint8, x int) uint8 {
	var left, above, corner uint8
	if x > 0 {
		left = p.mb(x-1, p.y).coded
	}
	if p.y > p.top {
		above = p.mb(x, p.y-1).coded
		if x > 0 {
			corner = p.mb(x-1, p.y-1).coded
		}
	}
	predict := func(diagonal, above, left uint8) uint8 {
		if diagonal&1 == above&1 {
			return left & 1
		}
		return above & 1
	}
	b0 := coded&1 ^ predict(corner>>3, above>>2, left>>1)
	b1 := coded>>1&1 ^ predict(above>>2, above>>3, b0)
	b2 := coded>>2&1 ^ predict(left>>1, b0, left>>3)
	b3 := coded>>3&1 ^ predict(b0, b1, b2)
	return coded&^lumaMask | b0 | b1<<1 | b2<<2 | b3<<3
}

// readForwardMB reads a macroblock of a progressive P picture (table 29).
func (p *picture) readForwardMB(mb *macroblock, x int) {
	r := &p.r
	n := p.y*p.mbw + x
	mb.uses = usesForward
	mb.four = p.h.fourMV.at(r, n)
	skipped := p.h.skipped.at(r, n)
	p.setQuant(mb, p.quantOf(x))
	switch {
	case skipped && mb.four:
		for b := range lumaBlocks {
			mb.mv[forward][b] = p.predictBlock(mb, x, b)
		}
	case skipped:
		p.setVector(mb, forward, p.predictForward(x))
	case mb.four:
		p.readFourMB(mb, x)
	default:
		p.readOneMB(mb, x)
	}
}

func (p *picture) setVector(mb *macroblock, d direction, v vector) {
	mb.mv[d] = [lumaBlocks]vector{v, v, v, v}
}

// readOneMB reads the rest of a P macroblock of one vector.
func (p *picture) readOneMB(mb *macroblock, x int) {
	r := &p.r
	d := p.readDifference()
	acPred := false
	if d.intra {
		mb.intra, mb.uses = allBlocks, 0
	} else {
		p.setVector(mb, forward, p.add(d, p.predictForward(x)))
	}
	switch {
	case d.more:
		if d.intra {
			acPred = r.Flag()
		}
		mb.coded = reverse6(p.t.cbpcyP[p.h.cbpTable].read(r))
		p.readQuant(mb)
	case d.intra:
		p.readQuant(mb)
		acPred = r.Flag()
	}
	p.readBlocks(mb, x, acPred)
}

// readFourMB reads the rest of a P macroblock of four vectors.
func (p *picture) readFourMB(mb *macroblock, x int) {
	r := &p.r
	coded := reverse6(p.t.cbpcyP[p.h.cbpTable].read(r))
	mb.coded = coded & chromaMask
	for b := range lumaBlocks {
		var d difference
		if coded>>b&1 != 0 {
			d = p.readDifference()
		}
		if d.more {
			mb.coded |= 1 << b
		}
		if d.intra {
			mb.intra |= 1 << b
			continue
		}
		mb.mv[forward][b] = p.add(d, p.predictBlock(mb, x, b))
	}
	if bits.OnesCount8(mb.intra) >= lumaBlocks-1 {
		mb.intra |= chromaMask
	}
	if mb.intra == 0 && mb.coded == 0 {
		return
	}
	p.readQuant(mb)
	acPred := false
	if p.predictsIntra(mb, x) {
		acPred = r.Flag()
	}
	p.readBlocks(mb, x, acPred)
}

// predictsIntra reports whether any intra block has an intra one above or
// to the left.
func (p *picture) predictsIntra(mb *macroblock, x int) bool {
	for b := range blocksPerMB {
		if mb.intra>>b&1 == 0 {
			continue
		}
		if n := p.neighbours(mb, x, b); n.above != nil || n.left != nil {
			return true
		}
	}
	return false
}

// readBlocks reads the transform types and the blocks of a P or B
// macroblock.
func (p *picture) readBlocks(mb *macroblock, x int, acPred bool) {
	r := &p.r
	mb.overlap = p.h.overlap == overlapAll
	shared := p.h.transform
	perBlock := false
	inter := mb.coded &^ mb.intra
	first := transform(0)
	if inter != 0 && !p.h.fixedTransform {
		first = transform(p.t.ttmb[p.rate].read(r)) //nolint:gosec // 7 bits
		perBlock = first&mbLevel == 0
		first &^= mbLevel
		shared = first.shape()
	}
	isFirst := !p.h.fixedTransform
	for b := range blocksPerMB {
		if mb.intra>>b&1 != 0 {
			p.intraBlock(mb, x, b, acPred)
			continue
		}
		if inter>>b&1 == 0 {
			continue
		}
		var t transform
		switch {
		case isFirst:
			t = first
		case perBlock:
			t = p.readBlockTransform()
		default:
			t = p.readPattern(shared)
		}
		if t == transform4x4 {
			t = p.readPattern(transform4x4)
		}
		isFirst = false
		p.interBlock(mb, b, t)
	}
}

// readBlockTransform reads TTBLK. Streams from before the release repeat
// the pattern of coded halves behind it.
func (p *picture) readBlockTransform() transform {
	t := transform(p.t.ttblk[p.rate].read(&p.r)) //nolint:gosec // 6 bits
	if s := t.shape(); !p.seq.released && (s == transform8x4 || s == transform4x8) {
		return p.readPattern(s)
	}
	return t
}

// readBidirectionalMB reads a macroblock of a progressive B picture (table
// 30).
func (p *picture) readBidirectionalMB(mb *macroblock, x int) {
	r := &p.r
	n := p.y*p.mbw + x
	direct := p.h.direct.at(r, n)
	skipped := p.h.skipped.at(r, n)
	p.setQuant(mb, p.quantOf(x))
	scaled := p.scaleColocated(x)
	var d, second difference
	if direct {
		mb.uses = usesForward | usesBackward
		p.setVector(mb, forward, scaled[forward])
		p.setVector(mb, backward, scaled[backward])
		if skipped {
			return
		}
		d.more = true
	} else {
		if !skipped {
			d = p.readDifference()
		}
		if d.intra {
			mb.intra = allBlocks
		} else {
			mb.uses = p.readUses()
			if mb.uses == usesForward|usesBackward && d.more {
				second = p.readDifference()
				if second.intra {
					p.fail(invalid("an intra macroblock's second vector"))
					return
				}
			}
			p.predictBidirectional(mb, x, scaled, d, second)
			if mb.uses == usesForward|usesBackward && d.more {
				d.more = second.more
			}
			if !d.more {
				return
			}
		}
	}
	acPred := false
	if d.more {
		if d.intra {
			acPred = r.Flag()
		}
		mb.coded = reverse6(p.t.cbpcyP[p.h.cbpTable].read(r))
		p.readQuant(mb)
	} else {
		p.readQuant(mb)
		acPred = r.Flag()
	}
	p.readBlocks(mb, x, acPred)
}

// readUses reads BMVTYPE (table 57).
func (p *picture) readUses() uint8 {
	near, far := uint8(usesForward), uint8(usesBackward)
	if p.h.late {
		near, far = far, near
	}
	switch {
	case !p.r.Flag():
		return near
	case !p.r.Flag():
		return far
	}
	return usesForward | usesBackward
}
