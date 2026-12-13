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

// dmlEffects are the effects a shape draws with: an outer shadow's
// offset, blur and colour, a glow's reach and colour, and a soft edge's
// reach, each in pixels and absent where its colour or reach is none.
type dmlEffects struct {
	shadowX, shadowY, shadowBlur float64
	shadow                       string
	shadowAlpha                  float64
	glow                         float64
	glowColor                    string
	glowAlpha                    float64
	soft                         float64
}

// none reports effects that draw nothing.
func (e dmlEffects) none() bool { return e.shadow == "" && e.glowColor == "" && e.soft == 0 }

// reach is how far beyond its shape the effects draw.
func (e dmlEffects) reach() float64 {
	r := 0.0
	if e.shadow != "" {
		r = math.Max(math.Abs(e.shadowX), math.Abs(e.shadowY)) + float64(e.shadowBlur*1.5)
	}
	if e.glowColor != "" {
		r = math.Max(r, float64(e.glow*1.5))
	}
	return r
}

// shapeEffects are the effects a shape's properties list (effectLst),
// else those of the theme's effect style its style names (effectRef),
// coloured by the style's colour where the theme's say phClr: an outer
// shadow, a glow and a soft edge, the others ignored.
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
	reach := func(n *xnode, name string) float64 {
		v, ok := chartNumber(n.at(name))
		if !ok || v <= 0 {
			return 0
		}
		return math.Min(v/emuPerPixel, dmlMaxEffect)
	}
	if s := lst.child("outerShdw"); s != nil {
		if col, alpha := theme.drawingColor(s); col != "" {
			dist := reach(s, "dist")
			dir := 0.0
			if v, ok := chartNumber(s.at("dir")); ok {
				dir = math.Mod(v/60000, 360) * math.Pi / 180
			}
			e.shadow, e.shadowAlpha, e.shadowBlur = col, alpha, reach(s, "blurRad")
			e.shadowX, e.shadowY = float64(dist*gomath.Cos(dir)), float64(dist*gomath.Sin(dir))
		}
	}
	if g := lst.child("glow"); g != nil {
		if col, alpha := theme.drawingColor(g); col != "" && reach(g, "rad") > 0 {
			e.glow, e.glowColor, e.glowAlpha = reach(g, "rad"), col, alpha
		}
	}
	e.soft = reach(lst.child("softEdge"), "rad")
	return e
}

// filter is the SVG filter, of id effects, that draws the effects over
// the box x, y, w by h: the shape's alpha blurred, offset and flooded in
// the shadow's colour, dilated, blurred and flooded in the glow's, both
// under the shape, whose own edges a soft edge fades by its blurred
// alpha.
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
	if e.shadow != "" {
		b.WriteString(`<feGaussianBlur in="SourceAlpha" stdDeviation="` + f2(e.shadowBlur/2) + `" result="shadowBlur"/>` +
			`<feOffset in="shadowBlur" dx="` + f2(e.shadowX) + `" dy="` + f2(e.shadowY) + `" result="shadowAt"/>` +
			`<feFlood flood-color="` + e.shadow + `" flood-opacity="` + f2(e.shadowAlpha) + `" result="shadowPaint"/>` +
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
	b.WriteString("<feMerge>")
	for _, l := range append(layers, source) {
		b.WriteString(`<feMergeNode in="` + l + `"/>`)
	}
	b.WriteString("</feMerge></filter>")
	return b.String()
}
