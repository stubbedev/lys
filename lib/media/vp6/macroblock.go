package vp6

import "fmt"

// dc is what a block leaves for the DC of those right of and under it.
type dc struct {
	from  reference
	value int32
	// coded is set where its DC was not zero before prediction.
	coded bool
}

// chromaDC is the DC the first intra block of a chroma plane is
// predicted from.
const chromaDC = 128

// dcField is the blocks a DC is predicted from (section 14): the last of
// each column and of each row of a macroblock, and the last DC of each
// plane from each reference.
type dcField struct {
	above [planes][]dc
	left  [planes][2]dc
	last  [planes][references]int32
}

func newDCField(columns int) dcField {
	return dcField{above: [planes][]dc{make([]dc, 2*columns), make([]dc, columns), make([]dc, columns)}}
}

func (f *dcField) reset() {
	for p := range f.above {
		clear(f.above[p])
	}
	f.last = [planes][references]int32{1: {itself: chromaDC}, 2: {itself: chromaDC}}
}

// context is how many of the blocks beside one have a DC.
func context(above, left *dc) int {
	n := 0
	if above.coded {
		n++
	}
	if left.coded {
		n++
	}
	return n
}

// macroblocks decodes the macroblocks of a frame.
type macroblocks struct {
	d *Decoder
	f *frame
	r *boolReader
	// huffman is nil where the BoolCoder codes the coefficients.
	huffman    *huffmanCoefficients
	keyframe   bool
	scan       [64]uint8
	quantizers [2]int32
	last       mode
}

// blockPlaces are a macroblock's blocks: their plane, and column and row
// in the macroblock.
var blockPlaces = [6]struct{ plane, x, y int }{
	{0, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 1, 1}, {1, 0, 0}, {2, 0, 0},
}

func (m *macroblocks) decode() error {
	d := m.d
	d.dcs.reset()
	columns, rows := m.f[0].width/macroblockSize, m.f[0].height/macroblockSize
	for y := range rows {
		d.dcs.left = [planes][2]dc{}
		for x := range columns {
			vectors := [6]vector{}
			from := itself
			if !m.keyframe {
				from = m.predict(x, y, &vectors)
			}
			for n := range blockPlaces {
				if err := m.block(n, x, y, from, vectors[n]); err != nil {
					return fmt.Errorf("macroblock %d, %d: %w", x, y, err)
				}
			}
		}
		if err := m.overrun(); err != nil {
			return fmt.Errorf("macroblock row %d of %d: %w", y, rows, err)
		}
	}
	return nil
}

func (m *macroblocks) overrun() error {
	switch {
	case m.r.overrun():
		return fmt.Errorf("the first partition: %w", errTruncated)
	case m.huffman != nil && m.huffman.r.Overrun(), m.huffman == nil && m.d.bool.r.overrun():
		return fmt.Errorf("the coefficients: %w", errTruncated)
	}
	return nil
}

// predict reads how the macroblock at x, y is predicted: from what, and
// the vector of each of its blocks.
func (m *macroblocks) predict(x, y int, vectors *[6]vector) reference {
	d := m.d
	at := d.motions.at(x, y)
	near := d.motions.search(at, previous)
	coded := m.r.mode(&d.trees[near.availability][m.last], m.last)
	m.last = coded
	from := modeReference[coded]
	if from == golden {
		near = d.motions.search(at, golden)
	}
	if coded == interFour {
		*vectors = m.r.four(&near, &d.next.vectors)
	} else {
		v := near.vector(coded, m.r, &d.next.vectors)
		*vectors = [6]vector{v, v, v, v, v, v}
	}
	d.motions.motions[at] = motion{from, vectors[3]}
	return from
}

// vector is the vector of a mode.
func (c *candidates) vector(m mode, r *boolReader, probs *[2]vectorProbs) vector {
	switch m {
	case interNew, goldenNew:
		return c.base.plus(r.vector(probs))
	case interNearest, goldenNearest:
		return c.nearest
	case interNear, goldenNear:
		return c.near
	}
	return vector{}
}

// four reads the vectors of a macroblock with one for each block of luma.
func (r *boolReader) four(near *candidates, probs *[2]vectorProbs) [6]vector {
	blockModes := [4]mode{interZero, interNew, interNearest, interNear}
	var coded [4]mode
	for n := range coded {
		coded[n] = blockModes[r.number(2)]
	}
	var v [6]vector
	var sum vector
	for n, m := range coded {
		v[n] = near.vector(m, r, probs)
		sum = sum.plus(v[n])
	}
	mean := vector{quarter(sum.x), quarter(sum.y)}
	v[4], v[5] = mean, mean
	return v
}

// quarter is a quarter of v, half rounded away from zero.
func quarter(v int32) int32 {
	if v < 0 {
		return -((2 - v) >> 2)
	}
	return (v + 2) >> 2
}

// block decodes block n of the macroblock at x, y.
func (m *macroblocks) block(n, x, y int, from reference, v vector) error {
	d, place := m.d, blockPlaces[n]
	kind, across := luma, 2
	if place.plane != 0 {
		kind, across = chroma, 1
	}
	column, row := x*across+place.x, y*across+place.y
	above, left := &d.dcs.above[place.plane][column], &d.dcs.left[place.plane][place.y]

	b := block{kind: kind, context: context(above, left), scan: &m.scan, quantizer: m.quantizers[1], into: &d.coeffs}
	value, end := int32(0), 0
	if m.huffman != nil {
		var ok bool
		if value, end, ok = m.huffman.read(&b); !ok {
			return fmt.Errorf("block %d: an end of block for its DC", n)
		}
	} else {
		value, end = d.bool.read(&b)
	}
	here := dc{from: from, coded: value != 0, value: value + d.dcs.predict(place.plane, above, left, from)}
	*above, *left = here, here
	d.dcs.last[place.plane][from] = here.value
	d.coeffs[0] = int16(here.value * m.quantizers[0]) //nolint:gosec // it wraps

	dst := m.f[place.plane].block(column*blockSize, row*blockSize)
	switch from {
	case previous:
		d.next.predictor.block(dst, &d.previous[place.plane], column*blockSize, row*blockSize, v, kind)
	case golden:
		d.next.predictor.block(dst, &d.golden[place.plane], column*blockSize, row*blockSize, v, kind)
	default:
		dst.fill(128)
	}
	if end <= 1 {
		dst.add(flat(d.coeffs[0]))
		d.coeffs[0] = 0
		return nil
	}
	d.diff.inverse(&d.coeffs)
	dst.addResidual(&d.diff)
	d.coeffs = coefficients{}
	return nil
}

// predict is what the DC of a block from from is coded as the difference
// to (section 14).
func (f *dcField) predict(plane int, above, left *dc, from reference) int32 {
	switch {
	case above.from == from && left.from == from:
		return (above.value + left.value) / 2
	case above.from == from:
		return above.value
	case left.from == from:
		return left.value
	}
	return f.last[plane][from]
}
