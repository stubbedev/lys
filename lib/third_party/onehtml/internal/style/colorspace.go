package style

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Color spaces of CSS Color 4 §10 (conversions) and §9 (predefined spaces).
// The matrices are derived at start-up from the primaries and white points the
// specification lists, instead of being typed in as decimal tables, so a typo
// cannot hide in them.

// Space names a color space.
type Space uint8

// The color spaces. HSL and HWB are the legacy cylinder forms of sRGB.
const (
	SRGB Space = iota
	SRGBLinear
	DisplayP3
	A98RGB
	ProPhotoRGB
	Rec2020
	DisplayP3Linear
	XYZD50
	XYZD65
	Lab
	LCH
	OKLab
	OKLCH
	HSL
	HWB
)

type mat3 [3][3]float64

func (m mat3) mul(v [3]float64) [3]float64 {
	return [3]float64{
		float64(m[0][0]*v[0]) + float64(m[0][1]*v[1]) + float64(m[0][2]*v[2]),
		float64(m[1][0]*v[0]) + float64(m[1][1]*v[1]) + float64(m[1][2]*v[2]),
		float64(m[2][0]*v[0]) + float64(m[2][1]*v[1]) + float64(m[2][2]*v[2]),
	}
}

func (m mat3) times(n mat3) (o mat3) {
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				o[i][j] += float64(m[i][k] * n[k][j])
			}
		}
	}
	return
}

func (m mat3) inv() mat3 {
	a, b, c := m[0][0], m[0][1], m[0][2]
	d, e, f := m[1][0], m[1][1], m[1][2]
	g, h, i := m[2][0], m[2][1], m[2][2]
	det := float64(a*(float64(e*i)-float64(f*h))) - float64(b*(float64(d*i)-float64(f*g))) + float64(c*(float64(d*h)-float64(e*g)))
	return mat3{
		{(float64(e*i) - float64(f*h)) / det, (float64(c*h) - float64(b*i)) / det, (float64(b*f) - float64(c*e)) / det},
		{(float64(f*g) - float64(d*i)) / det, (float64(a*i) - float64(c*g)) / det, (float64(c*d) - float64(a*f)) / det},
		{(float64(d*h) - float64(e*g)) / det, (float64(b*g) - float64(a*h)) / det, (float64(a*e) - float64(b*d)) / det},
	}
}

func xyFromWhite(x, y float64) [3]float64 { return [3]float64{x / y, 1, (1 - x - y) / y} }

// rgbToXYZ builds the linear RGB to XYZ matrix of primaries r, g, b (as x, y
// chromaticities) and white point w (Color 4 §10, "linear-light RGB to XYZ").
func rgbToXYZ(r, g, b [2]float64, w [3]float64) mat3 {
	cols := [3][3]float64{xyFromWhite(r[0], r[1]), xyFromWhite(g[0], g[1]), xyFromWhite(b[0], b[1])}
	p := mat3{
		{cols[0][0], cols[1][0], cols[2][0]},
		{cols[0][1], cols[1][1], cols[2][1]},
		{cols[0][2], cols[1][2], cols[2][2]},
	}
	s := p.inv().mul(w)
	for i := 0; i < 3; i++ {
		p[i][0] *= s[0]
		p[i][1] *= s[1]
		p[i][2] *= s[2]
	}
	return p
}

