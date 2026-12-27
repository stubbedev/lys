package theora

import "encoding/binary"

const (
	intraPrediction = iota
	interPrediction
)

// intraLevel is what an intra block is predicted as.
const intraLevel = 128

// reconstruct decodes the frame parsed into f (sections 7.9 and 7.10)
// and clears its coefficients.
func (d *Decoder) reconstruct(f *frame) {
	limit := d.setup.filterLimits[d.header.qualities[0]]
	d.taper.set(int(limit))
	for i := range f {
		d.reconstructPlane(f, i)
		if limit > 0 {
			l := d.layout.planes[i]
			d.taper.filter(&f[i], d.blocks[l.first:l.first+l.blocks()], l.width)
		}
	}
}

func (d *Decoder) reconstructPlane(f *frame, pi int) {
	dst := &f[pi]
	xUnit, yUnit := 2, 2
	if pi > 0 {
		xs, ys := d.info.Format.Shifts()
		xUnit, yUnit = xUnit<<xs, yUnit<<ys
	}
	b := d.layout.planes[pi].first
	for y := 0; y < dst.height; y += blockSize {
		for x := 0; x < dst.width; x += blockSize {
			s := &d.blocks[b]
			at := dst.row(y) + x
			switch {
			case !s.coded:
				dst.copyBlock(at, &d.previous[pi], at)
			case s.reference == refNone:
				dst.fillBlock(at, intraLevel)
				d.addResidue(dst, at, b, pi, intraPrediction)
			default:
				ref := &d.previous[pi]
				if s.reference == refGolden {
					ref = &d.golden[pi]
				}
				dst.predict(ref, x, y, s.motion, xUnit, yUnit)
				d.addResidue(dst, at, b, pi, interPrediction)
			}
			b++
		}
	}
}

// addResidue adds the inverse transform of block b's coefficients, which
// it clears, to its predictor at at. A block of a DC coefficient alone
// takes a transform of its own, whose rounding differs.
func (d *Decoder) addResidue(dst *plane, at, b, pi, prediction int) {
	s, c := &d.blocks[b], &d.coeffs[b]
	dc := int32(c[0]) * int32(d.setup.quant[d.header.qualities[0]][prediction][pi][0])
	if s.coeffs < 2 {
		c[0] = 0
		dst.addConstant(at, int32(int16((dc+15)>>5))) //nolint:gosec // wraps as section 7.9.4 has it
		return
	}
	var res residue
	res[0] = int32(int16(dc)) //nolint:gosec // wraps as section 7.9.2 has it
	c[0] = 0
	q := &d.setup.quant[d.header.qualities[s.quality]][prediction][pi]
	for z := 1; z < int(s.coeffs); z++ {
		if v := c[z&(blockCoeffs-1)]; v != 0 {
			res[zigzag[z&(blockCoeffs-1)]] = int32(int16(int32(v) * int32(q[z&(blockCoeffs-1)]))) //nolint:gosec // wraps as section 7.9.2 has it
			c[z&(blockCoeffs-1)] = 0
		}
	}
	res.inverse()
	dst.addBlock(at, &res)
}

// The block operations take the offset of the leftmost sample of a
// block's bottom row.

func (p *plane) copyBlock(at int, from *plane, src int) {
	for range blockSize {
		copy(p.pix[at:at+blockSize], from.pix[src:src+blockSize])
		at -= p.width
		src -= from.width
	}
}

func (p *plane) fillBlock(at int, v uint8) {
	for range blockSize {
		row := p.pix[at : at+blockSize]
		for i := range row {
			row[i] = v
		}
		at -= p.width
	}
}

func (p *plane) addConstant(at int, v int32) {
	if v == 0 {
		return
	}
	for range blockSize {
		row := p.pix[at : at+blockSize]
		for i, s := range row {
			row[i] = clamp(int32(s) + v)
		}
		at -= p.width
	}
}

func (p *plane) addBlock(at int, res *residue) {
	for y := 0; y < blockCoeffs; y += blockSize {
		row, add := p.pix[at:at+blockSize], res[y:y+blockSize]
		for i, v := range add {
			row[i] = clamp(int32(row[i]) + v)
		}
		at -= p.width
	}
}

func clamp(v int32) uint8 {
	return uint8(max(0, min(v, 255)))
}

// predict fills the block at column x and row y of p from ref, moved by
// v, whose components count xUnit and yUnit to a sample. A vector between
// samples averages two whole ones: v truncated towards zero and away from
// it, whichever of its components have a fraction (section 7.9.1).
func (p *plane) predict(ref *plane, x, y int, v vector, xUnit, yUnit int) {
	at := p.row(y) + x
	x1, x2 := wholeSamples(int(v.x), xUnit)
	y1, y2 := wholeSamples(int(v.y), yUnit)
	var edges [2][blockCoeffs]uint8
	a := ref.block(x+x1, y+y1, &edges[0])
	if x1 == x2 && y1 == y2 {
		for range blockSize {
			copy(p.pix[at:at+blockSize], a.pix[a.at:a.at+blockSize])
			at -= p.width
			a.at += a.step
		}
		return
	}
	b := ref.block(x+x2, y+y2, &edges[1])
	for range blockSize {
		row := p.pix[at : at+blockSize : at+blockSize]
		first, second := a.pix[a.at:a.at+blockSize:a.at+blockSize], b.pix[b.at:b.at+blockSize:b.at+blockSize]
		binary.NativeEndian.PutUint64(row, meanBytes(binary.NativeEndian.Uint64(first), binary.NativeEndian.Uint64(second)))
		at -= p.width
		a.at += a.step
		b.at += b.step
	}
}

// meanBytes is the mean of each byte of a and b, rounded down.
func meanBytes(a, b uint64) uint64 {
	const lowBits = 0x0101010101010101
	return a&b + (a^b)&^lowBits>>1
}

// wholeSamples is v, which counts unit to a sample, rounded towards zero
// and away from it.
func wholeSamples(v, unit int) (toward, away int) {
	toward = v / unit
	switch {
	case v%unit > 0:
		return toward, toward + 1
	case v%unit < 0:
		return toward, toward - 1
	}
	return toward, toward
}

// samples are a block's: its bottom row at at, each row above step on.
type samples struct {
	pix      []uint8
	at, step int
}

// block is the samples of p at column x and row y, in edge with the
// nearest ones repeated where the block leaves the plane.
func (p *plane) block(x, y int, edge *[blockCoeffs]uint8) samples {
	if x >= 0 && y >= 0 && x+blockSize <= p.width && y+blockSize <= p.height {
		return samples{pix: p.pix, at: p.row(y) + x, step: -p.width}
	}
	for by := range blockSize {
		row := p.row(max(0, min(y+by, p.height-1)))
		for bx := range blockSize {
			edge[by*blockSize+bx] = p.pix[row+max(0, min(x+bx, p.width-1))]
		}
	}
	return samples{pix: edge[:], step: blockSize}
}
