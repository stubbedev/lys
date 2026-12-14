// Package colorformat is an 8-bit sRGB color written and read in the
// forms people type: hex, rgb(), hsl(), hsv(), cmyk() and Björn
// Ottosson's oklch() (https://bottosson.github.io/posts/oklab/), and its
// WCAG 2.x contrast against another color.
package colorformat

import (
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/styling/material"
)

// RGB is one 8-bit color.
type RGB struct{ R, G, B uint8 }

// Hex is the color as #RRGGBB.
func (c RGB) Hex() string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

// Float is the color as sRGB channels in [0, 1].
func (c RGB) Float() (r, g, b float64) {
	return float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255
}

// Format writes the color in f.
func (c RGB) Format(f config.ColorFormat) string {
	switch f {
	case config.ColorFormatHex:
		return c.Hex()
	case config.ColorFormatRGB:
		return fmt.Sprintf("rgb(%d, %d, %d)", c.R, c.G, c.B)
	case config.ColorFormatHSL:
		h, s, l := c.HSL()
		return fmt.Sprintf("hsl(%d, %d%%, %d%%)", roundHue(h), percent(s), percent(l))
	case config.ColorFormatHSV:
		h, s, v := c.HSV()
		return fmt.Sprintf("hsv(%d, %d%%, %d%%)", roundHue(h), percent(s), percent(v))
	case config.ColorFormatOKLCH:
		l, ch, h := c.OKLCH()
		if ch < 0.00005 {
			ch, h = 0, 0
		}
		return fmt.Sprintf("oklch(%.2f%% %.4f %.2f)", l*100, ch, h)
	case config.ColorFormatCMYK:
		cy, m, y, k := c.CMYK()
		return fmt.Sprintf("cmyk(%d%%, %d%%, %d%%, %d%%)", percent(cy), percent(m), percent(y), percent(k))
	}
	panic(fmt.Sprintf("colorformat: unknown color format %q", string(f)))
}

// HSL is the color's hue in degrees [0, 360) and its HSL saturation and
// lightness in [0, 1].
func (c RGB) HSL() (h, s, l float64) {
	x := c.hexcone()
	l = (x.hi + x.lo) / 2
	d := x.hi - x.lo
	if d == 0 {
		return 0, 0, l
	}
	return x.hue(), d / (1 - math.Abs(x.hi+x.lo-1)), l
}

// HSV is the color's hue in degrees [0, 360) and its HSV saturation and
// value in [0, 1].
func (c RGB) HSV() (h, s, v float64) {
	x := c.hexcone()
	d := x.hi - x.lo
	if d == 0 {
		return 0, 0, x.hi
	}
	return x.hue(), d / x.hi, x.hi
}

// hexcone is a color's channels in [0, 1] with their largest and
// smallest, which HSL and HSV both start from.
type hexcone struct {
	r, g, b, hi, lo float64
}

func (c RGB) hexcone() hexcone {
	r, g, b := c.Float()
	return hexcone{r: r, g: g, b: b, hi: max(r, g, b), lo: min(r, g, b)}
}

// hue is the hexcone hue in degrees; the channels' spread must be
// positive.
func (x hexcone) hue() float64 {
	d := x.hi - x.lo
	var h float64
	switch x.hi {
	case x.r:
		h = math.Mod((x.g-x.b)/d, 6)
	case x.g:
		h = (x.b-x.r)/d + 2
	default:
		h = (x.r-x.g)/d + 4
	}
	h = float64(h * 60)
	if h < 0 {
		h += 360
	}
	return h
}

// CMYK is the color's naive cyan, magenta, yellow and key in [0, 1].
func (c RGB) CMYK() (cy, m, y, k float64) {
	r, g, b := c.Float()
	k = 1 - max(r, g, b)
	if k == 1 {
		return 0, 0, 0, 1
	}
	return (1 - r - k) / (1 - k), (1 - g - k) / (1 - k), (1 - b - k) / (1 - k), k
}

// OKLCH is the color in Oklab, as lightness in [0, 1], chroma, and hue
// in degrees [0, 360).
func (c RGB) OKLCH() (l, ch, h float64) {
	r, g, b := linear(c.R), linear(c.G), linear(c.B)
	lm := gomath.Cbrt(float64(0.4122214708*r) + float64(0.5363325363*g) + float64(0.0514459929*b))
	mm := gomath.Cbrt(float64(0.2119034982*r) + float64(0.6806995451*g) + float64(0.1073969566*b))
	sm := gomath.Cbrt(float64(0.0883024619*r) + float64(0.2817188376*g) + float64(0.6299787005*b))
	l = float64(0.2104542553*lm) + float64(0.7936177850*mm) - float64(0.0040720468*sm)
	a := float64(1.9779984951*lm) - float64(2.4285922050*mm) + float64(0.4505937099*sm)
	bb := float64(0.0259040371*lm) + float64(0.7827717662*mm) - float64(0.8086757660*sm)
	ch = gomath.Hypot(a, bb)
	h = gomath.Atan2(bb, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return l, ch, h
}

// gamutSlack is how far past an sRGB channel's range an Oklab color may
// land and still count as inside it: the rounding of a written value.
const gamutSlack = 0.5 / 255

// FromOKLCH is the 8-bit color nearest lightness l in [0, 1], chroma ch
// and hue h in degrees, and whether it lies inside sRGB; one outside is
// clipped channel by channel.
func FromOKLCH(l, ch, h float64) (RGB, bool) {
	a, b := float64(ch*gomath.Cos(h*math.Pi/180)), float64(ch*gomath.Sin(h*math.Pi/180))
	lm := l + float64(0.3963377774*a) + float64(0.2158037573*b)
	mm := l - float64(0.1055613458*a) - float64(0.0638541728*b)
	sm := l - float64(0.0894841775*a) - float64(1.2914855480*b)
	lm, mm, sm = lm*lm*lm, mm*mm*mm, sm*sm*sm
	lin := [3]float64{
		float64(4.0767416621*lm) - float64(3.3077115913*mm) + float64(0.2309699292*sm),
		float64(-1.2684380046*lm) + float64(2.6097574011*mm) - float64(0.3413193965*sm),
		float64(-0.0041960863*lm) - float64(0.7034186147*mm) + float64(1.7076147010*sm),
	}
	var out [3]uint8
	inside := true
	for i, v := range lin {
		e := encode(v)
		if e < -gamutSlack || e > 1+gamutSlack {
			inside = false
		}
		out[i] = uint8(math.Round(min(max(e, 0), 1) * 255))
	}
	return RGB{out[0], out[1], out[2]}, inside
}

// Contrast is the WCAG 2.x contrast ratio between c and other, 1 to 21.
func (c RGB) Contrast(other RGB) float64 {
	return material.ContrastRatio(material.RGB(c.R, c.G, c.B), material.RGB(other.R, other.G, other.B))
}

// linear is an sRGB channel's linear light.
func linear(v uint8) float64 {
	f := float64(v) / 255
	if f <= 0.04045 {
		return f / 12.92
	}
	return gomath.Pow((f+0.055)/1.055, 2.4)
}

// encode is linear light as an sRGB channel, unclipped.
func encode(v float64) float64 {
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return float64(1.055*gomath.Pow(v, 1/2.4)) - 0.055
}

func percent(v float64) int { return int(math.Round(v * 100)) }

func roundHue(h float64) int { return int(math.Round(h)) % 360 }
