package vc1

// The in-loop deblocking of 8.6, in passes over the picture that each
// work on rows of macroblocks at the same time: the horizontal edges of
// blocks, those within blocks, and then the vertical ones.

const (
	segmentSize = 4
	// filterReach is the samples each side of an edge its filter reads.
	filterReach = 4
	// decisive is the pair of samples of a segment that decides whether
	// the others are filtered.
	decisive = 2
)

// segment is four pairs of samples along an edge: at the place of the
// first behind the edge, across the step over it and along the one down
// it.
type segment struct {
	pix           []uint8
	at            int
	across, along int
}

// filter deblocks a segment (8.6.4).
func (s segment) filter(limit int32) {
	pix := s.pix[s.at-filterReach*s.across:]
	if !filterPair(pix[decisive*s.along:], s.across, limit) {
		return
	}
	filterPair(pix, s.across, limit)
	filterPair(pix[s.along:], s.across, limit)
	filterPair(pix[3*s.along:], s.across, limit)
}

func magnitude(v int32) int32 {
	m := v >> 31
	return (v ^ m) - m
}

// filterPair filters the two samples about an edge, pix starting at the
// first of the eight across it, and reports whether the rest of the
// segment is to be filtered after them (figure 82).
func filterPair(pix []uint8, across int, limit int32) bool {
	_ = pix[7*across]
	p3, p4, p5, p6 := int32(pix[2*across]), int32(pix[3*across]), int32(pix[4*across]), int32(pix[5*across])
	step := p4 - p5
	a0 := (2*(p3-p6) - 5*step + 4) >> 3
	size := magnitude(a0)
	if size >= limit {
		return false
	}
	p1, p2, p7, p8 := int32(pix[0]), int32(pix[across]), int32(pix[6*across]), int32(pix[7*across])
	a1 := magnitude((2*(p1-p4) - 5*(p2-p3) + 4) >> 3)
	a2 := magnitude((2*(p5-p8) - 5*(p6-p7) + 4) >> 3)
	a3 := min(a1, a2)
	if a3 >= size {
		return false
	}
	most := magnitude(step) >> 1
	if most == 0 {
		return false
	}
	if (a0 < 0) != (step > 0) {
		return true
	}
	d := min(5*(size-a3)>>3, most)
	if step < 0 {
		d = -d
	}
	pix[3*across] = uint8(p4 - d) //nolint:gosec // moves towards p5
	pix[4*across] = uint8(p5 + d) //nolint:gosec // moves towards p4
	return true
}

// quadsOf are the quadrants of block b that have coefficients.
func (mb *macroblock) quadsOf(b int) transform {
	if mb.coded>>b&1 == 0 {
		return 0
	}
	return mb.transforms[b] & quadrants
}

// uses4x4 reports whether block b was transformed by quadrants. One
// without coefficients counts as transformed whole.
func (mb *macroblock) uses4x4(b int) bool {
	return mb.coded>>b&1 != 0 && mb.transforms[b].shape() == transform4x4
}

// moves reports whether an edge between block a of m and block b of n is
// filtered whatever coefficients the two have: one is intra, or their
// vectors are not the same.
func (p *picture) moves(m *macroblock, a int, n *macroblock, b int) bool {
	switch {
	case m.intra>>a&1 != 0 || n.intra>>b&1 != 0:
		return true
	case a < lumaBlocks:
		return m.mv[forward][a] != n.mv[forward][b] || (m.opposite[forward]>>a^n.opposite[forward]>>b)&1 != 0
	}
	return m.chroma[forward] != n.chroma[forward] || (m.opposite[forward]^n.opposite[forward])&chromaOpposite != 0
}

// excepted reports whether the Main profile filters all of the edge
// between block a of m and block b of n nonetheless, block b being below
// it or to its right (exceptions 1 and 3 of 8.6.4.1).
func (p *picture) excepted(m *macroblock, a int, n *macroblock, b int) bool {
	return p.seq.exceptions && (!n.four && p.mbs[0].intra&1 != 0 || m.uses4x4(a) || n.uses4x4(b))
}

// The segments of an edge: bit 0 the first and bit 1 the second.
const bothSegments = 3

