package vc1

// Motion vectors of field pictures (10.3.5.4 and 10.4.6), which may lead
// into either field of a reference: into that of the parity of the field
// being decoded, or the opposite one.

const (
	// The symbols of a difference's code count by nine sizes of its
	// horizontal part.
	wideSizes = 9
	wholeOne  = 71
	wholeTwo  = 125
	// halfHybridLimit is hybridLimit in half samples.
	halfHybridLimit = hybridLimit / 2
)

// wideBase and extendedBase are the least magnitudes of the parts of a
// difference by size, offset_table1 and offset_table2 of figure 113.
func wideBase(size int) int     { return 1 << size >> 1 }
func extendedBase(size int) int { return 1<<size - 1 }

// readPart reads one part of a difference: a magnitude of bits in all with
// its sign, from the least one of its size.
func (p *picture) readPart(size int, bits uint, extended bool) int {
	if size == 0 {
		return 0
	}
	least := wideBase(size)
	if extended {
		bits++
		least = extendedBase(size)
	}
	v := p.r.Int(bits)
	if v&1 != 0 {
		return -(v>>1 + least)
	}
	return v>>1 + least
}

// readOneDifference reads the difference of a vector with one reference
// (figure 113).
func (p *picture) readOneDifference() difference {
	r := &p.r
	i := int(p.t.mvOne[p.h.mvTable].read(r))
	if i == wholeOne {
		return difference{x: r.Int(p.h.reach.bitsX), y: r.Int(p.h.reach.bitsY)}
	}
	i++
	across, down := i%wideSizes, i/wideSizes
	return difference{
		x: p.readPart(across, uint(across), p.h.extendedX),
		y: p.readPart(down, uint(down), p.h.extendedY),
	}
}

// readTwoDifference reads that of one with two, and whether it is to the
// predictor that is not dominant (figure 114).
func (p *picture) readTwoDifference() (d difference, other bool) {
	r := &p.r
	i := int(p.t.mvTwo[p.h.mvTable].read(r))
	if i == wholeTwo {
		d.x = r.Int(p.h.reach.bitsX)
		y := r.Int(p.h.reach.bitsY)
		d.y = (y + y&1) >> 1
		return d, y&1 != 0
	}
	i++
	across, down := i%wideSizes, i/wideSizes
	d.x = p.readPart(across, uint(across), p.h.extendedX)
	d.y = p.readPart(down>>1, uint(down>>1), p.h.extendedY)
	return d, down&1 != 0
}

// fieldScale is how a vector that leads into one field of a reference is
// scaled to lead into the other: in the plain direction by one factor, and
// in the zoned one by another for short vectors and a third, with an
// offset, for longer ones (figures 119 and 127).
type fieldScale struct {
	plain, short, long int
	zoneX, zoneY       int
	offsetX, offsetY   int
}

// The scales by the distance of the reference in frames: of the first
// field of a frame, of the second, and of the first backwards (tables 113
// to 115).
var (
	firstFieldScales = [...]fieldScale{
		{128, 512, 219, 32, 8, 37, 10},
		{192, 341, 236, 48, 12, 20, 5},
		{213, 307, 242, 53, 13, 14, 4},
		{224, 293, 245, 56, 14, 11, 3},
	}
	secondFieldScales = [...]fieldScale{
		{128, 512, 219, 32, 8, 37, 10},
		{64, 1024, 204, 16, 4, 52, 13},
		{43, 1536, 200, 11, 3, 56, 14},
		{32, 2048, 198, 8, 2, 58, 15},
	}
	backwardFieldScales = [...]fieldScale{
		{171, 384, 230, 43, 11, 26, 7},
		{205, 320, 239, 51, 13, 17, 4},
		{219, 299, 244, 55, 14, 12, 3},
		{228, 288, 246, 57, 14, 10, 3},
	}
)

// The magnitudes from which a vector is not scaled in the zoned direction.
const (
	unscaledX = 256
	unscaledY = 64
)

func zoned(v, short, long, zone, offset, unscaled int) int {
	switch m := abs(v); {
	case m >= unscaled:
		return v
	case m < zone:
		return v * short >> 8
	case v < 0:
		return v*long>>8 - offset
	}
	return v*long>>8 + offset
}

// setFieldScales picks the scales of the field's directions. Those of the
// second field backwards are those of a first one forwards: both have the
// opposite field a field nearer than the same one.
func (p *picture) setFieldScales() {
	if p.h.coding != codedFieldInterlaced {
		return
	}
	last := len(firstFieldScales) - 1
	ahead, back := p.h.refDist, 0
	if p.h.typ == pictureB {
		dist := p.refs[backward][0].refDist
		ahead = p.h.scale * dist >> 8
		back = max(dist-ahead-1, 0)
	}
	ahead, back = min(ahead, last), min(back, last)
	p.scales = [2]*fieldScale{&firstFieldScales[ahead], &backwardFieldScales[back]}
	p.zonedOpposite = [2]bool{backward: true}
	if p.field.second {
		p.scales = [2]*fieldScale{&secondFieldScales[ahead], &firstFieldScales[back]}
		p.zonedOpposite[backward] = false
	}
}

