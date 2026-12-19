package onerender

import (
	"math"
	"strconv"
)

// FontSizeAdjustMetric is what a font-size-adjust value is measured in (CSS
// Fonts 4 section 2.5.3).
type FontSizeAdjustMetric uint8

// The metrics. The zero value, [FontSizeAdjustNone], is font-size-adjust: none.
const (
	FontSizeAdjustNone FontSizeAdjustMetric = iota
	FontSizeAdjustEx
	FontSizeAdjustCap
	FontSizeAdjustCh
	FontSizeAdjustIcWidth
	FontSizeAdjustIcHeight
)

// FontSizeAdjust is the computed font-size-adjust: a metric and either a
// number or the first available font's own value of it (from-font). The zero
// value is none.
type FontSizeAdjust struct {
	Metric   FontSizeAdjustMetric
	FromFont bool
	Value    float64
}

// parseSizeAdjust reads a computed font-size-adjust. Anything that is not
// none, a non-negative number, from-font or a metric keyword with one of
// those is none, as an invalid declaration would leave it.
func parseSizeAdjust(v string) FontSizeAdjust {
	f := splitSpaces(asciiLower(trimSpace(v)))
	if len(f) == 0 || len(f) > 2 {
		return FontSizeAdjust{}
	}
	metric := FontSizeAdjustEx
	if len(f) == 2 {
		switch f[0] {
		case "ex-height":
			metric = FontSizeAdjustEx
		case "cap-height":
			metric = FontSizeAdjustCap
		case "ch-width":
			metric = FontSizeAdjustCh
		case "ic-width":
			metric = FontSizeAdjustIcWidth
		case "ic-height":
			metric = FontSizeAdjustIcHeight
		default:
			return FontSizeAdjust{}
		}
		f = f[1:]
	}
	if f[0] == "from-font" {
		return FontSizeAdjust{Metric: metric, FromFont: true}
	}
	// A CSS number has digits, a point, a sign and an exponent only; Go's parser
	// would also take inf, nan, hexadecimal and underscores.
	for i := 0; i < len(f[0]); i++ {
		if c := f[0][i]; c >= 'a' && c != 'e' || c == '_' || c == 'x' {
			return FontSizeAdjust{}
		}
	}
	n, err := strconv.ParseFloat(f[0], 64)
	if err != nil || n < 0 || n != n {
		return FontSizeAdjust{}
	}
	return FontSizeAdjust{Metric: metric, Value: n}
}

// key is the adjust's contribution to a font chain's cache key.
func (a FontSizeAdjust) key() string {
	if a.Metric == FontSizeAdjustNone {
		return ""
	}
	if a.FromFont {
		return "|a" + strconv.Itoa(int(a.Metric)) + "f"
	}
	return "|a" + strconv.Itoa(int(a.Metric)) + ":" + strconv.FormatFloat(a.Value, 'f', -1, 64)
}

// aspect returns the face's value of a metric as a fraction of the font size
// (with the face's size-adjust descriptor applied), or 0 when the face has no
// such value. Measured values are cached on the face.
func (ff *FontFace) aspect(metric FontSizeAdjustMetric) float64 {
	return ff.aspectRaw(metric) * ff.over.sizeAdjust
}

// aspectRaw is aspect without the size-adjust descriptor, so that sizes
// computed from it do not pick up rounding of a factor that cancels out.
func (ff *FontFace) aspectRaw(metric FontSizeAdjustMetric) float64 {
	if metric == FontSizeAdjustNone || int(metric) >= len(ff.aspects) {
		return 0
	}
	if v := ff.aspects[metric]; v != 0 {
		return v - 1 // stored offset by one so that 0 means not yet measured
	}
	v := ff.measureAspect(metric)
	ff.aspects[metric] = v + 1
	return v
}

func (ff *FontFace) measureAspect(metric FontSizeAdjustMetric) float64 {
	em := ff.upem
	if em <= 0 {
		return 0
	}
	var units float64
	switch metric {
	case FontSizeAdjustEx:
		units = float64(ff.m.XHeight)
		if units == 0 {
			units = ff.glyphTop('x')
		}
	case FontSizeAdjustCap:
		units = float64(ff.m.CapHeight)
		if units == 0 {
			units = ff.glyphTop('H')
		}
	case FontSizeAdjustCh:
		if g := ff.Face.GlyphIndex('0'); g != 0 {
			units = float64(ff.Face.Advance(g))
		}
	case FontSizeAdjustIcWidth:
		// A font without the water ideograph measures ic as 1em (CSS Values 4
		// section 6.1.1).
		units = em
		if g := ff.Face.GlyphIndex(0x6C34); g != 0 {
			units = float64(ff.Face.Advance(g))
		}
	case FontSizeAdjustIcHeight:
		units = em
	}
	if units <= 0 {
		return 0
	}
	return units / em
}

// glyphTop returns the top of a character's outline in font units, or 0.
func (ff *FontFace) glyphTop(r rune) float64 {
	g := ff.Face.GlyphIndex(r)
	if g == 0 {
		return 0
	}
	tight, _, err := ff.Face.GlyphBounds(g)
	if err != nil || tight.MaxY <= 0 {
		return 0
	}
	return float64(tight.MaxY)
}

// sizeFor returns the size to draw a face at when the chain's font-size-adjust
// applies: the font size scaled so the face's chosen metric equals the
// adjust value times the font size. A face without the metric keeps the font
// size.
func (c *fontChain) sizeFor(ff *FontFace, size float64) float64 {
	a := c.adj
	if a.Metric == FontSizeAdjustNone || ff == nil {
		return size
	}
	want := a.Value
	if a.FromFont {
		if c.primary == nil {
			return size
		}
		want = c.primary.aspect(a.Metric)
		if want == 0 {
			return size
		}
	}
	if want == 0 {
		return 0
	}
	have := ff.aspectRaw(a.Metric)
	if have == 0 {
		return size
	}
	// Observed in browsers: the adjusted size is cut to 1/64 px, which
	// decides rounding of ascent and descent at the boundary. The cut
	// applies to the size the face is drawn at, size-adjust included; the
	// descriptor itself cancels out, because font-size-adjust overrides it
	// (CSS Fonts 5 section 2.2).
	sa := ff.over.sizeAdjust
	if sa <= 0 {
		sa = 1
	}
	return math.Floor(float64(size*want)/have*64) / 64 / sa
}

// drawSize is the size glyph outlines are drawn at for a run measured at
// size: the face's size-adjust descriptor scales outlines along with the
// advances (CSS Fonts 5 section 2.2).
func (ff *FontFace) drawSize(size float64) float64 {
	if ff != nil && ff.over.sizeAdjust > 0 {
		return float64(size * ff.over.sizeAdjust)
	}
	return size
}