// down are the segments to filter between block a of m and block b of n
// below it, and across those between a and b right of it.
func (p *picture) down(m *macroblock, a int, n *macroblock, b int) transform {
	if p.h.typ != pictureP || p.moves(m, a, n, b) || p.excepted(m, a, n, b) {
		return bothSegments
	}
	return (m.quadsOf(a)>>2 | n.quadsOf(b)) & bothSegments
}

func (p *picture) across(m *macroblock, a int, n *macroblock, b int) transform {
	if p.h.typ != pictureP || p.moves(m, a, n, b) {
		return bothSegments
	}
	if p.seq.exceptions && a == 2 {
		a = 1 // exception 2 of 8.6.4.1
	}
	if p.excepted(m, a, n, b) {
		return bothSegments
	}
	return columnSegments(m.quadsOf(a)>>1 | n.quadsOf(b))
}

// columnSegments are the segments of a vertical edge whose quadrants right
// of it q has.
func columnSegments(q transform) transform {
	q &= quadsLeft
	return (q | q>>1) & bothSegments
}

// blockSegment is the first segment of the edge above block b of the
// macroblock at (x, y), or left of it.
func (p *picture) blockSegment(b, x, y int, vertical bool) segment {
	component, px, py := blockAt(b, x, y)
	pl := &p.planes[component]
	s := segment{pix: pl.pix, at: py*pl.stride + px, across: pl.stride, along: 1}
	if vertical {
		s.across, s.along = 1, pl.stride
	}
	return s
}

// filterEdge filters the segments of an edge that which has.
func (p *picture) filterEdge(s segment, which transform) {
	limit := int32(p.h.pquant) //nolint:gosec // at most 31
	if which&1 != 0 {
		s.filter(limit)
	}
	if which&2 != 0 {
		s.at += segmentSize * s.along
		s.filter(limit)
	}
}

// deblockDown filters the edges above the blocks of row y.
func (p *picture) deblockDown(_ *predictor, y int) {
	for x := range p.mbw {
		mb := p.mb(x, y)
		if !p.sliceTop[y] {
			above := p.mb(x, y-1)
			for b, a := range [...]int{0: 2, 1: 3, 4: 4, 5: 5} {
				if b == 2 || b == 3 {
					continue
				}
				p.filterEdge(p.blockSegment(b, x, y, false), p.down(above, a, mb, b))
			}
		}
		p.filterEdge(p.blockSegment(2, x, y, false), p.down(mb, 0, mb, 2))
		p.filterEdge(p.blockSegment(3, x, y, false), p.down(mb, 1, mb, 3))
	}
}

// filtersWithin reports whether the edges within blocks are filtered: in P
// pictures, and in the fields of B ones (10.10.3).
func (p *picture) filtersWithin() bool {
	return p.h.typ == pictureP || p.h.typ == pictureB && p.h.coding == codedFieldInterlaced
}

// deblockWithin filters the horizontal edges within the blocks of row y.
func (p *picture) deblockWithin(_ *predictor, y int) {
	for x := range p.mbw {
		mb := p.mb(x, y)
		for b := range blocksPerMB {
			q := mb.quadsOf(b)
			if q == 0 || mb.transforms[b]&transform8x4 == 0 {
				continue
			}
			s := p.blockSegment(b, x, y, false)
			s.at += segmentSize * s.across
			p.filterEdge(s, (q>>2|q)&bothSegments)
		}
	}
}

// deblockAcross filters the vertical edges of row y.
func (p *picture) deblockAcross(_ *predictor, y int) {
	for x := range p.mbw {
		mb := p.mb(x, y)
		if x > 0 {
			left := p.mb(x-1, y)
			for b, a := range [...]int{0: 1, 2: 3, 4: 4, 5: 5} {
				if b == 1 || b == 3 {
					continue
				}
				p.filterEdge(p.blockSegment(b, x, y, true), p.across(left, a, mb, b))
			}
		}
		p.filterEdge(p.blockSegment(1, x, y, true), p.across(mb, 0, mb, 1))
		p.filterEdge(p.blockSegment(3, x, y, true), p.across(mb, 2, mb, 3))
	}
	if !p.filtersWithin() {
		return
	}
	for x := range p.mbw {
		mb := p.mb(x, y)
		for b := range blocksPerMB {
			q := mb.quadsOf(b)
			if q == 0 || mb.transforms[b]&transform4x8 == 0 {
				continue
			}
			s := p.blockSegment(b, x, y, true)
			s.at += segmentSize * s.across
			p.filterEdge(s, columnSegments(q>>1|q))
		}
	}
}

