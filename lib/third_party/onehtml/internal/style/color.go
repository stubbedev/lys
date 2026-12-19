package style

import (
	"math"
	"strings"
)

// Color is a resolved color value (CSS Color 4 §4 and §5): coordinates in a
// color space, an alpha, and which components are "missing" (the keyword none).
//
// Legacy marks a color written in a legacy syntax (hex, named, rgb(), hsl(),
// hwb() without none): its computed value serializes as rgb() or rgba() with 8-bit
// channels (§15.2). Other colors serialize in their own space.
type Color struct {
	Space   Space
	C       [3]float64
	Alpha   float64
	Missing uint8 // bit i: component i is none; bit 3: alpha is none
	Legacy  bool
}

const missingAlpha = 8

// RGBA returns the color as 8-bit sRGB channels and an alpha in 0..1, clamped
// to the sRGB gamut (no gamut mapping). Missing components count as zero.
func (c Color) RGBA() (r, g, b uint8, a float64) {
	s := c.To(SRGB)
	q := func(v float64) uint8 {
		if math.IsNaN(v) {
			return 0
		}
		return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255))
	}
	a = s.Alpha
	if c.Missing&missingAlpha != 0 {
		a = 0
	}
	return q(s.C[0]), q(s.C[1]), q(s.C[2]), a
}

// To converts the color to another space. Components missing in the source stay
// missing when the space is the same; a conversion to a polar space marks the hue
// missing when the color has no chroma (powerless, Color 4 §12.2).
func (c Color) To(sp Space) Color {
	if c.Space == sp {
		return c
	}
	var in [3]float64
	for i := range in {
		if c.Missing&(1<<i) == 0 {
			in[i] = c.C[i]
		}
	}
	out := Color{Space: sp, Alpha: c.Alpha, Missing: c.Missing & missingAlpha}
	out.C = fromXYZD65(sp, toXYZD65(c.Space, in))
	switch sp {
	case LCH:
		if out.C[1] < 0.0015 {
			out.Missing |= 4
		}
	case OKLCH:
		if out.C[1] < 0.000004 {
			out.Missing |= 4
		}
	case HSL:
		if out.C[1] < 0.001 {
			out.Missing |= 1
		}
	case HWB:
		if out.C[1]+out.C[2] > 99.998 {
			out.Missing |= 1
		}
	}
	return out
}

func spaceName(s Space) string {
	switch s {
	case SRGB:
		return "srgb"
	case SRGBLinear:
		return "srgb-linear"
	case DisplayP3:
		return "display-p3"
	case DisplayP3Linear:
		return "display-p3-linear"
	case A98RGB:
		return "a98-rgb"
	case ProPhotoRGB:
		return "prophoto-rgb"
	case Rec2020:
		return "rec2020"
	case XYZD50:
		return "xyz-d50"
	case XYZD65:
		return "xyz-d65"
	}
	return ""
}

// alpha8 serializes the alpha of a legacy color: two decimals when that
// rounds back to the same 8-bit value, three otherwise (Color 4 §15.2.1).
func alphaLegacy(a float64) string {
	a = math.Max(0, math.Min(1, a))
	a8 := math.Round(a * 255)
	two := math.Round(a*100) / 100
	if math.Round(two*255) == a8 {
		return fmtNum(two)
	}
	return fmtNum(math.Round(a*1000) / 1000)
}

// String serializes the color as the CSSOM does for a computed value.
func (c Color) String() string {
	comp := func(i int) string {
		if c.Missing&(1<<i) != 0 {
			return "none"
		}
		return fmtNum(c.C[i])
	}
	alpha := ""
	if c.Missing&missingAlpha != 0 {
		alpha = " / none"
	} else if a := math.Max(0, math.Min(1, c.Alpha)); a != 1 {
		alpha = " / " + fmtNum(a)
	}
	switch c.Space {
	case SRGB:
		if c.Legacy && c.Missing == 0 {
			r, g, b, _ := c.RGBA()
			ch := func(v uint8) string { return fmtNum(float64(v)) }
			if c.Alpha >= 1 {
				return "rgb(" + ch(r) + ", " + ch(g) + ", " + ch(b) + ")"
			}
			return "rgba(" + ch(r) + ", " + ch(g) + ", " + ch(b) + ", " + alphaLegacy(c.Alpha) + ")"
		}
	case Lab, OKLab:
		n := "lab("
		if c.Space == OKLab {
			n = "oklab("
		}
		return n + comp(0) + " " + comp(1) + " " + comp(2) + alpha + ")"
	case LCH, OKLCH:
		n := "lch("
		if c.Space == OKLCH {
			n = "oklch("
		}
		return n + comp(0) + " " + comp(1) + " " + comp(2) + alpha + ")"
	case HSL, HWB:
		n := "hsl("
		if c.Space == HWB {
			n = "hwb("
		}
		pc := func(i int) string {
			if c.Missing&(1<<i) != 0 {
				return "none"
			}
			return fmtNum(c.C[i]) + "%"
		}
		return n + comp(0) + " " + pc(1) + " " + pc(2) + alpha + ")"
	}
	var b strings.Builder
	b.WriteString("color(" + spaceName(c.Space) + " " + comp(0) + " " + comp(1) + " " + comp(2) + alpha + ")")
	return b.String()
}

// rgb8 builds a legacy sRGB color from 8-bit channels.
func rgb8(v [3]uint8) Color {
	return Color{Space: SRGB, C: [3]float64{float64(v[0]) / 255, float64(v[1]) / 255, float64(v[2]) / 255}, Alpha: 1, Legacy: true}
}

// rgba8 is rgb8 with an alpha byte.
func rgba8(v [4]uint8) Color {
	c := rgb8([3]uint8{v[0], v[1], v[2]})
	c.Alpha = float64(v[3]) / 255
	return c
}

// Transparent is rgba(0, 0, 0, 0).
var Transparent = Color{Space: SRGB, Legacy: true}

// Black is the initial color of text under the default light scheme.
var Black = Color{Space: SRGB, Alpha: 1, Legacy: true}
