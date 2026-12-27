package vp6

// planeKind is which of two sets of probabilities a plane has.
type planeKind uint8

const (
	luma planeKind = iota
	chroma
	planeKinds = iota
)

// fraction is the bits of a vector's components that are less than a
// sample of the plane.
func (k planeKind) fraction() uint { return 2 + uint(k) }

// The decisions of the token tree, by their index in tokenProbs (table
// 20).
const (
	nodeZero = iota
	nodeEnd
	nodeOne
	nodeLow
	nodeTwo
	nodeThree
	nodeHighLow
	nodeCategory1
	nodeCategory34
	nodeCategory3
	nodeCategory5
	tokenNodes
)

type tokenProbs [tokenNodes]uint8

// The tokens (table 18).
const (
	tokenZero      = 0
	tokenFour      = 4
	tokenCategory1 = 5
	tokenEnd       = 11
	tokens         = 12
)

// acBands is the sets of AC probabilities by position (table 30).
const acBands = 6

// acBand is the band of each position; the DC has none.
var acBand = [64]uint8{
	0, 0, 1, 1, 1, 2, 2, 2, 2, 2, 2, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4,
	4, 4, 4, 4, 4, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5,
	5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5,
}

// The nodes of the zero run tree, by their index in runProbs (table 38):
// whether a run is longer than each, and the bits of one longer than 8.
const (
	runOver4 = iota
	runOver2
	runOver1
	runOver3
	runOver8
	runOver6
	runOver5
	runOver7
	runBits
	runNodes = runBits + 6
)

type runProbs [runNodes]uint8

// longRun is the shortest run its bits are added to.
const longRun = 9

// runBand is the probabilities of a run that starts at a position (table
// 37).
func runBand(at int) int {
	if at < 6 {
		return 0
	}
	return 1
}

// coefficientModel is the probabilities that code coefficients, and the
// band each is scanned in. It lasts from a keyframe to the next.
type coefficientModel struct {
	dc    [planeKinds]tokenProbs
	ac    [3][planeKinds][acBands]tokenProbs
	runs  [2]runProbs
	bands [64]uint8
}

// readUpdates reads a frame's changes to the model (figure 5). In a
// keyframe a probability it does not give is the last given for its node.
func (m *coefficientModel) readUpdates(r *boolReader, keyframe bool) {
	var last tokenProbs
	for n := range last {
		last[n] = evenOdds
	}
	update := func(p, odds *tokenProbs) {
		for n := range p {
			if r.update(&p[n], odds[n]) {
				last[n] = p[n]
			} else if keyframe {
				p[n] = last[n]
			}
		}
	}
	for k := range m.dc {
		update(&m.dc[k], &dcUpdates[k])
	}
	if keyframe {
		m.runs, m.bands = defaultRuns, defaultBands
	}
	if r.flag() {
		for n := 1; n < len(m.bands); n++ {
			if r.bit(scanUpdates[n]) {
				m.bands[n] = uint8(r.number(4)) //nolint:gosec // four bits
			}
		}
	}
	for b := range m.runs {
		for n := range m.runs[b] {
			r.update(&m.runs[b][n], runUpdates[b][n])
		}
	}
	for before := range m.ac {
		for k := range m.ac[before] {
			for b := range m.ac[before][k] {
				update(&m.ac[before][k][b], &acUpdates[before][k][b])
			}
		}
	}
}

// scan is the raster position of each coefficient: the bands in order,
// each band's in the default order (section 12.2).
func (m *coefficientModel) scan() [64]uint8 {
	var scan [64]uint8
	at := 1
	for b := range uint8(16) {
		for n := 1; n < len(m.bands); n++ {
			if m.bands[n] == b {
				scan[at] = zigzag[n]
				at++
			}
		}
	}
	return scan
}

