package vc1

// Macroblocks of interlaced P and B frames (10.7.3 and 10.8.6), whose
// vectors lead anywhere in the frame or, where those of the macroblock's
// two fields are apart, from the rows of one field to those of either.

// neighbour is a macroblock vectors are predicted from, and which of its
// columns of luma blocks.
type neighbour struct {
	mb  *macroblock
	col int
}

// neighboursOf are the macroblocks left of x, above and above to a side,
// nil where there is none in the slice, with the columns next to a block
// in the column col.
func (p *picture) neighboursOf(x, col int) (left, above, side neighbour) {
	if x > 0 {
		left = neighbour{p.mb(x-1, p.y), 1}
	}
	if p.y > p.top {
		above = neighbour{p.mb(x, p.y-1), col}
		switch {
		case x+1 < p.mbw:
			side = neighbour{p.mb(x+1, p.y-1), 0}
		case x > 0:
			side = neighbour{p.mb(x-1, p.y-1), 1}
		}
	}
	return left, above, side
}

// valid are the vectors a predictor is made of, those that there are.
type valid struct {
	v [3]vector
	n int
}

func (s *valid) add(v vector) {
	s.v[s.n] = v
	s.n++
}

// addFrame adds the vector of the whole frame a neighbour has: that of its
// block in the row given, or the mean of those of its fields.
func (s *valid) addFrame(n neighbour, d direction, row int) {
	switch {
	case n.mb == nil || n.mb.intra != 0:
	case n.mb.fields:
		a, b := n.mb.mv[d][n.col], n.mb.mv[d][n.col+2]
		s.add(vector{meanUp(a.x, b.x), meanUp(a.y, b.y)})
	default:
		s.add(n.mb.mv[d][n.col+2*row])
	}
}

// addField adds the vector a neighbour has for a field: that field's, or
// of its blocks the one in the row given.
func (s *valid) addField(n neighbour, d direction, half, row int) {
	if n.mb == nil || n.mb.intra != 0 {
		return
	}
	if n.mb.fields {
		row = half
	}
	s.add(n.mb.mv[d][n.col+2*row])
}

// meanUp is the mean of the vectors of two fields (10.7.3.5.5), rounded up.
func meanUp(a, b int16) int16 { return int16((int(a) + int(b) + 1) >> 1) } //nolint:gosec // a mean

// ofFrame is the predictor of a frame's vector (figure 145).
func (s *valid) ofFrame() vector {
	if s.n < 2 {
		return s.v[0]
	}
	return medianOf(s.v[0], s.v[1], s.v[2])
}

// fieldParity is the bit of a vector's vertical part, in quarters, that
// leads it to the opposite field.
const fieldParity = 4

// ofField is that of a field's (figure 147): of the vectors that lead to
// the same field and those that lead to the opposite one, the first of
// the more, or of three alike the median.
func (s *valid) ofField() vector {
	var first [2]vector
	var count [2]int
	for _, v := range s.v[:s.n] {
		k := v.y & fieldParity / fieldParity
		if count[k] == 0 {
			first[k] = v
		}
		count[k]++
	}
	switch {
	case count[0] == len(s.v) || count[1] == len(s.v):
		return medianOf(s.v[0], s.v[1], s.v[2])
	case count[0] >= count[1]:
		return first[0]
	}
	return first[1]
}

// predictFrame is the predictor of the frame vector of luma block b, block
// 0's also being that of the whole macroblock (figures 134 to 138).
func (p *picture) predictFrame(mb *macroblock, x, b int, d direction) vector {
	var s valid
	left, above, side := p.neighboursOf(x, b%2)
	own := &mb.mv[d]
	switch b {
	case 0, 1:
		if b == 0 {
			s.addFrame(left, d, 0)
		} else {
			s.add(own[0])
		}
		s.addFrame(above, d, 1)
		s.addFrame(side, d, 1)
	case 2:
		s.addFrame(left, d, 1)
		s.add(own[0])
		s.add(own[1])
	case 3:
		s.add(own[2])
		s.add(own[0])
		s.add(own[1])
	}
	return s.ofFrame()
}

// predictHalf is that of the vector of block b of a macroblock whose
// fields' are apart, the upper blocks the top field's (figures 139 to
// 144).
func (p *picture) predictHalf(mb *macroblock, x, b int, d direction) vector {
	var s valid
	left, above, side := p.neighboursOf(x, b%2)
	half := b / 2
	if b%2 == 0 {
		s.addField(left, d, half, half)
	} else {
		s.add(mb.mv[d][b-1])
	}
	s.addField(above, d, half, 1)
	s.addField(side, d, half, 1)
	return s.ofField()
}

// readFrameVector reads the difference of a vector, if coded, and adds it
// to its predictor.
func (p *picture) readFrameVector(predicted vector, coded bool) vector {
	if !coded {
		return predicted
	}
	return p.add(p.readOneDifference(), predicted)
}

// frameMotion is how an inter macroblock of an interlaced frame moves
// (10.7.3.1).
type frameMotion uint8

const (
	motionOne frameMotion = iota
	motionFields
	motionFour
	motionFourFields
)

