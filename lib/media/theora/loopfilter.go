package theora

const (
	// The step across an edge the filter answers, (1020+4)>>3 at most.
	taperOffset = 127
	taperSize   = 256
)

// taper is the loop filter's response to the step across an edge
// (section 7.10): the step itself up to a limit, then falling back to
// nothing at twice that.
type taper struct {
	limit    int
	response [taperSize]int16
}

func (t *taper) set(limit int) {
	if limit == t.limit {
		return
	}
	t.limit = limit
	for i := range t.response {
		r := i - taperOffset
		size := max(r, -r)
		v := max(0, min(size, 2*limit-size))
		if r < 0 {
			v = -v
		}
		t.response[i] = int16(v)
	}
}

// filter filters the edges of p's coded blocks, given in raster order,
// width a row: a block's left and bottom ones, and its right and top
// ones where the block across them is not coded and so does not.
func (t *taper) filter(p *plane, blocks []blockState, width int) {
	for b := range blocks {
		if !blocks[b].coded {
			continue
		}
		x, y := b%width, b/width
		at := p.row(y*blockSize) + x*blockSize
		if x > 0 {
			t.edge(p.pix, at, 1, -p.width)
		}
		if y > 0 {
			t.edge(p.pix, at, -p.width, 1)
		}
		if x+1 < width && !blocks[b+1].coded {
			t.edge(p.pix, at+blockSize, 1, -p.width)
		}
		if b+width < len(blocks) && !blocks[b+width].coded {
			t.edge(p.pix, at-blockSize*p.width, -p.width, 1)
		}
	}
}

// edge filters the eight samples along an edge from at, the first past
// it. across is the step over the edge, along the one along it.
func (t *taper) edge(pix []uint8, at, across, along int) {
	for range blockSize {
		p0, p1 := int32(pix[at-2*across]), int32(pix[at-across])
		p2, p3 := int32(pix[at]), int32(pix[at+across])
		v := int32(t.response[(p0-3*p1+3*p2-p3+4)>>3+taperOffset])
		pix[at-across], pix[at] = clamp(p1+v), clamp(p2-v)
		at += along
	}
}
