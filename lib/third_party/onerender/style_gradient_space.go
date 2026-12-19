package onerender

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
)

// gradientSteps is how many pieces a colour-stop interval is cut into when a
// gradient interpolates in a space other than sRGB: the list carries only
// straight sRGB stops, so the curve through the other space is sampled. Fine
// cuts keep the sampling error under a level of an 8-bit channel; many
// intervals get fewer so the whole list stays inside the stop limit.
func gradientSteps(intervals int) int {
	return max(1, min(128, (ListMaxGradientStops-1)/max(intervals, 1)))
}

// gradientSpace maps the word after "in" to a colour space and says where its
// hue coordinate is (-1 for none). The words of the rectangular and polar
// spaces are those of CSS Color 4 section 12.
func gradientSpace(w string) (sp css.ColorSpace, hue int, ok bool) {
	switch w {
	case "srgb":
		return css.SRGB, -1, true
	case "srgb-linear":
		return css.SRGBLinear, -1, true
	case "display-p3":
		return css.DisplayP3, -1, true
	case "a98-rgb":
		return css.A98RGB, -1, true
	case "prophoto-rgb":
		return css.ProPhotoRGB, -1, true
	case "rec2020":
		return css.Rec2020, -1, true
	case "lab":
		return css.Lab, -1, true
	case "oklab":
		return css.OKLab, -1, true
	case "xyz", "xyz-d65":
		return css.XYZD65, -1, true
	case "xyz-d50":
		return css.XYZD50, -1, true
	case "hsl":
		return css.HSL, 0, true
	case "hwb":
		return css.HWB, 0, true
	case "lch":
		return css.LCH, 2, true
	case "oklch":
		return css.OKLCH, 2, true
	}
	return "", -1, false
}

// interpolateStops cuts every interval between two resolved stops into small
// steps coloured in the gradient's interpolation space (CSS Color 4 section
// 12.3, with premultiplied alpha and the hue method of section 12.4), so a
// plain sRGB gradient draws the curve. An sRGB space, or none, returns the
// stops unchanged.
func interpolateStops(stops []GradientStop, space, hueMethod string) []GradientStop {
	sp, hueIdx, ok := gradientSpace(space)
	if !ok || sp == css.SRGB || len(stops) < 2 {
		return stops
	}
	type comp [4]float64
	conv := func(c Color) (comp, bool) {
		cc, err := css.NewColor(css.SRGB, float64(c.R), float64(c.G), float64(c.B), float64(c.A))
		if err != nil {
			return comp{}, false
		}
		cc, err = cc.Convert(sp)
		if err != nil {
			return comp{}, false
		}
		var o comp
		for i := 0; i < 3; i++ {
			o[i], _ = cc.Component(i)
		}
		o[3], _ = cc.Alpha()
		return o, true
	}
	back := func(c comp) (Color, bool) {
		cc, err := css.NewColor(sp, c[0], c[1], c[2], c[3])
		if err != nil {
			return Color{}, false
		}
		cc, err = cc.Convert(css.SRGB)
		if err != nil {
			return Color{}, false
		}
		r, _ := cc.Component(0)
		g, _ := cc.Component(1)
		b, _ := cc.Component(2)
		a, _ := cc.Alpha()
		return clampColor(Color{float32(r), float32(g), float32(b), float32(a)}), true
	}
	steps := gradientSteps(len(stops) - 1)
	out := make([]GradientStop, 0, len(stops)*steps)
	out = append(out, stops[0])
	for i := 0; i+1 < len(stops); i++ {
		a, b := stops[i], stops[i+1]
		ca, ok1 := conv(a.Color)
		cb, ok2 := conv(b.Color)
		if !ok1 || !ok2 || b.Offset <= a.Offset {
			out = append(out, b)
			continue
		}
		h1, h2 := 0.0, 0.0
		if hueIdx >= 0 {
			h1, h2 = math.Mod(ca[hueIdx], 360), math.Mod(cb[hueIdx], 360)
			if h1 < 0 {
				h1 += 360
			}
			if h2 < 0 {
				h2 += 360
			}
			d := h2 - h1
			switch hueMethod {
			case "longer":
				if d > 0 && d < 180 {
					h1 += 360
				} else if d > -180 && d <= 0 {
					h2 += 360
				}
			case "increasing":
				if h2 < h1 {
					h2 += 360
				}
			case "decreasing":
				if h1 < h2 {
					h1 += 360
				}
			default: // shorter
				if d > 180 {
					h1 += 360
				} else if d < -180 {
					h2 += 360
				}
			}
		}
		for k := 1; k < steps; k++ {
			t := float64(k) / float64(steps)
			var m comp
			al := ca[3] + float64((cb[3]-ca[3])*t)
			for j := 0; j < 3; j++ {
				if j == hueIdx {
					m[j] = h1 + float64((h2-h1)*t)
					continue
				}
				pa, pb := float64(ca[j]*ca[3]), float64(cb[j]*cb[3])
				v := pa + float64((pb-pa)*t)
				if al > 0 {
					v /= al
				}
				m[j] = v
			}
			m[3] = al
			if c, ok := back(m); ok {
				out = append(out, GradientStop{Offset: a.Offset + float64((b.Offset-a.Offset)*t), Color: c})
			}
		}
		out = append(out, b)
	}
	return out
}
