package vc1

import (
	"math"
	"math/bits"
	"slices"
)

const (
	mbSize      = 16
	blockSize   = 8
	blockCoefs  = blockSize * blockSize
	blocksPerMB = 6
	lumaBlocks  = 4
	lumaMask    = 1<<lumaBlocks - 1
	chromaMask  = allBlocks &^ lumaMask
	allBlocks   = 1<<blocksPerMB - 1
)

// intraEdge is what an intra block leaves for the prediction of those
// right of it and below: its quantized DC, first row and first column.
type intraEdge struct {
	dc  int16
	row [blockSize - 1]int16
	col [blockSize - 1]int16
}

// dcStep is DCStepSize (8.1.3.3).
func dcStep(mquant int) int {
	switch {
	case mquant <= 2:
		return 2 * mquant
	case mquant <= 4:
		return blockSize
	}
	return mquant/2 + 6
}

// rescale turns a coefficient quantized by the step from into one of the
// step to (8.1.3.9).
func rescale(v int16, from, to int) int16 {
	const shift = 18
	scale := (1<<shift + to/2) / to
	return int16((int(v)*from*scale + 1<<(shift-1)) >> shift) //nolint:gosec // a coefficient has 12 bits
}

// newBlock appends a block of zero coefficients to the picture's.
func (p *picture) newBlock() *[blockCoefs]int16 {
	n := len(p.coefs)
	p.coefs = slices.Grow(p.coefs, blockCoefs)[:n+blockCoefs]
	b := (*[blockCoefs]int16)(p.coefs[n:])
	clear(b[:])
	return b
}

// coefficient reads the next coefficient of a block (8.1.3.4).
func (p *picture) coefficient(set *acSet) (run, level int, last bool) {
	r := &p.r
	e, ok := set.vlc.lookup(r)
	if !ok {
		p.fail(invalid("bits that are no AC code"))
		return 0, 0, true
	}
	if e != 1<<acEscapeShift {
		run, level, last = int(e&acRunMask), int(e>>acLevelShift&acLevelMask), e>>acLastShift != 0
		if r.Flag() {
			level = -level
		}
		return run, level, last
	}
	if r.Peek(2) == 0 {
		r.Skip(2)
		return p.escaped()
	}
	byLevel := r.Flag()
	if !byLevel {
		r.Skip(1)
	}
	e, ok = set.vlc.lookup(r)
	if !ok || e == 1<<acEscapeShift {
		p.fail(invalid("an escape within an AC escape"))
		return 0, 0, true
	}
	run, level = int(e&acRunMask), int(e>>acLevelShift&acLevelMask)
	l := e >> acLastShift & 1
	if byLevel {
		level += int(set.deltaLevel[l][run])
	} else {
		run += int(set.deltaRun[l][level]) + 1
	}
	if r.Flag() {
		level = -level
	}
	return run, level, l != 0
}

// escaped reads a coefficient of escape mode 3, whose field sizes the
// slice's first states.
func (p *picture) escaped() (run, level int, last bool) {
	r := &p.r
	last = r.Flag()
	if p.levelBits == 0 {
		p.levelBits = p.readLevelSize()
		p.runBits = 3 + uint(r.Read(2))
	}
	run = r.Int(p.runBits)
	negative := r.Flag()
	level = r.Int(p.levelBits)
	if negative {
		level = -level
	}
	return run, level, last
}

// readLevelSize reads ESCLVLSZ (tables 59 and 60).
func (p *picture) readLevelSize() uint {
	r := &p.r
	if p.h.pquant <= escapePQuant || p.h.varies {
		if n := uint(r.Read(3)); n != 0 {
			return n
		}
		return 8 + uint(r.Read(2))
	}
	n := uint(2)
	for n < 8 && !r.Flag() {
		n++
	}
	return n
}

// dequantize is 8.1.3.8 for one coefficient.
func (p *picture) dequantize(level int) int16 {
	v := level * p.quant.double
	if !p.h.uniform {
		if level >= 0 {
			v += p.quant.step
		} else {
			v -= p.quant.step
		}
	}
	return saturate(v)
}

// saturate keeps a coefficient within 16 bits. Those of conforming streams
// have 12.
func saturate(v int) int16 {
	return int16(min(max(v, math.MinInt16), math.MaxInt16))
}

// quantization is a macroblock's quantizer, MQUANT, and it in halves.
type quantization struct{ step, double int }

// quantization is the picture's quantizer, the only one to which its half
// step belongs (7.1.1.7).
func (h *header) quantization() quantization {
	return quantization{h.pquant, 2*h.pquant + h.halfStep}
}

// altered is a quantizer VOPDQUANT gives instead.
func altered(step int) quantization { return quantization{step, 2 * step} }

// setQuant makes q the macroblock's quantizer.
func (p *picture) setQuant(mb *macroblock, q quantization) {
	p.quant = q
	mb.quant, mb.double = uint8(q.step), uint8(q.double) //nolint:gosec // at most 63
}

// neighbours are the intra blocks above and left of a block and the one
// between, nil where there is none to predict from.
type neighbours struct {
	above, corner, left    *intraEdge
	aboveMB, cornerMB, lMB *macroblock
}

