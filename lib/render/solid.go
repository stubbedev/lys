package render

import "math"

// Solid is a part of a rounded box that the box covers whole, every pixel
// of it at coverage exactly 1: three rects about one middle, each as large
// as its shape allows. Wide reaches the box's sides between its corners,
// Tall its top and bottom, and Square the middle of each corner's arc; a
// box with square corners has all three the same. One the box has no room
// for is empty.
type Solid struct{ Wide, Square, Tall Rect }

// SolidOf is the solid part of the rounded box b (x0, y0, x1, y1) with
// per-corner radii rc, clockwise from the top left, as [BoxDistance]
// measures them.
func SolidOf(b, rc [4]float32) Solid {
	const edge = 0.5
	sides := [4]float32{max(rc[0], rc[1]), max(rc[1], rc[2]), max(rc[2], rc[3]), max(rc[3], rc[0])}
	var corner, arc [4]float32
	for i, r := range sides {
		corner[i], arc[i] = max(edge, r), max(edge, r-float32((r-edge)*(math.Sqrt2/2)))
	}
	return Solid{
		Wide:   centersWithin(b, [4]float32{corner[0], edge, corner[2], edge}),
		Square: centersWithin(b, arc),
		Tall:   centersWithin(b, [4]float32{edge, corner[1], edge, corner[3]}),
	}
}

// centersWithin is the pixels whose centres lie in b pulled in by in (top,
// right, bottom, left).
func centersWithin(b, in [4]float32) Rect {
	x0, y0 := int(math.Ceil(float64(b[0]+in[3]-0.5))), int(math.Ceil(float64(b[1]+in[0]-0.5)))
	x1, y1 := int(math.Floor(float64(b[2]-in[1]-0.5)))+1, int(math.Floor(float64(b[3]-in[2]-0.5)))+1
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// largestIn is the most any one of s's rects covers of r.
func (s Solid) largestIn(r Rect) Rect {
	var most Rect
	for _, in := range [3]Rect{s.Wide, s.Square, s.Tall} {
		if in = in.Intersect(r); in.pixels() > most.pixels() {
			most = in
		}
	}
	return most
}

// shifted is s moved by (dx, dy).
func (s Solid) shifted(dx, dy int) Solid {
	return Solid{Wide: s.Wide.Shifted(dx, dy), Square: s.Square.Shifted(dx, dy), Tall: s.Tall.Shifted(dx, dy)}
}
