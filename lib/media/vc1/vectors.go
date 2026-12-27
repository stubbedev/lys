package vc1

import "math/bits"

// difference is what the code of a motion vector difference says: the
// difference, whether the block is intra instead, and whether it has
// coefficients.
type difference struct {
	x, y  int
	intra bool
	more  bool
}

const (
	// The symbols of a difference's code: from vectorMore on the block
	// has coefficients, vectorWhole is a difference coded whole, and
	// vectorIntra an intra block.
	vectorMore  = 37
	vectorWhole = 35
	vectorIntra = 36
	vectorSizes = 6
	// hybridLimit is how far the predictor lies from a candidate before
	// the bitstream picks one.
	hybridLimit = 32
	// qmb and qblock are a macroblock's and a block's size in quarter
	// samples.
	qmb    = mbSize * 4
	qblock = blockSize * 4
)

// The sizes and offsets of a difference's components (figure 50).
var (
	vectorBits    = [vectorSizes]uint{0, 2, 3, 4, 5, 8}
	vectorOffsets = [vectorSizes]int{0, 1, 3, 7, 15, 31}
)

// readDifference reads a motion vector difference of a progressive
// picture (8.3.5.2.1), in quarter samples.
func (p *picture) readDifference() difference {
	r := &p.r
	var d difference
	halved := uint(0)
	if p.h.mode.half() {
		halved = 1
	}
	i := int(p.t.mv[p.h.mvTable].read(r)) + 1
	if i >= vectorMore {
		d.more = true
		i -= vectorMore
	}
	switch i {
	case vectorWhole:
		d.x = r.Int(p.h.reach.bitsX - halved)
		d.y = r.Int(p.h.reach.bitsY - halved)
	case vectorIntra:
		d.intra = true
	default:
		d.x = p.readComponent(i%vectorSizes, halved)
		d.y = p.readComponent(i/vectorSizes, halved)
	}
	d.x <<= halved
	d.y <<= halved
	return d
}

func (p *picture) readComponent(size int, halved uint) int {
	n := vectorBits[size]
	if size == vectorSizes-1 {
		n -= halved
	}
	v := p.r.Int(n)
	m := v>>1 + vectorOffsets[size]
	if v&1 != 0 {
		return -m
	}
	return m
}

// add is a predictor plus a difference, wrapped into the picture's range.
func (p *picture) add(d difference, v vector) vector {
	return vector{wrap(int(v.x)+d.x, p.h.reach.bitsX), wrap(int(v.y)+d.y, p.h.reach.bitsY)}
}

// wrap is v smod half the range bits spans.
func wrap(v int, bits uint) int16 {
	half := 1 << (bits - 1)
	return int16((v+half)&(2*half-1) - half) //nolint:gosec // at most 13 bits
}

// candidate is a vector another is predicted from: that of a block in
// the slice, if ok, which may be intra, and in a field picture may lead
// into the field of opposite parity.
type candidate struct {
	v                   vector
	ok, intra, opposite bool
}

// candidateOf is the vector of luma block b of mb in direction d.
func candidateOf(mb *macroblock, d direction, b int) candidate {
	return candidate{
		v: mb.mv[d][b], ok: true,
		intra: mb.intra>>b&1 != 0, opposite: mb.opposite[d]>>b&1 != 0,
	}
}

// candidates are the vectors a block's is predicted from: those above,
// above and to a side, and left.
type candidates struct{ a, b, c candidate }

// ofMacroblock are the candidates of the vector of a whole macroblock.
func (p *picture) ofMacroblock(x int, d direction) candidates {
	var c candidates
	if p.y > p.top {
		c.a = candidateOf(p.mb(x, p.y-1), d, 2)
		switch {
		case x+1 < p.mbw:
			c.b = candidateOf(p.mb(x+1, p.y-1), d, 2)
		case x > 0:
			c.b = candidateOf(p.mb(x-1, p.y-1), d, p.cornerBlock())
		}
	}
	if x > 0 {
		c.c = candidateOf(p.mb(x-1, p.y), d, 1)
	}
	return c
}

// cornerBlock is the block of the macroblock above and left that a vector
// at the end of a row is predicted from (figures 52 and 115).
func (p *picture) cornerBlock() int {
	if p.h.coding == codedFieldInterlaced {
		return 2
	}
	return 3
}