// neighbours finds what block b of the macroblock at x predicts from: the
// intra blocks beside it in the slice.
func (p *picture) neighbours(mb *macroblock, x, b int) neighbours {
	var n neighbours
	row, up := p.edgeRows[p.y&1], p.edgeRows[p.y&1^1]
	at := x * blocksPerMB
	aboveOK, leftOK := p.y > p.top, x > 0
	find := func(m *macroblock, rows []intraEdge, at, b int) (*intraEdge, *macroblock) {
		if m.intra>>b&1 == 0 {
			return nil, nil
		}
		return &rows[at+b], m
	}
	below, right := 2, 1
	if b >= lumaBlocks {
		below, right = 0, 0
	}
	inBottom, inRight := b < lumaBlocks && b&2 != 0, b < lumaBlocks && b&1 != 0
	switch {
	case inBottom:
		n.above, n.aboveMB = find(mb, row, at, b-2)
	case aboveOK:
		n.above, n.aboveMB = find(p.mb(x, p.y-1), up, at, b+below)
	}
	switch {
	case inRight:
		n.left, n.lMB = find(mb, row, at, b-1)
	case leftOK:
		n.left, n.lMB = find(p.mb(x-1, p.y), row, at-blocksPerMB, b+right)
	}
	switch {
	case inBottom && inRight:
		n.corner, n.cornerMB = find(mb, row, at, 0)
	case inBottom && leftOK:
		n.corner, n.cornerMB = find(p.mb(x-1, p.y), row, at-blocksPerMB, 1)
	case inRight && aboveOK:
		n.corner, n.cornerMB = find(p.mb(x, p.y-1), up, at, 2)
	case !inBottom && !inRight && aboveOK && leftOK:
		n.corner, n.cornerMB = find(p.mb(x-1, p.y-1), up, at-blocksPerMB, b+below+right)
	}
	return n
}

// dcOf is a neighbour's DC in the current macroblock's quantizer.
func dcOf(e *intraEdge, from, mb *macroblock) int {
	if from.quant != mb.quant {
		return int(rescale(e.dc, dcStep(int(from.quant)), dcStep(int(mb.quant))))
	}
	return int(e.dc)
}

// predictDC picks the DC predictor of a block and the side it is on
// (8.1.3.2).
func (p *picture) predictDC(n *neighbours, mb *macroblock) (dc int, above bool) {
	if p.h.typ.intra() && p.seq.profile != profileAdvanced {
		step := dcStep(p.quant.step)
		missing := (1024 + step/2) / step
		if p.h.overlap != overlapNone {
			missing = 0
		}
		a, b, c := missing, missing, missing
		if n.above != nil {
			a = int(n.above.dc)
		}
		if n.corner != nil {
			b = int(n.corner.dc)
		}
		if n.left != nil {
			c = int(n.left.dc)
		}
		if abs(b-a) <= abs(b-c) {
			return c, false
		}
		return a, true
	}
	switch {
	case n.above != nil && n.left != nil:
		a, b, c := dcOf(n.above, n.aboveMB, mb), 0, dcOf(n.left, n.lMB, mb)
		if n.corner != nil {
			b = dcOf(n.corner, n.cornerMB, mb)
		}
		if abs(b-a) <= abs(b-c) {
			return c, false
		}
		return a, true
	case n.above != nil:
		return dcOf(n.above, n.aboveMB, mb), true
	case n.left != nil:
		return dcOf(n.left, n.lMB, mb), false
	}
	return 0, false
}

// readDC reads a DC difference (figure 37).
func (p *picture) readDC(chroma int) int {
	r := &p.r
	v := int(p.t.dc[p.h.dcTable+chroma].read(r))
	if v == 0 {
		return 0
	}
	fine := uint(max(0, 3-p.quant.step))
	if v == len(dcDiff[0])-1 {
		v = r.Int(8 + fine)
	} else if fine != 0 {
		v = v<<fine + r.Int(fine) - (1<<fine - 1)
	}
	if r.Flag() {
		return -v
	}
	return v
}

// intraBlock reads block b of the macroblock at x and predicts it, its
// coefficients those of the inverse transform.
func (p *picture) intraBlock(mb *macroblock, x, b int, acPred bool) {
	chroma := b / lumaBlocks
	set := &p.t.ac[p.h.lumaSet]
	if chroma != 0 {
		set = &p.t.ac[p.h.chromaSet]
	}
	n := p.neighbours(mb, x, b)
	diff := p.readDC(chroma)
	dc, above := p.predictDC(&n, mb)
	dc += diff
	c := p.newBlock()
	if mb.coded>>b&1 != 0 {
		scan := p.intraScan(acPred, above, n.above != nil || n.left != nil)
		for i := 1; ; i++ {
			run, level, last := p.coefficient(set)
			if i += run; i >= blockCoefs {
				p.fail(invalid("a run of coefficients past its block"))
				return
			}
			c[scan[i]] = int16(level) //nolint:gosec // at most 11 bits and a sign
			if last {
				break
			}
		}
	}
	if acPred {
		if above && n.above != nil {
			for i, v := range n.above.row {
				c[i+1] += acOf(v, n.aboveMB, mb)
			}
		} else if !above && n.left != nil {
			for i, v := range n.left.col {
				c[(i+1)*blockSize] += acOf(v, n.lMB, mb)
			}
		}
	}
	e := &p.edgeRows[p.y&1][x*blocksPerMB+b]
	e.dc = int16(dc) //nolint:gosec // a DC has 12 bits
	copy(e.row[:], c[1:blockSize])
	for i := range e.col {
		e.col[i] = c[(i+1)*blockSize]
	}
	ac := false
	for i, v := range c {
		if v != 0 {
			c[i] = p.dequantize(int(v))
			ac = true
		}
	}
	c[0] = saturate(dc * dcStep(p.quant.step))
	if !ac {
		mb.flat |= 1 << b
	}
}

