package render

import "math"

// maxTextChangeGlyphs bounds the glyphs TextChange compares: a longer
// line reports no change it can vouch for, and its caller repaints it.
const maxTextChangeGlyphs = 64

// TextChange is the logical rect whose pixels differ between drawing a
// with its pen at logical (ax, aBase) and drawing b at (bx, bBase), on
// a canvas of device scale num/denom, as Draw draws them: the ink of
// every glyph one of the two draws that the other does not draw with
// the same face and size at the same device pen, rounded out with a
// device pixel for antialiasing. A glyph both draw at the same pen
// lands the same pixels, so a clock's minute repaints its last digit
// alone. ok is false when it cannot vouch for the rect: a glyph's
// extents are unknown, or a line holds more than maxTextChangeGlyphs.
func TextChange(a *ShapedText, ax, aBase int, b *ShapedText, bx, bBase int, num, denom int) (Rect, bool) {
	var pa, pb [maxTextChangeGlyphs]glyphPen
	na, oka := devicePens(a, ax, aBase, num, denom, &pa)
	nb, okb := devicePens(b, bx, bBase, num, denom, &pb)
	if !oka || !okb {
		return Rect{}, false
	}
	var matched [maxTextChangeGlyphs]bool
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	grow := func(p glyphPen) bool {
		x0, ya, x1, yb, empty, known := glyphInk(p)
		if !empty {
			minX, maxX = math.Min(minX, math.Min(x0, x1)), math.Max(maxX, math.Max(x0, x1))
			minY, maxY = math.Min(minY, math.Min(ya, yb)), math.Max(maxY, math.Max(ya, yb))
		}
		return known
	}
	for _, p := range pa[:na] {
		same := false
		for j, q := range pb[:nb] {
			if !matched[j] && q == p {
				matched[j], same = true, true
				break
			}
		}
		if !same && !grow(p) {
			return Rect{}, false
		}
	}
	for j, q := range pb[:nb] {
		if !matched[j] && !grow(q) {
			return Rect{}, false
		}
	}
	if minX > maxX {
		return Rect{}, true
	}
	dev := float64(num) / float64(denom)
	l, t := int(math.Floor((minX-1)/dev)), int(math.Floor((minY-1)/dev))
	r, btm := int(math.Ceil((maxX+1)/dev)), int(math.Ceil((maxY+1)/dev))
	return Rect{X: l, Y: t, W: r - l, H: btm - t}, true
}

// devicePens fills pens with s's glyphs at their device pens, as Draw
// places them with its pen at logical (x, baseline); false past
// maxTextChangeGlyphs.
func devicePens(s *ShapedText, x, baseline, num, denom int, pens *[maxTextChangeGlyphs]glyphPen) (int, bool) {
	if s.glyphCount() > maxTextChangeGlyphs {
		return 0, false
	}
	dev := float64(num) / float64(denom)
	base := float64(divFloor(2*baseline*num+denom, 2*denom))
	n := 0
	for _, p := range s.pens(float64(float64(x)*dev), base, dev) {
		pens[n] = p
		n++
	}
	return n, true
}

// glyphInk is where p's outline reaches on the device, slanted as a
// synthetic oblique draws it: x0 to x1 across, ya at its top bearing
// and yb at its bottom; empty for an outline of no size, and false
// when its extents are unknown.
func glyphInk(p glyphPen) (x0, ya, x1, yb float64, empty, ok bool) {
	ext, known := p.face.face.GlyphExtents(p.gid)
	if !known {
		return 0, 0, 0, 0, false, false
	}
	if ext.Width == 0 || ext.Height == 0 {
		return 0, 0, 0, 0, true, true
	}
	top := float64(ext.YBearing)
	bottom := top + float64(ext.Height)
	shear := float64(math.Abs(p.face.slant) * math.Max(math.Abs(top), math.Abs(bottom)))
	x0 = p.x + float64((float64(ext.XBearing)-shear)*p.scale)
	x1 = p.x + float64((float64(ext.XBearing+ext.Width)+shear)*p.scale)
	return x0, p.y - float64(top*p.scale), x1, p.y - float64(bottom*p.scale), false, true
}
