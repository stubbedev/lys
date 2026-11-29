package render

import "math"

// InkOverhang is how far the text's glyph outlines reach past its line
// box, which is Advance wide and Ascent over Descent tall from the pen's
// start on the baseline: pixels at 1x, rounded out, with one more for
// antialiasing. ok is false when a glyph's extents are unknown, and the
// caller must assume any reach.
func (s *ShapedText) InkOverhang() (reach Insets, ok bool) {
	minX, maxX := 0.0, s.Advance()
	minY, maxY := -s.Ascent(), s.Descent()
	for _, p := range s.pens(0, 0, 1) {
		x0, ya, x1, yb, empty, known := glyphInk(p)
		if !known {
			return Insets{}, false
		}
		if empty {
			continue
		}
		minX, maxX = math.Min(minX, x0), math.Max(maxX, x1)
		minY, maxY = math.Min(minY, ya), math.Max(maxY, yb)
	}
	out := func(v float64) int { return int(math.Ceil(math.Max(v, 0))) + 1 }
	return Insets{
		Top:    out(-s.Ascent() - minY),
		Right:  out(maxX - s.Advance()),
		Bottom: out(maxY - s.Descent()),
		Left:   out(-minX),
	}, true
}