// acOf is a neighbour's AC coefficient in the current macroblock's
// quantizer.
func acOf(v int16, from, mb *macroblock) int16 {
	if from.double != mb.double && v != 0 {
		return rescale(v, int(from.double)-1, int(mb.double)-1)
	}
	return v
}

// intraScan is the scan of an intra block predicted from above or the
// left, or from neither if not predicted (8.1.3.6, 8.3.6.1.5 and 10.5.2).
func (p *picture) intraScan(acPred, above, predicted bool) *[blockCoefs]uint8 {
	switch {
	case p.h.coding == codedFrameInterlaced && (!acPred || !predicted):
		return &scan8x8Interlaced
	case p.h.coding != codedFrameInterlaced && !p.h.typ.intra():
		return p.scans.s8x8
	case !acPred:
		return &scanIntraNormal
	case above:
		return &scanIntraHorizontal
	}
	return &scanIntraVertical
}

// scans are those of the inter transforms by shape.
type scans struct {
	s8x8 *[blockCoefs]uint8
	s8x4 *[blockCoefs / 2]uint8
	s4x8 *[blockCoefs / 2]uint8
	s4x4 *[blockCoefs / 4]uint8
}

var (
	mainScans       = scans{&scan8x8, &scan8x4Main, &scan4x8Main, &scan4x4}
	advancedScans   = scans{&scan8x8, &scan8x4, &scan4x8, &scan4x4}
	interlacedScans = scans{&scan8x8Interlaced, &scan8x4Interlaced, &scan4x8Interlaced, &scan4x4Interlaced}
)

// subBlock reads the coefficients of one transform into c, from the place
// at on: scan runs over a raster 1<<wide coefficients wide.
func (p *picture) subBlock(c *[blockCoefs]int16, scan []uint8, at int, wide uint) (flat bool) {
	set := &p.t.ac[p.h.chromaSet]
	flat = true
	for i := 0; ; i++ {
		run, level, last := p.coefficient(set)
		if i += run; i >= len(scan) {
			p.fail(invalid("a run of coefficients past its transform"))
			return flat
		}
		s := int(scan[i])
		flat = flat && s == 0
		c[(at+s>>wide*blockSize+s&(1<<wide-1))&(blockCoefs-1)] = p.dequantize(level)
		if last {
			return flat
		}
	}
}

// The widths of transforms, as powers of two.
const (
	wide4 = 2
	wide8 = 3
)

// interBlock reads the residual of block b, whose transform t is.
func (p *picture) interBlock(mb *macroblock, b int, t transform) {
	mb.transforms[b] = t
	c := p.newBlock()
	switch t.shape() {
	case transform8x8:
		if p.subBlock(c, p.scans.s8x8[:], 0, wide8) {
			mb.flat |= 1 << b
		}
	case transform8x4:
		if t&quadsTop != 0 {
			p.subBlock(c, p.scans.s8x4[:], 0, wide8)
		}
		if t&quadsBottom != 0 {
			p.subBlock(c, p.scans.s8x4[:], blockCoefs/2, wide8)
		}
	case transform4x8:
		if t&quadsLeft != 0 {
			p.subBlock(c, p.scans.s4x8[:], 0, wide4)
		}
		if t&quadsRight != 0 {
			p.subBlock(c, p.scans.s4x8[:], blockSize/2, wide4)
		}
	case transform4x4:
		for q := t & quadrants; q != 0; q &= q - 1 {
			i := bits.TrailingZeros8(uint8(q))
			p.subBlock(c, p.scans.s4x4[:], i/2*blockCoefs/2+i%2*blockSize/2, wide4)
		}
	}
}

// readPattern reads the coded quadrants of a transform whose shape is
// known (7.1.4.17).
func (p *picture) readPattern(shape transform) transform {
	r := &p.r
	first, second := quadsTop, quadsBottom
	switch shape {
	case transform8x8:
		return shape | quadrants
	case transform4x4:
		return transform(p.t.subblk[p.rate].read(r)) //nolint:gosec // 6 bits
	case transform4x8:
		first, second = quadsLeft, quadsRight
	}
	switch {
	case !r.Flag():
		return shape | quadrants
	case r.Flag():
		return shape | first
	}
	return shape | second
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