// frameMode is a macroblock mode of an interlaced frame, that of a skipped
// one being the zero one.
type frameMode struct {
	motion frameMotion
	intra  bool
	// moved is whether a macroblock of one vector has a difference,
	// patterned whether a coded block pattern and fieldRows its residual
	// that of its fields.
	moved, patterned, fieldRows bool
}

// The modes MBMODE codes, in the order of tables 160 to 163; tables 164 to
// 167 leave out those of four vectors.
var frameModes = [...]frameMode{
	{motion: motionOne, moved: true, patterned: true},
	{motion: motionOne, moved: true, patterned: true, fieldRows: true},
	{motion: motionOne, moved: true},
	{motion: motionOne, patterned: true},
	{motion: motionOne, patterned: true, fieldRows: true},
	{motion: motionFields, patterned: true},
	{motion: motionFields, patterned: true, fieldRows: true},
	{motion: motionFields, fieldRows: true},
	{motion: motionFour, patterned: true},
	{motion: motionFour, patterned: true, fieldRows: true},
	{motion: motionFour},
	{motion: motionFourFields, patterned: true},
	{motion: motionFourFields, patterned: true, fieldRows: true},
	{motion: motionFourFields, fieldRows: true},
	{intra: true},
}

const intraFrameMode = len(frameModes) - 1

// readFrameMode reads MBMODE of an interlaced frame.
func (p *picture) readFrameMode() frameMode {
	if p.h.mode == mvMixed {
		return frameModes[p.t.frameModeFour[p.h.modeTable].read(&p.r)]
	}
	i := int(p.t.frameModeTwo[p.h.modeTable].read(&p.r))
	if i == len(frameModeTwo[0])-1 {
		i = intraFrameMode
	}
	return frameModes[i]
}

// readFrameMB reads a macroblock of an interlaced P or B frame (tables 91
// and 92).
func (p *picture) readFrameMB(mb *macroblock, x int) {
	r := &p.r
	skipped := p.h.skipped.at(r, p.y*p.mbw+x)
	p.setQuant(mb, p.quantOf(x))
	var mode frameMode
	if !skipped {
		mode = p.readFrameMode()
	}
	mb.fieldRows = mode.fieldRows
	if mode.intra {
		mb.intra = allBlocks
		mb.fieldRows = r.Flag()
		if r.Flag() {
			p.readInterlacedPattern(mb)
		}
		acPred := r.Flag()
		p.readQuant(mb)
		p.readBlocks(mb, x, acPred)
		return
	}
	mb.fields = mode.motion == motionFields || mode.motion == motionFourFields
	mb.four = mode.motion == motionFour || mode.motion == motionFourFields
	mb.uses = usesForward
	direct := false
	if p.h.typ == pictureB {
		direct = p.readFrameDirections(mb, x)
	}
	if mode.patterned {
		p.readInterlacedPattern(mb)
	}
	switch {
	case direct:
	case p.h.typ == pictureB:
		p.readFrameVectorsB(mb, x, mode)
	default:
		p.readFrameVectorsP(mb, x, mode)
	}
	if mode.patterned {
		p.readQuant(mb)
		p.readBlocks(mb, x, false)
	}
}

// readFrameVectorsP reads the vectors of a macroblock of a P frame.
func (p *picture) readFrameVectorsP(mb *macroblock, x int, mode frameMode) {
	switch mode.motion {
	case motionOne:
		p.setVector(mb, forward, p.readFrameVector(p.predictFrame(mb, x, 0, forward), mode.moved))
	case motionFields:
		coded := p.t.twoPattern[p.h.twoTable].read(&p.r)
		p.setHalves(mb, forward,
			p.readFrameVector(p.predictHalf(mb, x, 0, forward), coded&2 != 0),
			p.readFrameVector(p.predictHalf(mb, x, 2, forward), coded&1 != 0))
	case motionFour, motionFourFields:
		coded := reverse4(p.t.fourPattern[p.h.fourTable].read(&p.r))
		predict := p.predictFrame
		if mb.fields {
			predict = p.predictHalf
		}
		for b := range lumaBlocks {
			mb.mv[forward][b] = p.readFrameVector(predict(mb, x, b, forward), coded>>b&1 != 0)
		}
	}
}

func (p *picture) setHalves(mb *macroblock, d direction, top, bottom vector) {
	mb.mv[d] = [lumaBlocks]vector{top, top, bottom, bottom}
}

// readFrameDirections reads which references a macroblock of a B frame is
// predicted from, and reports whether it is direct, having then set its
// vectors.
func (p *picture) readFrameDirections(mb *macroblock, x int) (direct bool) {
	if p.h.direct.at(&p.r, p.y*p.mbw+x) {
		mb.uses = usesForward | usesBackward
		p.directFrame(mb, x)
		return true
	}
	mb.uses = p.readUses()
	if mb.fields && mb.uses != usesForward|usesBackward {
		mb.switched = p.r.Flag()
	}
	return false
}

