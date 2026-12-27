package vc1

import "math/bits"

// sampleBias is what intra blocks are coded less than their samples.
const sampleBias = 128

// chromaSize is a macroblock's size in each chroma plane.
const chromaSize = mbSize / 2

// blockAt is where block b of the macroblock at (x, y) lies in its plane.
func blockAt(b, x, y int) (component, px, py int) {
	if b < lumaBlocks {
		return 0, x*mbSize + b%2*blockSize, y*mbSize + b/2*blockSize
	}
	return b - lumaBlocks + 1, x * chromaSize, y * chromaSize
}

// lines are the samples of block b of the macroblock at (x, y) in its
// plane, from the first on, and their stride.
func (p *picture) lines(mb *macroblock, b, x, y int) ([]uint8, int) {
	component, px, py := blockAt(b, x, y)
	pl := &p.planes[component]
	if mb.fieldRows && b < lumaBlocks {
		return pl.pix[(y*mbSize+b/2)*pl.stride+px:], 2 * pl.stride
	}
	return pl.pix[py*pl.stride+px:], pl.stride
}

// residual is block b's coefficients, or its residual once inverted.
func (p *picture) residual(mb *macroblock, b int) *[blockCoefs]int16 {
	before := bits.OnesCount8((mb.intra | mb.coded) & (1<<b - 1))
	return (*[blockCoefs]int16)(p.coefs[int(mb.coefs)+before*blockCoefs:])
}

// biased is what is added to the residual of an intra block: nothing in an
// I picture of the Simple and Main profiles that is not smoothed
// (8.1.3.10).
func (p *picture) biased() int16 {
	if p.seq.profile != profileAdvanced && p.h.typ.intra() && p.h.overlap == overlapNone {
		return 0
	}
	return sampleBias
}

// rebuildRow predicts the macroblocks of row y and adds their residuals.
// The intra blocks of a picture that is smoothed stay residuals, smoothed
// across the edges between columns.
func (p *picture) rebuildRow(m *predictor, y int) {
	smoothed := p.h.overlap != overlapNone
	bias := p.biased()
	for x := range p.mbw {
		mb := p.mb(x, y)
		if mb.uses != 0 {
			p.predict(m, mb, x, y)
		}
		for b := range blocksPerMB {
			if !mb.stored(b) {
				continue
			}
			c := p.residual(mb, b)
			intra := mb.intra>>b&1 != 0
			flat := mb.flat>>b&1 != 0
			dst, stride := p.lines(mb, b, x, y)
			switch {
			case intra && smoothed:
				invert(c, transform8x8)
			case intra && flat:
				fillBlock(dst, stride, clip(int32(flat8(c[0])+bias)))
			case intra:
				invert(c, transform8x8)
				putBlock(dst, stride, c, bias)
			case flat:
				addFlat(dst, stride, int32(flat8(c[0])))
			default:
				invert(c, mb.transforms[b])
				addBlock(dst, stride, c)
			}
		}
		if smoothed && mb.intra != 0 {
			p.smoothColumns(mb, x, y)
		}
	}
}

// predict makes the prediction of a macroblock in the current frame.
func (p *picture) predict(m *predictor, mb *macroblock, x, y int) {
	var dst [3]block
	for i := range dst {
		pl := &p.planes[i]
		size := mbSize
		if i > 0 {
			size = chromaSize
		}
		dst[i] = block{dst: pl.pix[y*size*pl.stride+x*size:], stride: pl.stride, size: size}
	}
	first := forward
	if mb.uses == usesBackward {
		first = backward
	}
	for i := range dst {
		p.predictPlane(m, dst[i], mb, first, i, x, y)
		if mb.uses == usesForward|usesBackward {
			second := block{dst: m.second[:], stride: predStride, size: dst[i].size}
			p.predictPlane(m, second, mb, backward, i, x, y)
			average(dst[i], second.dst)
		}
	}
}