// towards is a candidate's vector scaled to lead into the opposite field
// or the same one.
func (p *picture) towards(c candidate, d direction, opposite bool) vector {
	if c.opposite == opposite || c.intra {
		return c.v
	}
	s := p.scales[d]
	x, y := int(c.v.x), int(c.v.y)
	if p.zonedOpposite[d] != opposite {
		return vector{int16(x * s.plain >> 8), int16(y * s.plain >> 8)} //nolint:gosec // no larger
	}
	x = zoned(x, s.short, s.long, s.zoneX, s.offsetX, unscaledX)
	y = zoned(y, s.short, s.long, s.zoneY, s.offsetY, unscaledY)
	spanX, spanY := 1<<(p.h.reach.bitsX-1), 1<<(p.h.reach.bitsY-2)
	up := p.leadsUp(opposite)
	return vector{
		int16(min(max(x, -spanX), spanX-1)),      //nolint:gosec // at most 13 bits
		int16(min(max(y, up-spanY), spanY-1+up)), //nolint:gosec // at most 11 bits
	}
}

// leadsUp is 1 where the range of vertical vectors lies one up: into the
// top field from the bottom one.
func (p *picture) leadsUp(opposite bool) int {
	if opposite && p.field.bottom {
		return 1
	}
	return 0
}

// fieldPredictor is the predictor of a vector and what it was taken from,
// scaled to lead into the field it does.
type fieldPredictor struct {
	v        vector
	opposite bool
	a, c     candidate
}

// predictField predicts a vector of a field from its candidates (figures
// 117 and 118): the one into the field most of them lead into, or with
// other the one into the other field.
func (p *picture) predictField(c candidates, d direction, other bool) fieldPredictor {
	var used [3]candidate
	switch {
	case c.a.ok && (c.c.ok || p.mbw > 1):
		used = [3]candidate{c.a, c.b, c.c}
	case c.a.ok:
		used[0] = c.a
	default:
		used[0] = c.c
	}
	opposite, same := 0, 0
	for _, u := range used {
		switch {
		case !u.ok || u.intra:
		case u.opposite:
			opposite++
		default:
			same++
		}
	}
	f := fieldPredictor{opposite: (same <= opposite) != other}
	if !p.h.twoFields {
		f.opposite = p.h.oneOpposite
	}
	var last vector
	for i := range used {
		if u := &used[i]; u.ok && !u.intra {
			u.v = p.towards(*u, d, f.opposite)
			last = u.v
		} else {
			*u = candidate{}
		}
	}
	f.v = last
	if same+opposite > 1 {
		f.v = medianOf(used[0].v, used[1].v, used[2].v)
	}
	if c.a.ok && c.c.ok {
		f.a, f.c = used[0], used[2]
	}
	return f
}

// addField is a predictor plus a difference, wrapped into the field's
// range (10.3.5.4.4.1).
func (p *picture) addField(d difference, f *fieldPredictor) vector {
	down := p.h.reach.bitsY
	if p.h.twoFields {
		down--
	}
	up := p.leadsUp(f.opposite)
	return vector{
		wrap(int(f.v.x)+d.x, p.h.reach.bitsX),
		wrap(int(f.v.y)+d.y-up, down) + int16(up), //nolint:gosec // 0 or 1
	}
}

// readFieldVector reads the vector of the blocks of mb that blocks has, in
// direction d, its difference zero unless coded.
func (p *picture) readFieldVector(mb *macroblock, c candidates, d direction, blocks uint8, coded bool) {
	var diff difference
	other := false
	switch {
	case coded && p.h.twoFields:
		diff, other = p.readTwoDifference()
	case coded:
		diff = p.readOneDifference()
	}
	f := p.predictField(c, d, other)
	if p.h.typ == pictureP {
		limit := hybridLimit
		if p.halves {
			limit = halfHybridLimit
		}
		f.v = p.hybrid(f.v, f.a, f.c, limit)
	}
	p.setFieldVector(mb, d, blocks, p.addField(diff, &f), f.opposite)
}

func (p *picture) setFieldVector(mb *macroblock, d direction, blocks uint8, v vector, opposite bool) {
	for b := range lumaBlocks {
		if blocks>>b&1 != 0 {
			mb.mv[d][b] = v
		}
	}
	if opposite {
		mb.opposite[d] |= blocks
	}
}

