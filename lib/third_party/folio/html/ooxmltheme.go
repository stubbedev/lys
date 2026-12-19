package html

import (
	"maps"
	"math"
	"strconv"
)

// ooxmlTheme is what an office document's theme part (DrawingML's
// a:theme) gives the parts that name it: the colours of its scheme by
// name (dk1, lt1, dk2, lt2, accent1 to accent6, hlink, folHlink) and
// its heading (major) and body (minor) Latin fonts.
type ooxmlTheme struct {
	colors       map[string]string
	major, minor string
	// fills, lines and backs are the theme's format scheme: the fill,
	// line and background fill styles a shape's style or a slide's
	// background names by number, in order.
	fills, lines, backs []*xnode
	// effects are the theme's effect styles, which a shape's style
	// names by number.
	effects []*xnode
	// clrMap maps the text and background colour names a part uses
	// (tx1, bg1, tx2, bg2, and the others to themselves) onto the scheme's,
	// as a slide master's colour map says; nil for the default one.
	clrMap map[string]string
	// placeholder is the colour phClr stands for in a style a shape
	// takes from the theme, "" outside one.
	placeholder string
	// swap is a scheme colour drawn as another, as a built-in table
	// style derived from a base one draws its colours.
	swap schemeSwap
}

// schemeSwap draws scheme colour from as to; the zero one swaps none.
type schemeSwap struct{ from, to string }

// mapped is t with the colour map of the element cm (a p:clrMap or the
// override of one), the default map where cm says none.
func (t ooxmlTheme) mapped(cm *xnode) ooxmlTheme {
	if cm == nil || len(cm.attr) == 0 {
		return t
	}
	t.clrMap = map[string]string{}
	for _, a := range cm.attr {
		t.clrMap[a.Name.Local] = a.Value
	}
	return t
}

// swapped is t drawing its scheme colours as s swaps them.
func (t ooxmlTheme) swapped(s schemeSwap) ooxmlTheme {
	t.swap = s
	return t
}

// withPlaceholder is t drawing phClr as the colour hex.
func (t ooxmlTheme) withPlaceholder(hex string) ooxmlTheme {
	t.placeholder = hex
	return t
}