// predictPlane predicts one component of a macroblock.
func (p *picture) predictPlane(m *predictor, dst block, mb *macroblock, d direction, component, x, y int) {
	switch {
	case p.hasFrameVectors():
		p.predictInterlaced(m, dst, mb, d, component, x, y)
	case component > 0:
		if mb.intra>>(lumaBlocks+component-1)&1 != 0 {
			return
		}
		s, fx, fy := p.sourceOf(d, component, x*chromaSize, y*chromaSize, mb.chroma[d], mb.opposite[d]&chromaOpposite != 0)
		m.bilinear(dst, s, fx, fy, p.h.rnd)
	case mb.four:
		for b, v := range mb.mv[d] {
			if mb.intra>>b&1 != 0 {
				continue
			}
			bx, by := b%2*blockSize, b/2*blockSize
			sub := block{dst: dst.dst[by*dst.stride+bx:], stride: dst.stride, size: blockSize}
			p.predictLuma(m, sub, d, v, mb.opposite[d]>>b&1 != 0, x*mbSize+bx, y*mbSize+by)
		}
	default:
		p.predictLuma(m, dst, d, mb.mv[d][0], mb.opposite[d]&1 != 0, x*mbSize, y*mbSize)
	}
}

func (p *picture) predictLuma(m *predictor, dst block, d direction, v vector, opposite bool, x, y int) {
	s, fx, fy := p.sourceOf(d, 0, x, y, p.within(v.quarters(p.halves), x, y, mbSize), opposite)
	if p.h.mode == mvHalfBilinear {
		m.bilinear(dst, s, fx, fy, p.h.rnd)
		return
	}
	m.bicubic(dst, s, fx, fy, p.h.rnd)
}

// halfRow is how far, in quarters of a field's rows, those of the bottom
// field lie below the top one's.
const halfRow = 2

// sourceOf is where v leads to from (x, y) in the picture's plane, and the
// quarters of a sample beyond it.
func (p *picture) sourceOf(d direction, component, x, y int, v vector, opposite bool) (s source, fx, fy int) {
	vx, vy := int(v.x), int(v.y)
	s = source{ref: p.refs[d][0], component: component, step: 1}
	if p.h.coding == codedFieldInterlaced {
		parity := p.field.parity()
		if opposite {
			vy += (2*parity - 1) * halfRow
			parity ^= 1
		}
		s.ref, s.step = p.refs[d][parity], 2
		s.y = parity
	}
	s.x = x + vx>>2
	s.y += (y + vy>>2) * s.step
	return s, vx & quarterMask, vy & quarterMask
}

func fillBlock(dst []uint8, stride int, v uint8) {
	for y := range blockSize {
		*(*[blockSize]uint8)(dst[y*stride:]) = [blockSize]uint8{v, v, v, v, v, v, v, v}
	}
}

func putBlock(dst []uint8, stride int, c *[blockCoefs]int16, bias int16) {
	for y := range blockSize {
		d := (*[blockSize]uint8)(dst[y*stride:])
		s := (*[blockSize]int16)(c[y*blockSize:])
		for x := range d {
			d[x] = clip(int32(s[x] + bias))
		}
	}
}

func addBlock(dst []uint8, stride int, c *[blockCoefs]int16) {
	for y := range blockSize {
		d := (*[blockSize]uint8)(dst[y*stride:])
		s := (*[blockSize]int16)(c[y*blockSize:])
		for x := range d {
			d[x] = clip(int32(d[x]) + int32(s[x]))
		}
	}
}

func addFlat(dst []uint8, stride int, v int32) {
	if v == 0 {
		return
	}
	for y := range blockSize {
		d := (*[blockSize]uint8)(dst[y*stride:])
		for x := range d {
			d[x] = clip(int32(d[x]) + v)
		}
	}
}

// smooth is the overlap filter across an edge (8.5), a0 the sample
// farthest before it and b0 the one farthest behind, r0 and r1 its
// roundings.
func smooth(a0, a1, b1, b0 *int16, r0, r1 int32) {
	x0, x1, x2, x3 := int32(*a0), int32(*a1), int32(*b1), int32(*b0)
	*a0 = narrow((7*x0 + x3 + r0) >> 3)
	*a1 = narrow((-x0 + 7*x1 + x2 + x3 + r1) >> 3)
	*b1 = narrow((x0 + x1 + 7*x2 - x3 + r0) >> 3)
	*b0 = narrow((x0 + 7*x3 + r1) >> 3)
}

func smoothAcross(left, right *[blockCoefs]int16) {
	for y := range blockSize {
		smoothLine((*[blockSize]int16)(left[y*blockSize:]), (*[blockSize]int16)(right[y*blockSize:]), y)
	}
}

