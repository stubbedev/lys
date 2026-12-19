package css

import (
	"image/color"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// ColorSpace names a colour space by its CSS Color 4 name.
type ColorSpace string

// The colour spaces a [Color] can be in and converted to. HSL and HWB are
// the legacy cylinder forms of sRGB.
const (
	SRGB            ColorSpace = "srgb"
	SRGBLinear      ColorSpace = "srgb-linear"
	DisplayP3       ColorSpace = "display-p3"
	DisplayP3Linear ColorSpace = "display-p3-linear"
	A98RGB          ColorSpace = "a98-rgb"
	ProPhotoRGB     ColorSpace = "prophoto-rgb"
	Rec2020         ColorSpace = "rec2020"
	XYZD50          ColorSpace = "xyz-d50"
	XYZD65          ColorSpace = "xyz-d65"
	Lab             ColorSpace = "lab"
	LCH             ColorSpace = "lch"
	OKLab           ColorSpace = "oklab"
	OKLCH           ColorSpace = "oklch"
	HSL             ColorSpace = "hsl"
	HWB             ColorSpace = "hwb"
)

// Color is a parsed CSS colour: three coordinates in a colour space and an
// alpha, any of which may be "missing" (the keyword none). Hue angles are in
// degrees; the coordinates are as CSS Color 4 writes them for the space
// (percentages as 0..100 for lab, hsl and hwb lightness and so on).
//
// The zero Color is transparent black in sRGB. A colour keeps whether it was
// written in a legacy syntax (hex, named, rgb(), hsl(), hwb()), which decides
// how [Color.String] serializes it.
type Color struct {
	c       style.Color
	current bool
	system  string
}

// ColorOption configures [ParseColor].
type ColorOption func(*colorConfig)

type colorConfig struct{ dark bool }

// WithDarkScheme resolves light-dark() and the system colours for the dark
// colour scheme; the default is the light scheme.
func WithDarkScheme() ColorOption { return func(c *colorConfig) { c.dark = true } }

// ParseColor parses text as one colour: named colours, hex in 3, 4, 6 and 8
// digits, rgb(), rgba(), hsl(), hsla(), hwb(), lab(), lch(), oklab(),
// oklch(), color() with the predefined spaces, color-mix(), relative colours,
// light-dark(), system colours and currentcolor (CSS Color 4 and 5).
// Keywords match ASCII case-insensitively and surrounding white space is
// ignored.
//
// currentcolor has no value of its own: the colour returned reports
// [Color.IsCurrentColor] and has no meaningful coordinates. It returns
// [ErrInvalid] for anything else that is not one colour, and an error
// matching [ErrLimit] for text over 16 MiB.
func ParseColor(text string, opts ...ColorOption) (Color, error) {
	if err := checkSize(text); err != nil {
		return Color{}, err
	}
	var cfg colorConfig
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	c, cur, sys, ok := style.ParseColorValue(text, cfg.dark)
	if !ok {
		return Color{}, ErrInvalid
	}
	return Color{c: c, current: cur, system: sys}, nil
}

// NewColor builds a colour from coordinates in a space. A NaN coordinate or
// alpha is a missing component (none). It returns [ErrInvalid] for an
// unknown space. The result is not in a legacy syntax.
func NewColor(space ColorSpace, c0, c1, c2, alpha float64) (Color, error) {
	sp, ok := style.SpaceByName(string(space))
	if !ok {
		return Color{}, ErrInvalid
	}
	col := style.Color{Space: sp, C: [3]float64{c0, c1, c2}, Alpha: alpha}
	for i, v := range col.C {
		if math.IsNaN(v) {
			col.C[i] = 0
			col.Missing |= 1 << i
		}
	}
	if math.IsNaN(alpha) {
		col.Alpha = 1
		col.Missing |= 8
	}
	return Color{c: col}, nil
}

// Space returns the space the coordinates are in, as written (a colour
// written as hex or rgb() is in [SRGB]). It is "" for currentcolor.
func (c Color) Space() ColorSpace {
	if c.current {
		return ""
	}
	return ColorSpace(c.c.Space.SpaceName())
}

// Component returns coordinate i (0 to 2) and whether it is missing (none);
// a missing coordinate is returned as 0. Out-of-range i returns 0, false.
func (c Color) Component(i int) (v float64, none bool) {
	if i < 0 || i > 2 || c.current {
		return 0, false
	}
	if c.c.Missing&(1<<i) != 0 {
		return 0, true
	}
	return c.c.C[i], false
}

// Alpha returns the alpha, 0 to 1 as written (not clamped), and whether it
// is missing (none).
func (c Color) Alpha() (a float64, none bool) {
	if c.current {
		return 0, false
	}
	if c.c.Missing&8 != 0 {
		return 0, true
	}
	return c.c.Alpha, false
}

// IsCurrentColor reports that the colour was the keyword currentcolor.
func (c Color) IsCurrentColor() bool { return c.current }

// SystemName returns the system colour keyword (Canvas, ButtonText, ...) the
// colour was written as, in lower case, or "".
func (c Color) SystemName() string { return c.system }

// Convert returns the colour in another space (CSS Color 4 §12). A conversion
// to a polar space marks the hue missing when the colour has no chroma. It
// returns [ErrInvalid] for an unknown space or for currentcolor.
func (c Color) Convert(to ColorSpace) (Color, error) {
	sp, ok := style.SpaceByName(string(to))
	if !ok || c.current {
		return Color{}, ErrInvalid
	}
	return Color{c: c.c.To(sp)}, nil
}

// NRGBA returns the colour as 8-bit non-premultiplied sRGB, mapped into the
// sRGB gamut by the CSS Color 4 §14 algorithm (chroma reduction in OKLCH
// until the clipped colour is within a just noticeable difference of 0.02).
// A missing coordinate counts as zero. currentcolor gives transparent black.
func (c Color) NRGBA() color.NRGBA {
	if c.current {
		return color.NRGBA{}
	}
	r, g, b, a := c.c.GamutMapped()
	return color.NRGBA{R: r, G: g, B: b, A: uint8(math.Round(math.Max(0, math.Min(1, a)) * 255))}
}

// RGBA implements [color.Color], through [Color.NRGBA].
func (c Color) RGBA() (r, g, b, a uint32) { return c.NRGBA().RGBA() }

// String serializes the colour as CSSOM does for a computed value: rgb() or
// rgba() with 8-bit channels for a legacy colour, otherwise the colour's own
// function (color(display-p3 ...), oklch(...)). It is "currentcolor" for that
// keyword.
func (c Color) String() string {
	if c.current {
		return "currentcolor"
	}
	return c.c.String()
}
