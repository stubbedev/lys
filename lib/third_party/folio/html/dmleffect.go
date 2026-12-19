package html

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// dmlMaxEffect bounds, in pixels, how far a shape's shadow, glow or soft
// edge reaches.
const dmlMaxEffect = 200

// dmlEffects are the effects a shape draws with: an outer shadow, a
// preset one among them, and an inner shadow, a glow's reach and colour,
// a soft edge's reach, and a reflection, each in pixels and absent where
// its colour or reach is none.
type dmlEffects struct {
	outer, inner dmlShadow
	glow         float64
	glowColor    string
	glowAlpha    float64
	soft         float64
	reflection   *dmlReflection
}

// dmlShadow is a shadow: its offset, its blur and its colour, "" for no
// shadow.
type dmlShadow struct {
	x, y, blur float64
	color      string
	alpha      float64
}

// dmlReflection is a reflection: how far below the shape it starts, its
// blur, and the opacity it fades from and to between the fractions of
// the shape's height it starts and ends at.
type dmlReflection struct {
	dist, blur                   float64
	startA, endA, startAt, endAt float64
}

// none reports effects that draw nothing in the shape's filter.
func (e dmlEffects) none() bool {
	return e.outer.color == "" && e.inner.color == "" && e.glowColor == "" && e.soft == 0
}

// reach is how far beyond its shape the effects draw, or, for an inner
// shadow, reach from beyond it.
func (e dmlEffects) reach() float64 {
	r := 0.0
	if e.outer.color != "" {
		r = math.Max(math.Abs(e.outer.x), math.Abs(e.outer.y)) + float64(e.outer.blur*1.5)
	}
	if e.glowColor != "" {
		r = math.Max(r, float64(e.glow*1.5))
	}
	if e.inner.color != "" {
		r = math.Max(r, math.Max(math.Abs(e.inner.x), math.Abs(e.inner.y))+float64(e.inner.blur*1.5))
	}
	return r
}

// shapeEffects are the effects a shape's properties list (effectLst),
// else those of the theme's effect style its style names (effectRef),
// coloured by the style's colour where the theme's say phClr: an outer
// shadow, or a preset one drawn as an outer shadow unblurred, an inner
// shadow, a glow, a soft edge and a reflection; the others ignored.
func (t ooxmlTheme) shapeEffects(spPr, style *xnode) dmlEffects {
	lst := spPr.child("effectLst")
	theme := t
	if lst == nil && spPr.child("effectDag") == nil {
		if ref := style.child("effectRef"); ref != nil {
			if idx, err := strconv.Atoi(ref.at("idx")); err == nil && idx >= 1 && idx <= len(t.effects) {
				lst = t.effects[idx-1].child("effectLst")
				ph, _ := t.drawingColor(ref)
				theme = t.withPlaceholder(ph)
			}
		}
	}
	var e dmlEffects
	reach := effectReach
	if s := lst.child("outerShdw"); s != nil {
		e.outer = theme.shadowOf(s)
	} else if s := lst.child("prstShdw"); s != nil {
		e.outer = theme.shadowOf(s)
	}
	if s := lst.child("innerShdw"); s != nil {
		e.inner = theme.shadowOf(s)
	}
	if r := lst.child("reflection"); r != nil {
		frac := func(name string, def float64) float64 {
			if v, ok := chartNumber(r.at(name)); ok {
				return math.Max(0, math.Min(v/100000, 1))
			}
			return def
		}
		e.reflection = &dmlReflection{dist: reach(r, "dist"), blur: reach(r, "blurRad"),
			startA: frac("stA", 1), endA: frac("endA", 0), startAt: frac("stPos", 0), endAt: frac("endPos", 1)}
	}
	if g := lst.child("glow"); g != nil {
		if col, alpha := theme.drawingColor(g); col != "" && reach(g, "rad") > 0 {
			e.glow, e.glowColor, e.glowAlpha = reach(g, "rad"), col, alpha
		}
	}
	e.soft = reach(lst.child("softEdge"), "rad")
	return e
}

