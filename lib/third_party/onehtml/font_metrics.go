package onehtml

import "github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"

// FontQuery names a font whose measurements are wanted: the computed font
// properties of the element the length is on (or of the root element, for the
// r-prefixed units).
type FontQuery struct {
	// Families is the computed font-family list in order: names without
	// quotes, generic families by their keyword ("serif", "monospace").
	Families []string
	// Weight is the computed font-weight, 1 to 1000.
	Weight float64
	// Style is the computed font-style: "normal", "italic", "oblique" or
	// "oblique" with an angle ("oblique 10deg").
	Style string
	// Stretch is the computed font-stretch as a percentage; 100 is normal.
	Stretch float64
	// WritingMode is the computed writing-mode: "horizontal-tb",
	// "vertical-rl", "vertical-lr", "sideways-rl" or "sideways-lr".
	WritingMode string
	// TextOrientation is the computed text-orientation: "mixed", "upright"
	// or "sideways". In a vertical writing mode with "upright" the glyphs
	// stand upright, so the ZeroAdvance wanted is the advance along the
	// column (the glyph's height), as ch is measured there (CSS Values 4,
	// section 6.1.1). Otherwise it is the horizontal advance.
	TextOrientation string
}

// FontMetrics are measurements of a font in units of its font size (em). A
// field that is zero is unknown and gets the estimate.
type FontMetrics struct {
	// XHeight is the height of a lowercase x, which the ex and rex units are.
	XHeight float64
	// ZeroAdvance is the advance of the digit zero, which ch and rch are.
	ZeroAdvance float64
	// CapHeight is the height of a capital letter, which cap and rcap are.
	CapHeight float64
	// IdeographAdvance is the advance of a CJK water ideograph (U+6C34),
	// which ic and ric are.
	IdeographAdvance float64
}

// FontMetricsFunc measures the primary font of a [FontQuery]: the first
// family in the list that the caller has a face for. It is how the ex, ch,
// cap and ic units (and their root-relative forms) get real values, since the
// library has no fonts of its own. It may return the zero [FontMetrics] when
// it does not know the font. It is called while styles are computed, from any
// goroutine that reads them, and answers are kept per distinct query, so it
// must be safe for concurrent use and should be cheap.
type FontMetricsFunc func(FontQuery) FontMetrics

// WithFontMetrics supplies font measurements for the font-relative units
// ex, ch, cap and ic, and rex, rch, rcap and ric. Without it, or where f
// returns zero, ex and ch are half an em, cap 0.7 em and ic one em (CSS
// Values 4, section 6.1.1, for unknown metrics; ch is a whole em in upright
// vertical text, where the zero is taller than wide). [Styles.Restyle] keeps the
// function of the styles it comes from; [Styles.WithContext] needs it again
// among its options when the media features change.
func WithFontMetrics(f FontMetricsFunc) StyleOption {
	return func(c *styleConfig) { c.metrics = f }
}

// styleMetrics adapts a FontMetricsFunc to the style package's hook.
func styleMetrics(f FontMetricsFunc) func(style.FontSpec) [4]float64 {
	if f == nil {
		return nil
	}
	return func(q style.FontSpec) [4]float64 {
		m := f(FontQuery{Families: q.Families, Weight: q.Weight, Style: q.Style, Stretch: q.Stretch, WritingMode: q.WritingMode, TextOrientation: q.TextOrientation})
		return [4]float64{m.XHeight, m.ZeroAdvance, m.CapHeight, m.IdeographAdvance}
	}
}