// dcContexts are the DC probabilities for none, one or both of the
// neighbours having one (section 13.2).
func (m *coefficientModel) dcContexts() [planeKinds][3]tokenProbs {
	var c [planeKinds][3]tokenProbs
	for k := range c {
		for n := range c[k] {
			c[k][n] = m.dc[k]
			for node, lines := range dcLines {
				l := lines[n]
				p := (int32(m.dc[k][node])*l[0]+128)>>8 + l[1]
				c[k][n][node] = uint8(min(max(p, 1), 255))
			}
		}
	}
	return c
}

// coefficients are a block's, in raster order.
type coefficients [64]int16

// block is the block a coefficient reader reads into: the kind of its
// plane, how many of its neighbours have a DC, and where the coefficients
// go, by which scan and multiplied by which AC quantizer.
type block struct {
	kind      planeKind
	context   int
	scan      *[64]uint8
	quantizer int32
	into      *coefficients
}

// put sets the coefficient at a position of the scan; it wraps to 16
// bits as the format's reference decoder does.
func (b *block) put(at int, v int32) {
	b.into[b.scan[at]] = int16(v * b.quantizer) //nolint:gosec // it wraps
}

// class is which AC probabilities follow a coefficient (table 29).
func class(v int32) int {
	return int(min(max(v, -v), 2))
}

// boolCoefficients reads coefficients by the BoolCoder (sections 13.2.1
// and 13.3.1).
type boolCoefficients struct {
	r     *boolReader
	model *coefficientModel
	dc    [planeKinds][3]tokenProbs
}

// value reads the token that nodeZero found not to be zero.
func (c *boolCoefficients) value(p *tokenProbs) int32 {
	r := c.r
	v := int32(1)
	if r.bit(p[nodeOne]) {
		switch {
		case !r.bit(p[nodeLow]):
			v = 2
			if r.bit(p[nodeTwo]) {
				v = 3 + r.digit(p[nodeThree])
			}
		case !r.bit(p[nodeHighLow]):
			v = c.magnitude(r.digit(p[nodeCategory1]))
		case !r.bit(p[nodeCategory34]):
			v = c.magnitude(2 + r.digit(p[nodeCategory3]))
		default:
			v = c.magnitude(4 + r.digit(p[nodeCategory5]))
		}
	}
	if r.flag() {
		return -v
	}
	return v
}

func (c *boolCoefficients) magnitude(n int32) int32 {
	var v int32
	for _, p := range categories[n].bits {
		v = v<<1 | c.r.digit(p)
	}
	return categories[n].least + v
}

func (c *boolCoefficients) run(p *runProbs) int {
	r := c.r
	switch {
	case !r.bit(p[runOver4]):
		if !r.bit(p[runOver2]) {
			return 1 + int(r.digit(p[runOver1]))
		}
		return 3 + int(r.digit(p[runOver3]))
	case !r.bit(p[runOver8]):
		if !r.bit(p[runOver6]) {
			return 5 + int(r.digit(p[runOver5]))
		}
		return 7 + int(r.digit(p[runOver7]))
	}
	n := longRun
	for i, q := range p[runBits:] {
		n += int(r.digit(q)) << i
	}
	return n
}

// read reads a block: it returns its DC, not multiplied, and the
// position after its last coefficient.
func (c *boolCoefficients) read(b *block) (dc int32, end int) {
	if p := &c.dc[b.kind][b.context]; c.r.bit(p[nodeZero]) {
		dc = c.value(p)
	}
	before, afterRun := class(dc), false
	for at := 1; at < len(b.into); {
		p := &c.model.ac[before][b.kind][acBand[at]]
		if !afterRun && !c.r.bit(p[nodeZero]) {
			if !c.r.bit(p[nodeEnd]) {
				return dc, at
			}
			at += c.run(&c.model.runs[runBand(at)])
			before, afterRun = 0, true
			continue
		}
		v := c.value(p)
		b.put(at, v)
		before, afterRun = class(v), false
		at++
	}
	return dc, len(b.into)
}
