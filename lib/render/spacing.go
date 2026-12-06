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
}

type spaced struct {
	font spaceable
	sp   Spacing
}

// WithSpacing returns f shaping under sp, replacing any spacing f
// already shapes under. A zero sp returns f unspaced. f is a
// *Typeface, a *Chain, or a font WithSpacing returned; anything else
// panics.
func WithSpacing(f Font, sp Spacing) Font {
	base, _ := SpacingOf(f)
	if sp == (Spacing{}) {
		return base
	}
	s, ok := base.(spaceable)
	if !ok {
		panic("render.WithSpacing: a font that is no *Typeface or *Chain")
	}
	return spaced{font: s, sp: sp}
}

// SpacingOf returns the font f shapes with and the spacing it adds: f
// itself and zero spacing for a font WithSpacing did not return.
func SpacingOf(f Font) (Font, Spacing) {
	if s, ok := f.(spaced); ok {
		return s.font, s.sp
	}
	return f, Spacing{}
}

func (f spaced) Metrics() FaceMetrics { return f.font.Metrics() }

func (f spaced) Shape(s string, px float64) *ShapedText {
	return f.ShapeDir(s, px, text.DirectionAuto)
}

func (f spaced) ShapeDir(s string, px float64, d text.Direction) *ShapedText {
	return shapeDir(f.font, f, f.sp, s, px, d)
}

func (f spaced) ShapeRune(r rune, px float64) *ShapedText {
	return shapeRune(f.font, f, f.sp, r, px)
}

func (f spaced) ShapeRunes(rs []rune, px float64) *ShapedText {
	return f.ShapeDirRunes(rs, px, text.DirectionAuto)
}

func (f spaced) ShapeDirRunes(rs []rune, px float64, d text.Direction) *ShapedText {
	return shapeDirRunes(f.font, f, f.sp, rs, px, d)
}

func shapeDir(f spaceable, key Font, sp Spacing, s string, px float64, d text.Direction) *ShapedText {
	return f.heard(cachedShape(key, px, s, d, func() *ShapedText { return f.shapeUncached(s, px, d, sp) }))
}

func shapeRune(f spaceable, key Font, sp Spacing, r rune, px float64) *ShapedText {
	return f.heard(cachedShapeRune(key, px, r, func() *ShapedText {
		return f.shapeUncached(string(r), px, text.DirectionAuto, sp)
	}))
}

func shapeDirRunes(f spaceable, key Font, sp Spacing, rs []rune, px float64, d text.Direction) *ShapedText {
	return f.heard(cachedShapeRunes(key, px, rs, d, func() *ShapedText {
		return f.shapeUncached(string(rs), px, d, sp)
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