var (
	whiteD65 = xyFromWhite(0.3127, 0.3290)
	whiteD50 = xyFromWhite(0.3457, 0.3585)

	m709     = rgbToXYZ([2]float64{0.64, 0.33}, [2]float64{0.30, 0.60}, [2]float64{0.15, 0.06}, whiteD65)
	mP3      = rgbToXYZ([2]float64{0.680, 0.320}, [2]float64{0.265, 0.690}, [2]float64{0.150, 0.060}, whiteD65)
	mA98     = rgbToXYZ([2]float64{0.64, 0.33}, [2]float64{0.21, 0.71}, [2]float64{0.15, 0.06}, whiteD65)
	m2020    = rgbToXYZ([2]float64{0.708, 0.292}, [2]float64{0.170, 0.797}, [2]float64{0.131, 0.046}, whiteD65)
	mProPhot = rgbToXYZ([2]float64{0.7347, 0.2653}, [2]float64{0.1596, 0.8404}, [2]float64{0.0366, 0.0001}, whiteD50)

	// Bradford chromatic adaptation (Color 4 §10, "D50 to D65").
	bradford   = mat3{{0.8951, 0.2664, -0.1614}, {-0.7502, 1.7135, 0.0367}, {0.0389, -0.0685, 1.0296}}
	d65ToD50   = adapt(whiteD65, whiteD50)
	d50ToD65   = adapt(whiteD50, whiteD65)
	xyzToLMS   = mat3{{0.8190224379967030, 0.3619062600528904, -0.1288737815209879}, {0.0329836539323885, 0.9292868615863434, 0.0361446663506424}, {0.0481771893596242, 0.2642395317527308, 0.6335478284694309}}
	lmsToOKLab = mat3{{0.2104542683093140, 0.7936177747023054, -0.0040720430116193}, {1.9779985324311684, -2.4285922420485799, 0.4505937096174110}, {0.0259040424655478, 0.7827717124575296, -0.8086757549230774}}
	lmsToXYZ   = xyzToLMS.inv()
	okLabToLMS = lmsToOKLab.inv()
)

func adapt(src, dst [3]float64) mat3 {
	s, d := bradford.mul(src), bradford.mul(dst)
	diag := mat3{{d[0] / s[0], 0, 0}, {0, d[1] / s[1], 0}, {0, 0, d[2] / s[2]}}
	return bradford.inv().times(diag).times(bradford)
}

func srgbToLinear(v float64) float64 {
	a := math.Abs(v)
	if a <= 0.04045 {
		return v / 12.92
	}
	return math.Copysign(gomath.Pow((a+0.055)/1.055, 2.4), v)
}

func linearToSRGB(v float64) float64 {
	a := math.Abs(v)
	if a <= 0.0031308 {
		return v * 12.92
	}
	return math.Copysign(float64(1.055*gomath.Pow(a, 1/2.4))-0.055, v)
}

func a98ToLinear(v float64) float64 { return math.Copysign(gomath.Pow(math.Abs(v), 563.0/256.0), v) }
func linearToA98(v float64) float64 { return math.Copysign(gomath.Pow(math.Abs(v), 256.0/563.0), v) }

func prophotoToLinear(v float64) float64 {
	a := math.Abs(v)
	if a <= 16.0/512.0 {
		return v / 16
	}
	return math.Copysign(gomath.Pow(a, 1.8), v)
}

func linearToProphoto(v float64) float64 {
	a := math.Abs(v)
	if a <= 1.0/512.0 {
		return v * 16
	}
	return math.Copysign(gomath.Pow(a, 1/1.8), v)
}

const (
	rec2020Alpha = 1.09929682680944
	rec2020Beta  = 0.018053968510807
)

func rec2020ToLinear(v float64) float64 {
	a := math.Abs(v)
	if a < rec2020Beta*4.5 {
		return v / 4.5
	}
	return math.Copysign(gomath.Pow((a+rec2020Alpha-1)/rec2020Alpha, 1/0.45), v)
}

func linearToRec2020(v float64) float64 {
	a := math.Abs(v)
	if a < rec2020Beta {
		return v * 4.5
	}
	return math.Copysign(float64(rec2020Alpha*gomath.Pow(a, 0.45))-(rec2020Alpha-1), v)
}

const (
	labEps   = 216.0 / 24389.0
	labKappa = 24389.0 / 27.0
)