// readFrameVectorsB reads the vectors of a macroblock of a B frame that is
// not direct, and sets those of a direction it does not use to what they
// would be predicted as (10.8.6.7.1).
func (p *picture) readFrameVectorsB(mb *macroblock, x int, mode frameMode) {
	both := mb.uses == usesForward|usesBackward
	own := direction(mb.uses >> 1)
	predict := func(d direction, half int) vector { return p.predictHalf(mb, x, 2*half, d) }
	switch {
	case both && mb.fields:
		coded := reverse4(p.t.fourPattern[p.h.fourTable].read(&p.r))
		var v [2][2]vector
		for i := range lumaBlocks {
			d, half := direction(i%2), i/2
			v[d][half] = p.readFrameVector(predict(d, half), coded>>i&1 != 0)
		}
		p.setHalves(mb, forward, v[forward][0], v[forward][1])
		p.setHalves(mb, backward, v[backward][0], v[backward][1])
	case both:
		coded := uint32(0)
		if mode != (frameMode{}) {
			coded = p.t.twoPattern[p.h.twoTable].read(&p.r)
		}
		p.setVector(mb, forward, p.readFrameVector(p.predictFrame(mb, x, 0, forward), coded&2 != 0))
		p.setVector(mb, backward, p.readFrameVector(p.predictFrame(mb, x, 0, backward), coded&1 != 0))
	case mb.switched:
		coded := p.t.twoPattern[p.h.twoTable].read(&p.r)
		p.setVector(mb, own, p.readFrameVector(predict(own, 0), coded&2 != 0))
		p.setVector(mb, own^1, p.readFrameVector(predict(own^1, 1), coded&1 != 0))
	case mb.fields:
		coded := p.t.twoPattern[p.h.twoTable].read(&p.r)
		p.setHalves(mb, own,
			p.readFrameVector(predict(own, 0), coded&2 != 0),
			p.readFrameVector(predict(own, 1), coded&1 != 0))
		p.setHalves(mb, own^1, predict(own^1, 0), predict(own^1, 1))
	default:
		p.setVector(mb, own, p.readFrameVector(p.predictFrame(mb, x, 0, own), mode.moved))
		p.setVector(mb, own^1, predict(own^1, 0))
	}
}

// directFrame sets the vectors of a direct macroblock, scaled from its
// colocated one's (figures 149 and 150), of which one that moves as a whole
// takes the upper one.
func (p *picture) directFrame(mb *macroblock, x int) {
	co := &p.colocated[p.y*p.mbw+x]
	top, bottom := co.mv[forward][0], co.mv[forward][2]
	if !mb.fields {
		bottom = top
	}
	scale := func(v vector, f int) vector { return vector{p.scale(v.x, f), p.scale(v.y, f)} }
	for d, f := range [...]int{forward: p.h.scale, backward: p.h.scale - fractionUnit} {
		p.setHalves(mb, direction(d), scale(top, f), scale(bottom, f))
	}
}

// fieldChroma is what figure 148 makes of the lowest bits of the vertical
// part of a field's vector.
var fieldChroma = [16]int16{0, 0, 1, 2, 4, 4, 5, 6, 2, 2, 3, 8, 6, 6, 7, 12}

// frameChroma is the chroma vector under a luma one of an interlaced
// frame.
func frameChroma(v vector, field bool) vector {
	c := chromaVector(v, false)
	if field {
		c.y = v.y>>4*8 + fieldChroma[v.y&15]
	}
	return c
}

// predictInterlaced predicts one component of a macroblock of an
// interlaced frame: whole, or by blocks where it has several vectors.
func (p *picture) predictInterlaced(m *predictor, dst block, mb *macroblock, d direction, component, x, y int) {
	x, y = x*dst.size, y*dst.size
	if !mb.four && !mb.fields {
		p.predictPart(m, dst, mb, d, 0, source{component: component, x: x, y: y, step: 1})
		return
	}
	half := dst.size / 2
	for b := range lumaBlocks {
		col, row := b%2*half, b/2
		s := source{component: component, x: x + col, step: 1}
		part := block{stride: dst.stride, size: half}
		from := d
		if mb.fields {
			s.step, part.stride = 2, 2*dst.stride
			if mb.switched && row == 1 {
				from ^= 1
			}
		} else {
			row *= half
		}
		s.y = y + row
		part.dst = dst.dst[row*dst.stride+col:]
		p.predictPart(m, part, mb, from, b, s)
	}
}

// predictPart predicts the part of a macroblock that luma block b's vector
// moves, s being where it lies.
func (p *picture) predictPart(m *predictor, dst block, mb *macroblock, d direction, b int, s source) {
	v := mb.mv[d][b]
	if s.component > 0 {
		v = frameChroma(v, mb.fields)
	}
	s.ref = p.refs[d][0]
	s.x += int(v.x >> 2)
	s.y += int(v.y >> 2)
	fx, fy := int(v.x&quarterMask), int(v.y&quarterMask)
	if s.component > 0 {
		m.bilinear(dst, s, fx, fy, p.h.rnd)
		return
	}
	m.bicubic(dst, s, fx, fy, p.h.rnd)
}