// ofBlock are those of luma block b (figure 53). Streams from before the
// release take the block above and left of the first column from the far
// end of the row above.
func (p *picture) ofBlock(mb *macroblock, x, b int, d direction) candidates {
	own := func(b int) candidate { return candidateOf(mb, d, b) }
	switch b {
	case 2:
		return candidates{own(0), own(1), p.leftOf(x, 3, d)}
	case 3:
		return candidates{own(1), own(0), own(2)}
	}
	c := candidates{c: p.leftOf(x, 1, d)}
	if b == 1 {
		c.c = own(0)
	}
	if p.y == p.top {
		return c
	}
	above := func(x, b int) candidate { return candidateOf(p.mb(x, p.y-1), d, b) }
	c.a = above(x, b+2)
	switch {
	case b == 0 && x == 0 && !p.seq.released:
		c.b = above(p.mbw-1, 1)
	case b == 0 && x == 0:
		c.b = above(x, 3)
	case b == 0:
		c.b = above(x-1, 3)
	case x+1 < p.mbw:
		c.b = above(x+1, 2)
	default:
		c.b = above(x, 2)
	}
	return c
}

// leftOf is block b of the macroblock left of x.
func (p *picture) leftOf(x, b int, d direction) candidate {
	if x == 0 {
		return candidate{}
	}
	return candidateOf(p.mb(x-1, p.y), d, b)
}

// median is the preliminary predictor of figure 54.
func (p *picture) median(c *candidates) vector {
	switch {
	case c.a.ok && (p.mbw == 1 || !c.b.ok && !c.c.ok):
		return c.a.v
	case c.a.ok:
		return medianOf(c.a.v, c.b.v, c.c.v)
	case c.c.ok:
		return c.c.v
	}
	return vector{}
}

func medianOf(a, b, c vector) vector {
	return vector{median3(a.x, b.x, c.x), median3(a.y, b.y, c.y)}
}

// pullBack keeps what v leads to from (qx, qy) touching the picture: a
// block that starts no more than before before it (8.3.5.3.4).
func pullBack(v vector, qx, qy, before, spanX, spanY int) vector {
	return vector{pullIn(int(v.x), qx, before, spanX), pullIn(int(v.y), qy, before, spanY)}
}

func pullIn(v, at, before, span int) int16 {
	return int16(max(-before, min(at+v, span-4)) - at) //nolint:gosec // within the picture
}

// hybrid lets the bitstream pick the candidate above or the one left where
// the predictor is farther than limit from either (8.3.5.3.5).
func (p *picture) hybrid(v vector, a, c candidate, limit int) vector {
	if !a.ok || !c.ok || distance(v, a.v) <= limit && distance(v, c.v) <= limit {
		return v
	}
	if p.r.Flag() {
		return a.v
	}
	return c.v
}

func distance(a, b vector) int {
	return abs(int(a.x)-int(b.x)) + abs(int(a.y)-int(b.y))
}

// predictForward is the predictor of the vector of a P macroblock.
func (p *picture) predictForward(x int) vector {
	c := p.ofMacroblock(x, forward)
	v := pullBack(p.median(&c), x*qmb, p.y*qmb, qmb-4, p.mbw*qmb, p.mbh*qmb)
	return p.hybrid(v, c.a, c.c, hybridLimit)
}

// predictBlock is that of luma block b.
func (p *picture) predictBlock(mb *macroblock, x, b int) vector {
	c := p.ofBlock(mb, x, b, forward)
	v := pullBack(p.median(&c), x*qmb+b%2*qblock, p.y*qmb+b/2*qblock, qblock-4, p.mbw*qmb, p.mbh*qmb)
	return p.hybrid(v, c.a, c.c, hybridLimit)
}

// predictOf is that of a B macroblock in direction d (8.4.5.8). The Main
// profile measures its place in halves.
func (p *picture) predictOf(x int, d direction) vector {
	c := p.ofMacroblock(x, d)
	unit := qmb
	if p.seq.profile != profileAdvanced {
		unit = qblock
	}
	return pullBack(p.median(&c), x*unit, p.y*unit, unit-4, p.mbw*unit, p.mbh*unit)
}

// predictBidirectional sets both vectors of a B macroblock that is not
// direct: those it uses from their predictors and differences, d the
// first coded and second the forward one of an interpolated macroblock,
// and the other as if it were direct (8.4.5.6.1).
func (p *picture) predictBidirectional(mb *macroblock, x int, scaled [2]vector, d, second difference) {
	ahead, back := scaled[forward], scaled[backward]
	switch mb.uses {
	case usesForward:
		ahead = p.add(d, p.predictOf(x, forward))
	case usesBackward:
		back = p.add(d, p.predictOf(x, backward))
	default:
		ahead = p.add(second, p.predictOf(x, forward))
		back = p.add(d, p.predictOf(x, backward))
	}
	p.setVector(mb, forward, ahead)
	p.setVector(mb, backward, back)
}