// directField sets the vectors of a direct macroblock of a B field, scaled
// from its colocated one's (figure 126).
func (p *picture) directField(mb *macroblock, x int) {
	co := &p.colocated[p.y*p.mbw+x]
	v, opposite, ok := co.oneVector(forward)
	if !ok || co.uses == 0 {
		v, opposite = vector{}, false
	}
	v = v.quarters(p.colocatedHalves)
	scale := func(v int16, f int) int16 {
		if p.halves {
			return int16((int(v)*f + 255) >> 9) //nolint:gosec // no larger than v
		}
		return int16((int(v)*f + 128) >> 8) //nolint:gosec // no larger than v
	}
	f := p.h.scale
	p.setFieldVector(mb, forward, lumaMask, vector{scale(v.x, f), scale(v.y, f)}, opposite)
	f -= fractionUnit
	p.setFieldVector(mb, backward, lumaMask, vector{scale(v.x, f), scale(v.y, f)}, opposite)
}

// The macroblock modes of a field (tables 111 and 112): two intra ones,
// four of one vector and two of four, each odd one with a coded block
// pattern but for modeOneVector, whose second bit it is and whose first
// tells of a difference.
const (
	modeOneVector   = 2
	modeFourVectors = 6
)

// readFieldMB reads a macroblock of a P or B field (tables 94 and 95).
func (p *picture) readFieldMB(mb *macroblock, x int) {
	r := &p.r
	modes := &p.t.fieldModeOne
	if p.h.mode == mvMixed {
		modes = &p.t.fieldModeMixed
	}
	mode := int(modes[p.h.modeTable].read(r))
	p.setQuant(mb, p.quantOf(x))
	if mode < modeOneVector {
		mb.intra = allBlocks
		p.readQuant(mb)
		acPred := r.Flag()
		if mode&1 != 0 {
			p.readInterlacedPattern(mb)
		}
		p.readBlocks(mb, x, acPred)
		return
	}
	mb.uses, mb.four = usesForward, mode >= modeFourVectors
	patterned := mode >= modeOneVector+2
	if p.h.typ == pictureB {
		p.readFieldDirections(mb, x, mode)
	}
	switch {
	case mb.four:
		patterned = mode&1 != 0
		d := direction(mb.uses >> 1)
		coded := reverse4(p.t.fourPattern[p.h.fourTable].read(r))
		for b := range lumaBlocks {
			p.readFieldVector(mb, p.ofBlock(mb, x, b, d), d, 1<<b, coded>>b&1 != 0)
		}
	case p.h.typ == pictureP:
		p.readFieldVector(mb, p.ofMacroblock(x, forward), forward, lumaMask, mode&1 != 0)
	}
	if !p.hasReferences(mb) {
		p.fail(invalid("a reference to a field that is missing"))
		return
	}
	p.readInterlacedResidual(mb, x, patterned)
}

// hasReferences reports whether the fields mb is predicted from are there.
func (p *picture) hasReferences(mb *macroblock) bool {
	for d, refs := range p.refs {
		if mb.uses>>d&1 == 0 {
			continue
		}
		own := p.field.parity()
		if mb.opposite[d]&lumaMask != lumaMask && refs[own] == nil || mb.opposite[d] != 0 && refs[own^1] == nil {
			return false
		}
	}
	return true
}

// readInterlacedPattern reads the coded block pattern of an interlaced P
// or B picture's macroblock.
func (p *picture) readInterlacedPattern(mb *macroblock) {
	mb.coded = reverse6(p.t.cbpcyInterlaced[p.h.cbpTable].read(&p.r) + 1)
}

// readInterlacedResidual reads what follows the vectors of a macroblock,
// where it has a coded block pattern.
func (p *picture) readInterlacedResidual(mb *macroblock, x int, patterned bool) {
	if !patterned {
		return
	}
	p.readInterlacedPattern(mb)
	p.readQuant(mb)
	p.readBlocks(mb, x, false)
}

// reverse4 turns a pattern of four, whose highest bit is the first, into a
// bit per block.
func reverse4(v uint32) uint8 { return reverse6(v << 2) }

// readFieldDirections reads which references a macroblock of a B field is
// predicted from, and its vectors unless there are four; those of a
// direction it does not use are what it would predict.
func (p *picture) readFieldDirections(mb *macroblock, x, mode int) {
	r := &p.r
	ahead := p.h.forward.at(r, p.y*p.mbw+x)
	coded := mode&1 != 0
	fill := func(d direction, coded bool) {
		p.readFieldVector(mb, p.ofMacroblock(x, d), d, lumaMask, coded)
	}
	switch {
	case ahead && mb.four:
		fill(backward, false)
	case ahead:
		fill(forward, coded)
		fill(backward, false)
	case mb.four:
		mb.uses = usesBackward
		fill(forward, false)
	case !r.Flag():
		mb.uses = usesBackward
		fill(forward, false)
		fill(backward, coded)
	case !r.Flag():
		mb.uses = usesForward | usesBackward
		p.directField(mb, x)
	default:
		mb.uses = usesForward | usesBackward
		second := r.Flag()
		fill(forward, coded)
		fill(backward, second)
	}
}