// smoothLine smooths the edge between two blocks on row y of them.
func smoothLine(left, right *[blockSize]int16, y int) {
	odd := int32(y & 1)
	smooth(&left[6], &left[7], &right[0], &right[1], 4-odd, 3+odd)
}

func smoothDown(above, below *[blockCoefs]int16) {
	const last, before = blockCoefs - blockSize, blockCoefs - 2*blockSize
	for x := 0; x < blockSize; x += 2 {
		smooth(&above[before+x], &above[last+x], &below[x], &below[blockSize+x], 4, 3)
		smooth(&above[before+x+1], &above[last+x+1], &below[x+1], &below[blockSize+x+1], 3, 4)
	}
}

// smoothColumns smooths the edges left of and within a macroblock.
func (p *picture) smoothColumns(mb *macroblock, x, y int) {
	if !mb.overlap {
		return
	}
	luma := p.smoothLuma
	if p.h.coding == codedFrameInterlaced {
		luma = p.smoothInterlacedLuma
	}
	luma(mb, 0, mb, 1)
	if x == 0 {
		return
	}
	if left := p.mb(x-1, y); left.overlap {
		luma(left, 1, mb, 0)
		p.smoothBlocks(left, 4, mb, 4, smoothAcross)
		p.smoothBlocks(left, 5, mb, 5, smoothAcross)
	}
}

// smoothLuma smooths the edge between the column of luma blocks a of m and
// the column b of n right of it.
func (p *picture) smoothLuma(m *macroblock, a int, n *macroblock, b int) {
	p.smoothBlocks(m, a, n, b, smoothAcross)
	p.smoothBlocks(m, a+2, n, b+2, smoothAcross)
}

// smoothInterlacedLuma is smoothLuma for the macroblocks of an interlaced
// frame, either of which may hold its rows by field. They meet row by row
// of the frame, and are intra as a whole.
func (p *picture) smoothInterlacedLuma(m *macroblock, a int, n *macroblock, b int) {
	if m.intra == 0 || n.intra == 0 {
		return
	}
	for y := range mbSize {
		smoothLine(p.lumaRow(m, a, y), p.lumaRow(n, b, y), y)
	}
}

// lumaRow is row y of a macroblock's residual in one of its two columns of
// luma blocks.
func (p *picture) lumaRow(mb *macroblock, col, y int) *[blockSize]int16 {
	row, line := y/blockSize, y%blockSize
	if mb.fieldRows {
		row, line = y%2, y/2
	}
	return (*[blockSize]int16)(p.residual(mb, 2*row+col)[line*blockSize:])
}

// smoothRow smooths the edges above and within the macroblocks of row y,
// once the edges between columns are.
func (p *picture) smoothRow(_ *predictor, y int) {
	for x := range p.mbw {
		mb := p.mb(x, y)
		if mb.intra == 0 || !mb.overlap {
			continue
		}
		p.smoothBlocks(mb, 0, mb, 2, smoothDown)
		p.smoothBlocks(mb, 1, mb, 3, smoothDown)
		if p.sliceTop[y] {
			continue
		}
		if above := p.mb(x, y-1); above.overlap {
			p.smoothBlocks(above, 2, mb, 0, smoothDown)
			p.smoothBlocks(above, 3, mb, 1, smoothDown)
			p.smoothBlocks(above, 4, mb, 4, smoothDown)
			p.smoothBlocks(above, 5, mb, 5, smoothDown)
		}
	}
}

func (p *picture) smoothBlocks(m *macroblock, a int, n *macroblock, b int, filter func(a, b *[blockCoefs]int16)) {
	if m.intra>>a&1 != 0 && n.intra>>b&1 != 0 {
		filter(p.residual(m, a), p.residual(n, b))
	}
}

// putRow puts the smoothed intra blocks of row y into the frame.
func (p *picture) putRow(_ *predictor, y int) {
	for x := range p.mbw {
		mb := p.mb(x, y)
		for b := range blocksPerMB {
			if mb.intra>>b&1 != 0 {
				dst, stride := p.lines(mb, b, x, y)
				putBlock(dst, stride, p.residual(mb, b), sampleBias)
			}
		}
	}
}