// themePart is the theme part of the part from, through the first
// relationship of type theme its relationships name; "" for none.
func (o *ooxml) themePart(from string) string {
	if parts := o.targetsOfType(from, "/theme"); len(parts) > 0 {
		return parts[0]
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
	for _, k := range elems.child("clrScheme").children() {
		if v := k.child("srgbClr").at("val"); v != "" {
			t.colors[k.name] = ooxmlColor(v)
		} else if v := k.child("sysClr").at("lastClr"); v != "" {
			t.colors[k.name] = ooxmlColor(v)
		}
	}
	fonts := elems.child("fontScheme")
	t.major = fonts.child("majorFont").child("latin").at("typeface")
	t.minor = fonts.child("minorFont").child("latin").at("typeface")
	styles := elems.child("fmtScheme")
	t.fills = styles.child("fillStyleLst").children()
	t.lines = styles.child("lnStyleLst").children()
	t.backs = styles.child("bgFillStyleLst").children()
	t.effects = styles.child("effectStyleLst").children()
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

// family is the CSS font family a font name stands for, the theme's
// fonts resolved, a sans-serif face after it for a machine that lacks
// it, as Office substitutes.
func (t ooxmlTheme) family(name string) string {
	return cssFamily(t.font(name)) + ", sans-serif"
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
	return float64(float64(v>>16&0xff) / 255), float64(float64(v>>8&0xff) / 255), float64(float64(v&0xff) / 255), true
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
	l = float64((hi + lo) / 2)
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
	return float64(h / 6), s, l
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
			return p + float64(float64((q-p)*6)*t)
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + float64(float64((q-p)*(2.0/3-t))*6)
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

// drawingColor is the colour a DrawingML colour choice (an element
// holding one of srgbClr, schemeClr, sysClr, prstClr) gives, its
// transforms applied (lumMod, lumOff, tint, shade), and its opacity
// from 0 to 1; "" for none.
func (t ooxmlTheme) drawingColor(choice *xnode) (string, float64) {
	if choice == nil {
		return "", 1
	}
	for _, k := range choice.kids {
		var hex string
		switch k.name {
		case "srgbClr":
			hex = ooxmlColor(k.at("val"))
		case "sysClr":
			hex = ooxmlColor(k.at("lastClr"))
		case "schemeClr":
			hex = t.scheme(k.at("val"))
		case "prstClr":
			hex = presetColors[k.at("val")]
		default:
			continue
		}
		if hex == "" {
			return "", 1
		}
		return colorTransforms(hex, k)
	}
	return "", 1
}

// scheme is the colour a scheme colour name stands for, after its swap:
// phClr the placeholder colour, the text and background names through
// the colour map, the others the scheme's own.
func (t ooxmlTheme) scheme(name string) string {
	if name == t.swap.from {
		name = t.swap.to
	}
	if name == "phClr" {
		return t.placeholder
	}
	if to, ok := t.clrMap[name]; ok {
		return t.colors[to]
	}
	return t.colors[schemeName(name)]
}

// schemeName is the theme colour a scheme colour names, the text and
// background aliases resolved as the default colour map does.
func schemeName(v string) string {
	switch v {
	case "tx1":
		return "dk1"
	case "bg1":
		return "lt1"
	case "tx2":
		return "dk2"
	case "bg2":
		return "lt2"
	}
	return v
}

// presetColors are the DrawingML preset colours a chart or shape names
// most.
var presetColors = map[string]string{
	"black": "#000000", "white": "#ffffff", "red": "#ff0000", "green": "#008000", "blue": "#0000ff",
	"yellow": "#ffff00", "gray": "#808080", "orange": "#ffa500", "purple": "#800080", "cyan": "#00ffff",
}

// colorTransforms applies the transforms under the colour element n to
// hex, in order, and reads its alpha.
func colorTransforms(hex string, n *xnode) (string, float64) {
	alpha := 1.0
	for _, k := range n.kids {
		v, err := strconv.ParseFloat(k.at("val"), 64)
		if err != nil {
			continue
		}
		f := float64(v / 100000)
		r, g, b, ok := rgbOf(hex)
		if !ok {
			return hex, alpha
		}
		switch k.name {
		case "lumMod", "lumOff":
			h, s, l := toHSL(r, g, b)
			if k.name == "lumMod" {
				l = float64(l * f)
			} else {
				l += f
			}
			hex = hexOf(fromHSL(h, s, math.Max(0, math.Min(1, l))))
		case "tint":
			hex = blend(hex, "#ffffff", f)
		case "shade":
			hex = hexOf(float64(r*f), float64(g*f), float64(b*f))
		case "alpha":
			alpha = math.Max(0, math.Min(1, f))
		}
	}
	return hex, alpha
}

// officeColors are the colours of Office's default theme, which a part
// without a theme of its own, or a theme without the colour, takes.
var officeColors = map[string]string{
	"dk1": "#000000", "lt1": "#ffffff", "dk2": "#44546a", "lt2": "#e7e6e6",
	"accent1": "#4472c4", "accent2": "#ed7d31", "accent3": "#a5a5a5", "accent4": "#ffc000", "accent5": "#5b9bd5", "accent6": "#70ad47",
	"hlink": "#0563c1", "folHlink": "#954f72",
}

// defaultTheme is Office's default theme: its colours and its fonts, as
// Excel takes it for a workbook with no theme part.
func defaultTheme() ooxmlTheme {
	return ooxmlTheme{colors: maps.Clone(officeColors), major: "Calibri Light", minor: "Calibri"}
}

// readThemeOrOffice reads the theme part at part, Office's default theme
// for none, or one the package does not hold.
func (o *ooxml) readThemeOrOffice(part string) ooxmlTheme {
	if part == "" || !o.has(part) {
		return defaultTheme()
	}
	return o.readTheme(part)
}

// accent is the colour of the i'th series or point a chart colours by
// the theme's accents: accent1 to accent6, then each darker, then each
// lighter, as Office cycles them.
func (t ooxmlTheme) accent(i int) string {
	i = max(i, 0)
	name := "accent" + strconv.Itoa(i%6+1)
	hex := t.colors[name]
	if hex == "" {
		hex = officeColors[name]
	}
	r, g, b, ok := rgbOf(hex)
	if !ok {
		return hex
	}
	h, s, l := toHSL(r, g, b)
	switch (i / 6) % 3 {
	case 1:
		l = float64(l * 0.6)
	case 2:
		l = float64(l*0.6) + 0.4
	}
	return hexOf(fromHSL(h, s, l))
}
