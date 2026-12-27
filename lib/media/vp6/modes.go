package vp6

// mode is how a macroblock is predicted (section 10).
type mode uint8

const (
	interZero mode = iota
	intra
	interNew
	interNearest
	interNear
	goldenZero
	goldenNew
	interFour
	goldenNearest
	goldenNear
	modes = iota
)

// reference is what a macroblock is predicted from.
type reference uint8

const (
	// outside is a macroblock past the frame's edge.
	outside reference = iota
	itself
	previous
	golden
	references = iota
)

var modeReference = [modes]reference{
	interZero: previous, intra: itself, interNew: previous, interNearest: previous, interNear: previous,
	goldenZero: golden, goldenNew: golden, interFour: previous, goldenNearest: golden, goldenNear: golden,
}

// availability is how many of the nearest and near vectors a macroblock
// has, by their index in the bitstream.
type availability uint8

const (
	nearestAndNear availability = iota
	neither
	nearestOnly
	availabilities = iota
)

// modeWeights are how often each mode follows itself and any other, for
// each availability.
type modeWeights [availabilities][modes][2]uint8

const (
	afterItself = iota
	afterOther
)

// readModeUpdates reads a frame's changes to the weights.
func (r *boolReader) readModeUpdates(w *modeWeights) {
	const (
		vectorOdds = 174
		updateOdds = 254
		weightOdds = 205
	)
	for a := range w {
		if r.bit(vectorOdds) {
			w[a] = modeVectors[a][r.number(4)]
		}
		if !r.bit(updateOdds) {
			continue
		}
		for m := range w[a] {
			for k := range w[a][m] {
				if r.bit(weightOdds) {
					w[a][m][k] += r.weightChange()
				}
			}
		}
	}
}

// weightChange reads what is added to a weight, wrapping past its eight
// bits.
func (r *boolReader) weightChange() uint8 {
	negative := r.flag()
	size := r.weightSize()
	if negative {
		return -size
	}
	return size
}

// weightSize reads the size of a change to a weight (figure 9).
func (r *boolReader) weightSize() uint8 {
	if !r.bit(171) {
		if r.bit(83) {
			return 4
		}
		return 8
	}
	if r.bit(199) {
		return uint8(4 * r.number(7)) //nolint:gosec // it wraps
	}
	switch {
	case r.bit(140):
		return 12
	case r.bit(125):
		return 16
	case r.bit(104):
		return 20
	}
	return 24
}

// modeTree is the probabilities of the decisions that lead to a mode, one
// availability's and last mode's (figure 10).
type modeTree struct {
	same  uint8
	nodes [9]uint8
}

func (t *modeTree) set(weights *[modes][2]uint8, last mode) {
	same, other := int32(weights[last][afterItself]), int32(weights[last][afterOther])
	t.same = uint8(255 - 255*same/(1+other+same)) //nolint:gosec // 1 to 255
	var c [modes]int32
	for m := range c {
		if mode(m) != last {
			c[m] = 100 * int32(weights[m][afterOther])
		}
	}
	split := func(left, right int32) uint8 {
		return uint8(1 + 255*left/(1+left+right)) //nolint:gosec // 1 to 255
	}
	still, found := c[interZero]+c[interNew], c[interNearest]+c[interNear]
	own := c[intra] + c[interFour]
	goldenOwn, goldenFound := c[goldenZero]+c[goldenNew], c[goldenNearest]+c[goldenNear]
	t.nodes = [9]uint8{
		split(still+found, own+goldenOwn+goldenFound),
		split(still, found),
		split(own, goldenOwn+goldenFound),
		split(c[interZero], c[interNew]),
		split(c[interNearest], c[interNear]),
		split(c[intra], c[interFour]),
		split(goldenOwn, goldenFound),
		split(c[goldenZero], c[goldenNew]),
		split(c[goldenNearest], c[goldenNear]),
	}
}

func (r *boolReader) mode(t *modeTree, last mode) mode {
	if r.bit(t.same) {
		return last
	}
	pick := func(node int, left, right mode) mode {
		if r.bit(t.nodes[node]) {
			return right
		}
		return left
	}
	if !r.bit(t.nodes[0]) {
		if !r.bit(t.nodes[1]) {
			return pick(3, interZero, interNew)
		}
		return pick(4, interNearest, interNear)
	}
	if !r.bit(t.nodes[2]) {
		return pick(5, intra, interFour)
	}
	if !r.bit(t.nodes[6]) {
		return pick(7, goldenZero, goldenNew)
	}
	return pick(8, goldenNearest, goldenNear)
}
