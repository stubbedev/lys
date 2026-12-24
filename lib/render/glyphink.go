package render

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

// GlyphInk is where gid's ink reaches, in font units with y up from the
// baseline: a rect that holds its outline, slanted as a synthetic oblique
// draws it, its bitmap, and everything its color rendering paints. The rect
// is empty for a glyph that draws nothing, and ok is false when its extents
// are unknown.
func (t *Typeface) GlyphInk(gid font.GID) (r Rect, ok bool) {
	color := t.colorOf(gid).ink
	ext, ok := t.face.GlyphExtents(gid)
	if !ok || ext.Width == 0 || ext.Height == 0 {
		return color, ok || !color.Empty()
	}
	top := float64(ext.YBearing)
	bottom := top + float64(ext.Height)
	left := float64(ext.XBearing) + math.Min(float64(t.slant*top), float64(t.slant*bottom))
	right := float64(ext.XBearing+ext.Width) + math.Max(float64(t.slant*top), float64(t.slant*bottom))
	return color.Union(RectAround(left, bottom, right, top)), true
}

// glyphInk is where p's ink reaches on the device: x0 to x1 across, ya at
// its top and yb at its bottom; empty for a glyph that draws nothing, and
// false when its extents are unknown.
func glyphInk(p GlyphPen) (x0, ya, x1, yb float64, empty, ok bool) {
	r, known := p.Face.GlyphInk(p.GID)
	if !known || r.Empty() {
		return 0, 0, 0, 0, known, known
	}
	return p.X + float64(float64(r.X)*p.Scale), p.Y - float64(float64(r.Y+r.H)*p.Scale),
		p.X + float64(float64(r.X+r.W)*p.Scale), p.Y - float64(float64(r.Y)*p.Scale), false, true
}