// effectReach is how far an effect's attribute name reaches, in pixels,
// within dmlMaxEffect, 0 for none.
func effectReach(n *xnode, name string) float64 {
	v, ok := chartNumber(n.at(name))
	if !ok || v <= 0 {
		return 0
	}
	return math.Min(v/emuPerPixel, dmlMaxEffect)
}

// shadowOf is the shadow a shadow element (outerShdw, innerShdw,
// prstShdw, w14:shadow) casts: its offset, blur and colour; none for a
// shadow of no colour.
func (t ooxmlTheme) shadowOf(s *xnode) dmlShadow {
	col, alpha := t.drawingColor(s)
	if col == "" {
		return dmlShadow{}
	}
	x, y := offsetAt(effectReach(s, "dist"), s.at("dir"))
	return dmlShadow{x: x, y: y, blur: effectReach(s, "blurRad"), color: col, alpha: alpha}
}

func (t ooxmlTheme) runShadow(rp pptxLevel) dmlShadow {
	for _, n := range rp {
		lst := n.child("effectLst")
		for _, name := range [...]string{"outerShdw", "prstShdw"} {
			if s := lst.child(name); s != nil {
				if sh := t.shadowOf(s); sh.color != "" {
					return sh
				}
			}
		}
	}
	return dmlShadow{}
}

func textShadowCSS(sh dmlShadow) string {
	return "text-shadow:" + px(round2(sh.x)) + "px " + px(round2(sh.y)) + "px " + px(round2(sh.blur)) + "px " + rgbaCSS(sh.color, sh.alpha)
}

// rgbaCSS is the CSS rgba() colour of hex, #rrggbb, at alpha.
func rgbaCSS(hex string, alpha float64) string {
	r, g, b, _ := rgbOf(hex)
	c := func(v float64) int {
		return int(math.Round(float64(math.Max(0, math.Min(1, v)) * 255)))
	}
	return "rgba(" + strconv.Itoa(c(r)) + "," + strconv.Itoa(c(g)) + "," + strconv.Itoa(c(b)) + "," +
		strconv.FormatFloat(round2(alpha), 'f', -1, 64) + ")"
}

// offsetAt is the offset dist pixels away in direction dir (60000ths of
// a degree clockwise from the right, 0 for one that is no number).
func offsetAt(dist float64, dir string) (float64, float64) {
	a := 0.0
	if v, ok := chartNumber(dir); ok {
		a = math.Mod(v/60000, 360) * math.Pi / 180
	}
	return float64(dist * gomath.Cos(a)), float64(dist * gomath.Sin(a))
}