// oneVector is the one vector the chroma of a macroblock has and a B
// picture scales from it, and whether it leads into the field of opposite
// parity: of the inter luma blocks' the median, or the mean of two, and
// none for fewer (figure 57). Of those of a field picture the more that
// lead into the same field count, two of two being the same parity's
// (figures 123 and 125).
func (mb *macroblock) oneVector(d direction) (v vector, opposite, ok bool) {
	if !mb.four {
		return mb.mv[d][0], mb.opposite[d]&1 != 0, mb.intra == 0
	}
	picked := ^mb.intra & lumaMask
	if other := mb.opposite[d] & lumaMask; bits.OnesCount8(other) > bits.OnesCount8(picked&^other) {
		picked, opposite = other, true
	} else {
		picked &^= other
	}
	var m [lumaBlocks]vector
	n := 0
	for b, v := range mb.mv[d] {
		if picked>>b&1 != 0 {
			m[n] = v
			n++
		}
	}
	switch n {
	case 4:
		v = vector{median4(m[0].x, m[1].x, m[2].x, m[3].x), median4(m[0].y, m[1].y, m[2].y, m[3].y)}
	case 3:
		v = medianOf(m[0], m[1], m[2])
	case 2:
		v = vector{mean(m[0].x, m[1].x), mean(m[0].y, m[1].y)}
	default:
		return vector{}, opposite, false
	}
	return v, opposite, true
}

func median3(a, b, c int16) int16 { return max(min(a, b), min(max(a, b), c)) }

// median4 is the mean of the two middle ones, cut towards zero.
func median4(a, b, c, d int16) int16 {
	lo, hi := min(a, b, c, d), max(a, b, c, d)
	return int16((int(a) + int(b) + int(c) + int(d) - int(lo) - int(hi)) / 2) //nolint:gosec // a mean
}

func mean(a, b int16) int16 { return int16((int(a) + int(b)) / 2) } //nolint:gosec // a mean

// scaleColocated are the direct vectors of the B macroblock at x: those
// its colocated one of the next picture gives by this one's place between
// the two (figure 69).
func (p *picture) scaleColocated(x int) [2]vector {
	co := &p.colocated[p.y*p.mbw+x]
	v, _, ok := co.oneVector(forward)
	if !ok || co.uses == 0 {
		return [2]vector{}
	}
	if p.seq.exceptions {
		v = pullForDirect(v, x, p.y, p.mbw, p.mbh)
	}
	scale := func(f int) vector {
		s := vector{p.scale(v.x, f), p.scale(v.y, f)}
		return pullBack(s, x*qmb, p.y*qmb, qmb-4, p.mbw*qmb, p.mbh*qmb)
	}
	return [2]vector{forward: scale(p.h.scale), backward: scale(p.h.scale - fractionUnit)}
}

func (p *picture) scale(v int16, f int) int16 {
	if p.h.mode.half() {
		return int16(2 * ((int(v)*f + 255) >> 9)) //nolint:gosec // no larger than v
	}
	return int16((int(v)*f + 128) >> 8) //nolint:gosec // no larger than v
}

// pullForDirect keeps the colocated vector near the picture as the Main
// profile does, in whole samples of a half-size picture (figure 68).
func pullForDirect(v vector, x, y, mbw, mbh int) vector {
	pull := func(v int16, at, n int) int16 {
		pos := at*blockSize + int(v>>2)
		switch {
		case pos < -blockSize:
			return v - int16(pos+blockSize)*4 //nolint:gosec // within the picture
		case pos > n*blockSize:
			return v - int16(pos-n*blockSize)*4 //nolint:gosec // within the picture
		}
		return v
	}
	return vector{pull(v.x, x, mbw), pull(v.y, y, mbh)}
}

// setChroma derives the chroma vectors of the macroblock at x from its
// luma ones.
func (p *picture) setChroma(mb *macroblock, x int) {
	for d := range mb.chroma {
		if mb.uses>>d&1 == 0 {
			continue
		}
		v, opposite, _ := mb.oneVector(direction(d))
		if opposite {
			mb.opposite[d] |= chromaOpposite
		}
		v = chromaVector(v.quarters(p.halves), p.seq.fastUVMC)
		mb.chroma[d] = p.within(v, x*chromaSize, p.y*chromaSize, chromaSize)
	}
}

// quarters is a vector in quarter samples, halves being whether it is in
// half ones.
func (v vector) quarters(halves bool) vector {
	if halves {
		return vector{2 * v.x, 2 * v.y}
	}
	return v
}

// within keeps where v leads to from (x, y) within a macroblock, size
// samples in its plane, of the picture, as the Simple and Main profiles do
// (figures 61 and 62).
func (p *picture) within(v vector, x, y, size int) vector {
	if p.seq.profile == profileAdvanced {
		return v
	}
	pull := func(v int16, at, n int) int16 {
		to := min(max(at+int(v>>2), -size), n*size)
		return int16(to-at)<<2 | v&quarterMask //nolint:gosec // within the picture
	}
	return vector{pull(v.x, x, p.mbw), pull(v.y, y, p.mbh)}
}