func rectToPolar(a, b float64) (c, h float64) {
	c = gomath.Hypot(a, b)
	h = gomath.Atan2(b, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return
}

func polarToRect(c, h float64) (a, b float64) {
	r := h * math.Pi / 180
	return c * gomath.Cos(r), c * gomath.Sin(r)
}

// toXYZD65 converts coordinates in space s to XYZ with the D65 white point.
// Hue-based spaces must already be in their own coordinates (HSL: h in
// degrees, s and l as 0..100).
func toXYZD65(s Space, c [3]float64) [3]float64 {
	switch s {
	case XYZD65:
		return c
	case XYZD50:
		return d50ToD65.mul(c)
	case SRGB, SRGBLinear:
		if s == SRGB {
			c = [3]float64{srgbToLinear(c[0]), srgbToLinear(c[1]), srgbToLinear(c[2])}
		}
		return m709.mul(c)
	case DisplayP3Linear:
		return mP3.mul(c)
	case DisplayP3:
		return mP3.mul([3]float64{srgbToLinear(c[0]), srgbToLinear(c[1]), srgbToLinear(c[2])})
	case A98RGB:
		return mA98.mul([3]float64{a98ToLinear(c[0]), a98ToLinear(c[1]), a98ToLinear(c[2])})
	case Rec2020:
		return m2020.mul([3]float64{rec2020ToLinear(c[0]), rec2020ToLinear(c[1]), rec2020ToLinear(c[2])})
	case ProPhotoRGB:
		return d50ToD65.mul(mProPhot.mul([3]float64{prophotoToLinear(c[0]), prophotoToLinear(c[1]), prophotoToLinear(c[2])}))
	case Lab, LCH:
		l, a, b := c[0], c[1], c[2]
		if s == LCH {
			a, b = polarToRect(c[1], c[2])
		}
		f1 := (l + 16) / 116
		f0 := a/500 + f1
		f2 := f1 - b/200
		cube := func(f float64) float64 {
			if f3 := f * f * f; f3 > labEps {
				return f3
			}
			return (float64(116*f) - 16) / labKappa
		}
		y := cube(f1)
		if l <= labKappa*labEps {
			y = l / labKappa
		}
		return d50ToD65.mul([3]float64{cube(f0) * whiteD50[0], y * whiteD50[1], cube(f2) * whiteD50[2]})
	case OKLab, OKLCH:
		l, a, b := c[0], c[1], c[2]
		if s == OKLCH {
			a, b = polarToRect(c[1], c[2])
		}
		lms := okLabToLMS.mul([3]float64{l, a, b})
		return lmsToXYZ.mul([3]float64{lms[0] * lms[0] * lms[0], lms[1] * lms[1] * lms[1], lms[2] * lms[2] * lms[2]})
	case HSL:
		r, g, b := hslToRGB(c[0], c[1]/100, c[2]/100)
		return toXYZD65(SRGB, [3]float64{r, g, b})
	case HWB:
		r, g, b := hwbToRGB(c[0], c[1]/100, c[2]/100)
		return toXYZD65(SRGB, [3]float64{r, g, b})
	}
	return c
}

// fromXYZD65 converts XYZ (D65) to coordinates in space s. LCH, OKLCH hues
// come out in 0..360; HSL and HWB as degrees and 0..100.
func fromXYZD65(s Space, x [3]float64) [3]float64 {
	switch s {
	case XYZD65:
		return x
	case XYZD50:
		return d65ToD50.mul(x)
	case SRGB, SRGBLinear:
		l := m709.inv().mul(x)
		if s == SRGB {
			return [3]float64{linearToSRGB(l[0]), linearToSRGB(l[1]), linearToSRGB(l[2])}
		}
		return l
	case DisplayP3Linear:
		return mP3.inv().mul(x)
	case DisplayP3:
		l := mP3.inv().mul(x)
		return [3]float64{linearToSRGB(l[0]), linearToSRGB(l[1]), linearToSRGB(l[2])}
	case A98RGB:
		l := mA98.inv().mul(x)
		return [3]float64{linearToA98(l[0]), linearToA98(l[1]), linearToA98(l[2])}
	case Rec2020:
		l := m2020.inv().mul(x)
		return [3]float64{linearToRec2020(l[0]), linearToRec2020(l[1]), linearToRec2020(l[2])}
	case ProPhotoRGB:
		l := mProPhot.inv().mul(d65ToD50.mul(x))
		return [3]float64{linearToProphoto(l[0]), linearToProphoto(l[1]), linearToProphoto(l[2])}
	case Lab, LCH:
		d := d65ToD50.mul(x)
		f := func(v float64) float64 {
			if v > labEps {
				return gomath.Cbrt(v)
			}
			return (float64(labKappa*v) + 16) / 116
		}
		f0, f1, f2 := f(d[0]/whiteD50[0]), f(d[1]/whiteD50[1]), f(d[2]/whiteD50[2])
		l, a, b := float64(116*f1)-16, 500*(f0-f1), 200*(f1-f2)
		if s == LCH {
			ch, h := rectToPolar(a, b)
			return [3]float64{l, ch, h}
		}
		return [3]float64{l, a, b}
	case OKLab, OKLCH:
		lms := lmsFromXYZ(x)
		o := lmsToOKLab.mul([3]float64{gomath.Cbrt(lms[0]), gomath.Cbrt(lms[1]), gomath.Cbrt(lms[2])})
		if s == OKLCH {
			ch, h := rectToPolar(o[1], o[2])
			return [3]float64{o[0], ch, h}
		}
		return o
	case HSL:
		c := fromXYZD65(SRGB, x)
		h, sa, l := rgbToHSL(c[0], c[1], c[2])
		return [3]float64{h, sa * 100, l * 100}
	case HWB:
		c := fromXYZD65(SRGB, x)
		h, w, b := rgbToHWB(c[0], c[1], c[2])
		return [3]float64{h, w * 100, b * 100}
	}
	return x
}

func lmsFromXYZ(x [3]float64) [3]float64 { return xyzToLMS.mul(x) }

func hueToRGB(t1, t2, h float64) float64 {
	h = math.Mod(h, 6)
	if h < 0 {
		h += 6
	}
	switch {
	case h < 1:
		return float64((t2-t1)*h) + t1
	case h < 3:
		return t2
	case h < 4:
		return float64((t2-t1)*(4-h)) + t1
	}
	return t1
}

// hslToRGB is the algorithm of Color 4 §7.1 (h in degrees, s and l in 0..1).
func hslToRGB(h, s, l float64) (r, g, b float64) {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	h /= 60
	t2 := l + float64(s*math.Min(l, 1-l))
	if l > 0.5 {
		t2 = l + s - float64(l*s)
	}
	t1 := l*2 - t2
	return hueToRGB(t1, t2, h+2), hueToRGB(t1, t2, h), hueToRGB(t1, t2, h-2)
}

func rgbToHSL(r, g, b float64) (h, s, l float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = float64((mx + mn) / 2)
	d := mx - mn
	if d != 0 {
		if l == 0 || l == 1 {
			s = 0
		} else {
			s = (mx - l) / math.Min(l, 1-l)
		}
		switch mx {
		case r:
			h = (g-b)/d + float64(6*b2f(g < b))
		case g:
			h = (b-r)/d + 2
		default:
			h = (r-g)/d + 4
		}
		h *= 60
	}
	if s < 0 {
		s, h = -s, h+180
	}
	return math.Mod(h, 360), s, l
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// hwbToRGB follows Color 4 §8: whiteness and blackness summing to 1 or more
// give a gray.
func hwbToRGB(h, w, bl float64) (r, g, b float64) {
	if w+bl >= 1 {
		gray := w / (w + bl)
		return gray, gray, gray
	}
	r, g, b = hslToRGB(h, 1, 0.5)
	f := 1 - w - bl
	return float64(r*f) + w, float64(g*f) + w, float64(b*f) + w
}

func rgbToHWB(r, g, b float64) (h, w, bl float64) {
	h, _, _ = rgbToHSL(r, g, b)
	w = math.Min(r, math.Min(g, b))
	bl = 1 - math.Max(r, math.Max(g, b))
	return
}
