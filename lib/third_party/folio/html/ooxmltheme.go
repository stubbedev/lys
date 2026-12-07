package html

import (
	"math"
	"strconv"
	"strings"
)

// ooxmlTheme is what an office document's theme part (DrawingML's
// a:theme) gives the parts that name it: the colours of its scheme by
// name (dk1, lt1, dk2, lt2, accent1 to accent6, hlink, folHlink) and
// its heading (major) and body (minor) Latin fonts.
type ooxmlTheme struct {
	colors       map[string]string
	major, minor string
}

// themePart is the theme part of the part from, through the
// relationship of type theme its relationships name; "" for none.
func (o *ooxml) themePart(from string) string {
	o.loadRels(from)
	for id, kind := range o.kinds[from] {
		if strings.HasSuffix(kind, "/theme") {
			return o.rels[from][id]
		}
	}
	return ""
}

// readTheme reads the theme part at part, an empty theme for none.
func (o *ooxml) readTheme(part string) ooxmlTheme {
	t := ooxmlTheme{colors: map[string]string{}}
	if part == "" {
		return t
	}
	root, err := o.part(part)
	if err != nil {
		return t
	}
	elems := root.child("themeElements")
	for _, k := range elems.child("clrScheme").kids {
		if v := k.child("srgbClr").at("val"); v != "" {
			t.colors[k.name] = ooxmlColor(v)
		} else if v := k.child("sysClr").at("lastClr"); v != "" {
			t.colors[k.name] = ooxmlColor(v)
		}
	}
	fonts := elems.child("fontScheme")
	t.major = fonts.child("majorFont").child("latin").at("typeface")
	t.minor = fonts.child("minorFont").child("latin").at("typeface")
	return t
}

// font is the typeface a font name stands for: a theme's +mj-lt and
// +mn-lt, or the name itself.
func (t ooxmlTheme) font(name string) string {
	switch name {
	case "+mj-lt":
		return t.major
	case "+mn-lt":
		return t.minor
	}
	return name
}

// rgbOf is a #rrggbb colour's components from 0 to 1.
func rgbOf(hex string) (r, g, b float64, ok bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255, true
}

// hexOf is the #rrggbb colour of components from 0 to 1.
func hexOf(r, g, b float64) string {
	c := func(v float64) string {
		s := strconv.FormatInt(int64(math.Round(float64(math.Max(0, math.Min(1, v))*255))), 16)
		return leftPad(s, 2)
	}
	return "#" + c(r) + c(g) + c(b)
}

// toHSL is a colour's hue, saturation and lightness, each from 0 to 1.
func toHSL(r, g, b float64) (h, s, l float64) {
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (hi + lo) / 2
	if hi == lo {
		return 0, 0, l
	}
	d := hi - lo
	if l > 0.5 {
		s = d / (2 - hi - lo)
	} else {
		s = d / (hi + lo)
	}
	switch hi {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, s, l
}

// fromHSL is the colour of a hue, saturation and lightness.
func fromHSL(h, s, l float64) (r, g, b float64) {
	if s == 0 {
		return l, l, l
	}
	var q float64
	if l < 0.5 {
		q = float64(l * (1 + s))
	} else {
		q = l + s - float64(l*s)
	}
	p := float64(2*l) - q
	hue := func(t float64) float64 {
		t -= math.Floor(t)
		switch {
		case t < 1.0/6:
			return p + float64((q-p)*6*t)
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + float64((q-p)*(2.0/3-t)*6)
		}
		return p
	}
	return hue(h + 1.0/3), hue(h), hue(h - 1.0/3)
}

// tinted is hex lightened toward white by a positive tint, darkened
// toward black by a negative one, as SpreadsheetML's and
// WordprocessingML's tint does it, through the colour's lightness.
func tinted(hex string, tint float64) string {
	r, g, b, ok := rgbOf(hex)
	if !ok || tint == 0 {
		return hex
	}
	h, s, l := toHSL(r, g, b)
	if tint < 0 {
		l = float64(l * (1 + tint))
	} else {
		l = float64(l*(1-tint)) + tint
	}
	return hexOf(fromHSL(h, s, l))
}

// blend is fg over bg at alpha, both #rrggbb.
func blend(fg, bg string, alpha float64) string {
	fr, fgG, fb, ok1 := rgbOf(fg)
	br, bgG, bb, ok2 := rgbOf(bg)
	if !ok1 || !ok2 {
		return fg
	}
	mix := func(a, b float64) float64 { return float64(a*alpha) + float64(b*(1-alpha)) }
	return hexOf(mix(fr, br), mix(fgG, bgG), mix(fb, bb))
}