// The rows of an interlaced frame's macroblock its horizontal edges are
// about: the first behind each in the top field, the bottom one's a row
// on (figures 153 and 155).
const (
	innerUpper = 4
	middleEdge = 8
	innerLower = 12
	lowerEdge  = mbSize
)

// filterFieldEdge filters eight samples of the edge above row of a
// component at x, in the rows of its field alone.
func (p *picture) filterFieldEdge(component, x, row int) {
	pl := &p.planes[component]
	p.filterEdge(segment{pix: pl.pix, at: row*pl.stride + x, across: 2 * pl.stride, along: 1}, bothSegments)
}

// filterFieldsEdge filters it in both.
func (p *picture) filterFieldsEdge(component, x, row int) {
	p.filterFieldEdge(component, x, row)
	p.filterFieldEdge(component, x, row+1)
}

// transformedBy reports whether block b has coefficients and was
// transformed in parts of shape, either way of 4x4 ones.
func (mb *macroblock) transformedBy(b int, shape transform) bool {
	return mb.coded>>b&1 != 0 && mb.transforms[b]&shape != 0
}

// columnsPerStep is how many columns of macroblocks are filtered together.
const columnsPerStep = 8

// deblockInterlacedDown filters the horizontal edges of some columns of
// macroblocks of an interlaced frame, down which each depends on the last.
func (p *picture) deblockInterlacedDown(_ *predictor, n int) {
	for y := range p.mbh {
		first := p.sliceTop[y]
		last := y+1 == p.mbh || p.sliceTop[y+1]
		for x := n * columnsPerStep; x < min((n+1)*columnsPerStep, p.mbw); x++ {
			mb := p.mb(x, y)
			for b := range lumaBlocks {
				p.deblockLumaDown(mb, b, x*mbSize+b%2*blockSize, y*mbSize, first, last)
			}
			for b := lumaBlocks; b < blocksPerMB; b++ {
				component, px, py := blockAt(b, x, y)
				if !first && !last && mb.transformedBy(b, transform8x4) {
					p.filterFieldsEdge(component, px, py+innerUpper)
				}
				if !last {
					p.filterFieldsEdge(component, px, py+chromaSize)
				}
			}
		}
	}
}

func (p *picture) deblockLumaDown(mb *macroblock, b, x, y int, first, last bool) {
	inner := mb.transformedBy(b, transform8x4)
	upper := b < 2
	if mb.fieldRows {
		row := y + b/2
		if inner {
			p.filterFieldEdge(0, x, row+middleEdge)
		}
		if !last {
			p.filterFieldEdge(0, x, row+lowerEdge)
		}
		return
	}
	switch {
	case upper:
		if inner && !first {
			p.filterFieldsEdge(0, x, y+innerUpper)
		}
		p.filterFieldsEdge(0, x, y+middleEdge)
	case !last:
		if inner {
			p.filterFieldsEdge(0, x, y+innerLower)
		}
		p.filterFieldsEdge(0, x, y+lowerEdge)
	}
}

// deblockInterlacedAcross filters the vertical edges of row y of an
// interlaced frame (figures 154 and 156).
func (p *picture) deblockInterlacedAcross(_ *predictor, y int) {
	for x := range p.mbw {
		mb := p.mb(x, y)
		for b := range blocksPerMB {
			component, px, py := blockAt(b, x, y)
			pl := &p.planes[component]
			s := segment{pix: pl.pix, at: py*pl.stride + px, across: 1, along: 2 * pl.stride}
			next := pl.stride
			if mb.fieldRows && b < lumaBlocks {
				s.at = (y*mbSize+b/2)*pl.stride + px
				next = blockSize * pl.stride
			}
			limit := int32(p.h.pquant) //nolint:gosec // at most 31
			filter := func(at int) {
				for i := range 2 {
					s := s
					s.at += at + i*next
					s.filter(limit)
				}
			}
			if mb.transformedBy(b, transform4x8) {
				filter(segmentSize)
			}
			if x+1 < p.mbw || b < lumaBlocks && b%2 == 0 {
				filter(blockSize)
			}
		}
	}
}
