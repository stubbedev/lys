package gpu

import "github.com/stubbedev/lys/lib/render"

// maxBands is the most quads around makes: the three rects of a hollow
// split an area into seven rows of quads, the outer two one quad and the
// others one on each side.
const maxBands = 12

// bandPixels is how many pixels a quad has to spare the shader to be worth
// drawing: a primitive is 176 bytes written, and read back for each of its
// corners, before its first pixel.
const bandPixels = 1024

// around is what of area a primitive that writes nothing in hollow has to
// draw, as quads that do not overlap: none for an area inside hollow, all
// of area as one where cutting it up would not pay for the primitives it
// takes (bandPixels), and otherwise the bands that cost least.
func around(area render.Rect, hollow render.Solid) (quads [maxBands]render.Rect, n int) {
	quads[0], n = area, 1
	cost := area.W*area.H + bandPixels
	for _, holes := range [...][]render.Rect{
		{hollow.Square},
		{hollow.Wide, hollow.Tall},
		{hollow.Wide, hollow.Square, hollow.Tall},
	} {
		bands, m := bandsAround(area, holes)
		c := m * bandPixels
		for _, b := range bands[:m] {
			c += b.W * b.H
		}
		if c < cost {
			quads, n, cost = bands, m, c
		}
	}
	return quads, n
}

// bandsAround is what of area lies outside holes, rects from the widest to
// the tallest each within the last one's rows and the next one's columns.
func bandsAround(area render.Rect, holes []render.Rect) (bands [maxBands]render.Rect, n int) {
	add := func(x0, y0, x1, y1 int) {
		if x1 > x0 && y1 > y0 {
			bands[n] = render.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
			n++
		}
	}
	right, end := area.X+area.W, area.Y+area.H
	for y := area.Y; y < end; {
		next := end
		var row render.Rect
		for _, h := range holes {
			h = h.Intersect(area)
			switch {
			case h.Empty() || h.Y+h.H <= y:
			case h.Y > y:
				next = min(next, h.Y)
			case row.Empty():
				row, next = h, min(next, h.Y+h.H)
			}
		}
		if row.Empty() {
			add(area.X, y, right, next)
		} else {
			add(area.X, y, row.X, next)
			add(row.X+row.W, y, right, next)
		}
		y = next
	}
	return bands, n
}
