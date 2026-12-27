package vp6

// vector is a motion vector in quarters of a luma sample.
type vector struct{ x, y int32 }

func (v vector) plus(w vector) vector { return vector{v.x + w.x, v.y + w.y} }

// vectorProbs are the probabilities of one component of a vector: that
// it is short, that it is negative, of a short one's tree and of a long
// one's bits (section 11.1).
type vectorProbs struct {
	short, sign uint8
	tree        [7]uint8
	bits        [8]uint8
}

// longBits is the order a long component's bits are in but for bit 3,
// which comes last.
var longBits = [...]uint{0, 1, 2, 7, 6, 5, 4}

const impliedBit = 3

func (r *boolReader) readVectorUpdates(probs *[2]vectorProbs) {
	for c := range probs {
		r.update(&probs[c].short, vectorUpdates[c].short)
		r.update(&probs[c].sign, vectorUpdates[c].sign)
	}
	for c := range probs {
		for n := range probs[c].tree {
			r.update(&probs[c].tree[n], vectorUpdates[c].tree[n])
		}
	}
	for c := range probs {
		for n := range probs[c].bits {
			r.update(&probs[c].bits[n], vectorUpdates[c].bits[n])
		}
	}
}

func (r *boolReader) component(p *vectorProbs) int32 {
	var v int32
	if r.bit(p.short) {
		for _, n := range longBits {
			v |= r.digit(p.bits[n]) << n
		}
		if v>>(impliedBit+1) == 0 || r.bit(p.bits[impliedBit]) {
			v |= 1 << impliedBit
		}
	} else {
		v = r.digit(p.tree[0])
		if v == 0 {
			v = r.digit(p.tree[1])
			v = v<<1 | r.digit(p.tree[2+v])
		} else {
			v = 2 | r.digit(p.tree[4])
			v = v<<1 | r.digit(p.tree[5+v&1])
		}
	}
	if v != 0 && r.bit(p.sign) {
		return -v
	}
	return v
}

func (r *boolReader) vector(probs *[2]vectorProbs) vector {
	x := r.component(&probs[0])
	return vector{x, r.component(&probs[1])}
}

// motion is what a macroblock leaves for those after it to find: what it
// was predicted from, and by which vector.
type motion struct {
	from   reference
	vector vector
}

// The macroblocks around the frame that motions keeps, so that a search
// needs no bounds: they stay outside.
const (
	motionAbove = 2
	motionSide  = 2
)

// motionField is the motion of a frame's macroblocks.
type motionField struct {
	motions []motion
	stride  int
}

func newMotionField(width, height int) motionField {
	stride := width + 2*motionSide
	return motionField{motions: make([]motion, stride*(height+motionAbove)), stride: stride}
}

func (f *motionField) at(x, y int) int { return (y+motionAbove)*f.stride + x + motionSide }

// nearby are the rows and columns of the macroblocks a search looks at in
// order (section 10).
var nearby = [12][2]int{
	{-1, 0},
	{0, -1},
	{-1, -1},
	{-1, 1},
	{-2, 0},
	{0, -2},
	{-1, -2},
	{-2, -1},
	{-2, 1},
	{-1, 2},
	{-2, -2},
	{-2, 2},
}

// adjacent is how many of nearby share a side with the macroblock.
const adjacent = 2

// candidates are the first two vectors near a macroblock.
type candidates struct {
	nearest, near vector
	availability  availability
	// base is what a new vector is coded as the difference to.
	base vector
}

// search finds the vectors predicted from ref near the macroblock at at.
func (f *motionField) search(at int, ref reference) candidates {
	c := candidates{availability: neither}
	for n, d := range nearby {
		m := f.motions[at+d[0]*f.stride+d[1]]
		if m.from != ref || m.vector == (vector{}) {
			continue
		}
		if c.availability == neither {
			c.nearest, c.availability = m.vector, nearestOnly
			if n < adjacent {
				c.base = m.vector
			}
			continue
		}
		if m.vector != c.nearest {
			c.near, c.availability = m.vector, nearestAndNear
			break
		}
	}
	return c
}
