package onerender

import (
	"math"

	"recursiveai.org/go/onefont"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

// inkMargin is how far, in px, hinting, baselines on whole device rows, a
// bitmap scaled to whole pixels and antialiasing put a glyph's pixels past
// its outline.
const inkMargin = 2

// ink is the box the run's pixels lie within, before any blur; empty for a
// run without glyphs or a font to draw them with. A run without X has every
// glyph at its origin.
func (s *GlyphRunSpec) ink() Rect {
	if s.Face == nil || s.Face.Face == nil || len(s.Glyphs) == 0 {
		return Rect{}
	}
	k := s.Size / float64(s.Face.Face.UnitsPerEm())
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	for i, g := range s.Glyphs {
		b := s.Face.glyphInk(g)
		x, y := s.Origin[0], s.Origin[1]
		if s.X != nil {
			x += s.X[i]
		}
		if s.Y != nil {
			y += s.Y[i]
		}
		bottom, top := float64(b.Y), float64(b.Y+b.H)
		leanBottom, leanTop := float64(s.SynthSlant*bottom), float64(s.SynthSlant*top)
		x0 = math.Min(x0, x+float64((float64(b.X)+math.Min(leanBottom, leanTop))*k))
		x1 = math.Max(x1, x+float64((float64(b.X+b.W)+math.Max(leanBottom, leanTop))*k))
		y0, y1 = math.Min(y0, y-float64(top*k)), math.Max(y1, y-float64(bottom*k))
	}
	m := float64(inkMargin)
	if s.SynthBold {
		m += s.Size / 12
	}
	return Rect{x0 - m, y0 - m, x1 - x0 + float64(2*m), y1 - y0 + float64(2*m)}
}

// glyphInk is where g's ink reaches, in font units with y up from the
// baseline. A blank glyph, which the rasterizer may show a box for, and one
// whose extents are unknown reach over the em.
func (f *FontFace) glyphInk(g uint16) render.Rect {
	if tf, err := f.Typeface(); err == nil {
		if r, ok := tf.GlyphInk(font.GID(g)); ok && !r.Empty() {
			return r
		}
	} else if tight, _, err := f.OutlineFont().GlyphBounds(onefont.GlyphID(g)); err == nil && tight.MaxX > tight.MinX {
		return render.RectAround(float64(tight.MinX), float64(tight.MinY), float64(tight.MaxX), float64(tight.MaxY))
	}
	em := int(f.Face.UnitsPerEm())
	return render.Rect{Y: -em / 4, W: em, H: em + em/4}
}
