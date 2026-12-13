package render

import "github.com/stubbedev/lys/lib/text"

// Spacing is CSS letter-spacing and word-spacing in px: shaping adds
// Letter after every cluster and Word after every word separator, to
// the advances themselves, so measuring, caret placement, wrapping and
// painting agree.
type Spacing struct {
	Letter, Word float64
}

type spaceable interface {
	Font
	shapeUncached(s string, px float64, d text.Direction, sp Spacing) *ShapedText
	heard(s *ShapedText) *ShapedText
	caches() *fontCaches
}

type spaced struct {
	font spaceable
	sp   Spacing
}

// WithSpacing returns f shaping under sp, replacing any spacing f
// already shapes under. A zero sp returns f unspaced.
func WithSpacing(f Font, sp Spacing) Font {
	base, _ := f.unspaced()
	if sp == (Spacing{}) {
		return base
	}
	return spaced{font: base, sp: sp}
}

// SpacingOf returns the font f shapes with and the spacing it adds: f
// itself and zero spacing for a font WithSpacing did not return, nil
// for nil.
func SpacingOf(f Font) (Font, Spacing) {
	if f == nil {
		return nil, Spacing{}
	}
	return f.unspaced()
}

func (t *Typeface) unspaced() (spaceable, Spacing) { return t, Spacing{} }

func (c *Chain) unspaced() (spaceable, Spacing) { return c, Spacing{} }

func (f spaced) unspaced() (spaceable, Spacing) { return f.font, f.sp }

// fontKey is f's identity in the shaping caches' keys: its font's and
// its spacing.
type fontKey struct {
	id cacheID
	sp Spacing
}

func (f spaced) key() fontKey { return fontKey{id: f.font.caches().id, sp: f.sp} }

func (f spaced) Metrics() FaceMetrics { return f.font.Metrics() }

func (f spaced) Shape(s string, px float64) *ShapedText {
	return f.ShapeDir(s, px, text.DirectionAuto)
}

func (f spaced) ShapeDir(s string, px float64, d text.Direction) *ShapedText {
	return shapeDir(f, s, px, d)
}

func (f spaced) ShapeRune(r rune, px float64) *ShapedText {
	return shapeRune(f, r, px)
}

func (f spaced) ShapeRunes(rs []rune, px float64) *ShapedText {
	return f.ShapeDirRunes(rs, px, text.DirectionAuto)
}

func (f spaced) ShapeDirRunes(rs []rune, px float64, d text.Direction) *ShapedText {
	return shapeDirRunes(f, rs, px, d)
}

func shapeDir(f spaced, s string, px float64, d text.Direction) *ShapedText {
	return f.font.heard(cachedShape(f, px, s, d, func() *ShapedText { return f.font.shapeUncached(s, px, d, f.sp) }))
}

func shapeRune(f spaced, r rune, px float64) *ShapedText {
	return f.font.heard(cachedShapeRune(f, px, r, func() *ShapedText {
		return f.font.shapeUncached(string(r), px, text.DirectionAuto, f.sp)
	}))
}

func shapeDirRunes(f spaced, rs []rune, px float64, d text.Direction) *ShapedText {
	return f.font.heard(cachedShapeRunes(f, px, rs, d, func() *ShapedText {
		return f.font.shapeUncached(string(rs), px, d, f.sp)
	}))
}

func (f spaced) Draw(cv *Canvas, s *ShapedText, x, baselineY int, col Color) {
	s.Draw(cv, x, baselineY, col)
}

func (f spaced) DrawAligned(cv *Canvas, s string, box Rect, px float64, col Color, h Alignment) *ShapedText {
	return drawAligned(cv, f, s, box, px, col, h, text.DirectionAuto)
}

func (f spaced) DrawAlignedDir(cv *Canvas, s string, box Rect, px float64, col Color, h Alignment, d text.Direction) *ShapedText {
	return drawAligned(cv, f, s, box, px, col, h, d)
}