// filter is the SVG filter, of id effects, that draws the effects over
// the box x, y, w by h: the shape's alpha blurred, offset and flooded in
// the shadow's colour, dilated, blurred and flooded in the glow's, both
// under the shape, whose own edges a soft edge fades by its blurred
// alpha; and over it an inner shadow, the alpha outside the shape
// blurred, offset and flooded, kept inside it.
func (e dmlEffects) filter(x, y, w, h float64) string {
	var b strings.Builder
	b.WriteString(`<filter id="effects" filterUnits="userSpaceOnUse" x="` + f2(x) + `" y="` + f2(y) + `" width="` + f2(w) + `" height="` + f2(h) + `">`)
	source := "SourceGraphic"
	if e.soft > 0 {
		b.WriteString(`<feGaussianBlur in="SourceAlpha" stdDeviation="` + f2(e.soft/2.5) + `" result="edge"/>` +
			`<feComposite in="SourceGraphic" in2="edge" operator="in" result="soft"/>`)
		source = "soft"
	}
	var layers []string
	if e.outer.color != "" {
		b.WriteString(`<feGaussianBlur in="SourceAlpha" stdDeviation="` + f2(e.outer.blur/2) + `" result="shadowBlur"/>` +
			`<feOffset in="shadowBlur" dx="` + f2(e.outer.x) + `" dy="` + f2(e.outer.y) + `" result="shadowAt"/>` +
			`<feFlood flood-color="` + e.outer.color + `" flood-opacity="` + f2(e.outer.alpha) + `" result="shadowPaint"/>` +
			`<feComposite in="shadowPaint" in2="shadowAt" operator="in" result="shadow"/>`)
		layers = append(layers, "shadow")
	}
	if e.glowColor != "" {
		b.WriteString(`<feMorphology in="SourceAlpha" operator="dilate" radius="` + f2(e.glow/2) + `" result="grown"/>` +
			`<feGaussianBlur in="grown" stdDeviation="` + f2(e.glow/4) + `" result="glowBlur"/>` +
			`<feFlood flood-color="` + e.glowColor + `" flood-opacity="` + f2(e.glowAlpha) + `" result="glowPaint"/>` +
			`<feComposite in="glowPaint" in2="glowBlur" operator="in" result="glow"/>`)
		layers = append(layers, "glow")
	}
	layers = append(layers, source)
	if e.inner.color != "" {
		b.WriteString(`<feComponentTransfer in="SourceAlpha" result="outside"><feFuncA type="table" tableValues="1 0"/></feComponentTransfer>` +
			`<feGaussianBlur in="outside" stdDeviation="` + f2(e.inner.blur/2) + `" result="innerBlur"/>` +
			`<feOffset in="innerBlur" dx="` + f2(e.inner.x) + `" dy="` + f2(e.inner.y) + `" result="innerAt"/>` +
			`<feFlood flood-color="` + e.inner.color + `" flood-opacity="` + f2(e.inner.alpha) + `" result="innerPaint"/>` +
			`<feComposite in="innerPaint" in2="innerAt" operator="in" result="innerShadow"/>` +
			`<feComposite in="innerShadow" in2="SourceAlpha" operator="in" result="inner"/>`)
		layers = append(layers, "inner")
	}
	b.WriteString("<feMerge>")
	for _, l := range layers {
		b.WriteString(`<feMergeNode in="` + l + `"/>`)
	}
	b.WriteString("</feMerge></filter>")
	return b.String()
}

// defs are the definitions a reflection of a shape h high, w wide,
// draws with: the mask it fades by, from its start opacity at its start
// to its end opacity at its end, and its blur.
func (r dmlReflection) defs(w, h float64) string {
	top := h + r.dist
	out := `<linearGradient id="reflectionFade" gradientUnits="userSpaceOnUse" x1="0" y1="` + f2(top) + `" x2="0" y2="` + f2(top+h) + `">` +
		`<stop offset="` + f2(r.startAt) + `" stop-color="#ffffff" stop-opacity="` + f2(r.startA) + `"/>` +
		`<stop offset="` + f2(r.endAt) + `" stop-color="#ffffff" stop-opacity="` + f2(r.endA) + `"/></linearGradient>` +
		`<mask id="reflection" maskUnits="userSpaceOnUse" x="` + f2(-w) + `" y="` + f2(top) + `" width="` + f2(3*w) + `" height="` + f2(h) + `">` +
		`<rect x="` + f2(-w) + `" y="` + f2(top) + `" width="` + f2(3*w) + `" height="` + f2(h) + `" fill="url(#reflectionFade)"/></mask>`
	if r.blur > 0 {
		out += `<filter id="reflectionBlur"><feGaussianBlur stdDeviation="` + f2(r.blur/2) + `"/></filter>`
	}
	return out
}

// use is the reflection of the shape (the element of id shape) h high:
// the shape turned upside down below it, faded and blurred.
func (r dmlReflection) use(h float64) string {
	blur := ""
	if r.blur > 0 {
		blur = ` filter="url(#reflectionBlur)"`
	}
	return `<g mask="url(#reflection)"` + blur + `><use href="#shape" transform="translate(0 ` + f2(2*h+r.dist) + `) scale(1 -1)"/></g>`
}
