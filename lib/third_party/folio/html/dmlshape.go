package html

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// DrawingML shapes, shared by the formats that draw them: a shape's
// fill and outline from its own properties or, failing those, from the
// theme's format scheme through its style, drawn with its geometry as
// an SVG picture behind whatever text it holds.

// dmlPaint is how a shape is filled: an SVG paint ("none" for no fill),
// the definitions it names, and its opacity.
type dmlPaint struct {
	paint, defs string
	alpha       float64
}

// dmlLine is a shape's outline: its colour ("" for none), width in
// pixels, dashes and opacity.
type dmlLine struct {
	color string
	width float64
	dash  string
	alpha float64
}

// fillChoice is the fill choice among the children of n (noFill,
// solidFill, gradFill, pattFill, blipFill, grpFill), nil for none.
func fillChoice(n *xnode) *xnode {
	for _, k := range n.children() {
		switch k.name {
		case "noFill", "solidFill", "gradFill", "pattFill", "blipFill", "grpFill":
			return k
		}
	}
	return nil
}

// paintOf is the paint a fill choice gives, with id naming its
// gradient; false for a choice that paints nothing lys draws here (a
// picture fill, which the caller draws as a picture).
func (t ooxmlTheme) paintOf(f *xnode, id string) (dmlPaint, bool) {
	switch f.name {
	case "noFill":
		return dmlPaint{paint: "none", alpha: 1}, true
	case "solidFill":
		col, a := t.drawingColor(f)
		if col == "" {
			return dmlPaint{}, false
		}
		return dmlPaint{paint: col, alpha: a}, true
	case "pattFill":
		col, a := t.drawingColor(f.child("fgClr"))
		if col == "" {
			return dmlPaint{}, false
		}
		back, _ := t.drawingColor(f.child("bgClr"))
		if back != "" {
			col = blend(col, back, 0.5)
		}
		return dmlPaint{paint: col, alpha: a}, true
	case "gradFill":
		var stops strings.Builder
		for _, gs := range f.child("gsLst").all("gs") {
			col, a := t.drawingColor(gs)
			pos, err := strconv.ParseFloat(gs.at("pos"), 64)
			if col == "" || err != nil {
				continue
			}
			stops.WriteString(`<stop offset="` + px(round2(float64(pos/100000))) + `" stop-color="` + col + `" stop-opacity="` + px(round2(a)) + `"/>`)
		}
		if stops.Len() == 0 {
			return dmlPaint{}, false
		}
		if p := f.child("path"); p != nil {
			return dmlPaint{paint: "url(#" + id + ")", alpha: 1, defs: `<radialGradient id="` + id + `" cx="0.5" cy="0.5" r="0.7">` + stops.String() + `</radialGradient>`}, true
		}
		ang, _ := strconv.ParseFloat(f.child("lin").at("ang"), 64)
		x1, y1, x2, y2 := xlsxDirection(float64(ang / 60000))
		return dmlPaint{paint: "url(#" + id + ")", alpha: 1, defs: `<linearGradient id="` + id + `" x1="` + px(round2(x1)) + `" y1="` + px(round2(y1)) +
			`" x2="` + px(round2(x2)) + `" y2="` + px(round2(y2)) + `">` + stops.String() + `</linearGradient>`}, true
	}
	return dmlPaint{}, false
}

// shapeFill is a shape's fill: its own properties', else its style's
// fill reference into the theme's fill styles in the reference's
// colour; false for none.
func (t ooxmlTheme) shapeFill(spPr, style *xnode, id string) (dmlPaint, bool) {
	if f := fillChoice(spPr); f != nil {
		return t.paintOf(f, id)
	}
	ref := style.child("fillRef")
	idx, err := strconv.Atoi(ref.at("idx"))
	if err != nil {
		return dmlPaint{}, false
	}
	list := t.fills
	if idx >= 1001 {
		list, idx = t.backs, idx-1000
	}
	if idx < 1 || idx > len(list) {
		return dmlPaint{}, false
	}
	ph, _ := t.drawingColor(ref)
	return t.withPlaceholder(ph).paintOf(list[idx-1], id)
}

// The dashes of DrawingML's preset dash styles, in line widths.
var dmlDashes = map[string]string{
	"dash": "4 3", "sysDash": "3 1", "dot": "1 1", "sysDot": "1 1", "dashDot": "4 3 1 3",
	"lgDash": "8 3", "lgDashDot": "8 3 1 3", "lgDashDotDot": "8 3 1 3 1 3", "sysDashDot": "3 1 1 1", "sysDashDotDot": "3 1 1 1 1 1",
}

// shapeLine is a shape's outline: its own properties' ln, else its
// style's line reference into the theme's line styles.
func (t ooxmlTheme) shapeLine(spPr, style *xnode) (dmlLine, bool) {
	ln := spPr.child("ln")
	theme := t
	var base *xnode
	if ref := style.child("lnRef"); ref != nil {
		if idx, err := strconv.Atoi(ref.at("idx")); err == nil && idx >= 1 && idx <= len(t.lines) {
			base = t.lines[idx-1]
			ph, _ := t.drawingColor(ref)
			theme = t.withPlaceholder(ph)
		}
	}
	if ln == nil && base == nil {
		return dmlLine{}, false
	}
	var out dmlLine
	out.alpha = 1
	for _, l := range []*xnode{base, ln} {
		if l == nil {
			continue
		}
		if w, err := strconv.ParseFloat(l.at("w"), 64); err == nil && w >= 0 {
			out.width = float64(w / emuPerPixel)
		}
		switch f := fillChoice(l); {
		case f == nil:
		case f.name == "noFill":
			out.color = ""
		default:
			if p, ok := theme.paintOf(f, "ln"); ok && !strings.HasPrefix(p.paint, "url(") {
				out.color, out.alpha = p.paint, p.alpha
			}
		}
		if d := l.child("prstDash").at("val"); d != "" {
			out.dash = dmlDashes[d]
		}
	}
	if out.color == "" {
		return dmlLine{}, false
	}
	if out.width <= 0 {
		out.width = 0.75
	}
	return out, true
}

// adjustments are the adjust values a shape's preset geometry sets.
func adjustments(geom *xnode) map[string]float64 {
	out := map[string]float64{}
	for _, gd := range geom.child("avLst").all("gd") {
		f := strings.TrimSpace(gd.at("fmla"))
		if v, ok := strings.CutPrefix(f, "val "); ok {
			if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				out[gd.at("name")] = n
			}
		}
	}
	return out
}

// geometryOf is the paths of a shape's geometry, custom or preset, over
// a w by h box.
func geometryOf(spPr *xnode, w, h float64) []geomPath {
	if cust := spPr.child("custGeom"); cust != nil {
		return customPaths(cust, w, h)
	}
	geom := spPr.child("prstGeom")
	return presetPaths(geom.at("prst"), adjustments(geom), w, h)
}

// dmlTurn is how a shape is turned in its box: rotated (degrees,
// clockwise about its centre) and flipped.
type dmlTurn struct {
	rot          float64
	flipH, flipV bool
}

// turnOf reads a shape's rotation and flips from its xfrm.
func turnOf(spPr *xnode) dmlTurn {
	x := spPr.child("xfrm")
	rot, _ := strconv.ParseFloat(x.at("rot"), 64)
	return dmlTurn{rot: float64(rot / 60000), flipH: attrOn(x.at("flipH")), flipV: attrOn(x.at("flipV"))}
}

// bounds is the box a w by h shape turned so covers, about the same
// centre: its offset from the shape's box and its size.
func (t dmlTurn) bounds(w, h float64) (dx, dy, bw, bh float64) {
	r := float64(float64(t.rot*math.Pi) / 180)
	c, s := math.Abs(gomath.Cos(r)), math.Abs(gomath.Sin(r))
	bw, bh = float64(w*c)+float64(h*s), float64(w*s)+float64(h*c)
	return float64((w - bw) / 2), float64((h - bh) / 2), bw, bh
}

// group opens the SVG group that turns and flips a w by h shape drawn
// in it about its centre.
func (t dmlTurn) group(w, h float64) string {
	sx, sy := 1.0, 1.0
	if t.flipH {
		sx = -1
	}
	if t.flipV {
		sy = -1
	}
	return `<g transform="translate(` + f2(float64(w/2)) + " " + f2(float64(h/2)) + ") rotate(" + f2(t.rot) + ") scale(" + f2(sx) + " " + f2(sy) + ") translate(" + f2(float64(-w/2)) + " " + f2(float64(-h/2)) + `)">`
}

// The arrowheads a line ends may carry, drawn in the line's width.
var dmlArrows = map[string]string{
	"triangle": `<path d="M0 0L10 5L0 10Z" fill="C"/>`,
	"arrow":    `<path d="M0 0L10 5L0 10" fill="none" stroke="C" stroke-width="1.5"/>`,
	"stealth":  `<path d="M0 0L10 5L0 10L3 5Z" fill="C"/>`,
	"diamond":  `<path d="M0 5L5 0L10 5L5 10Z" fill="C"/>`,
	"oval":     `<circle cx="5" cy="5" r="5" fill="C"/>`,
}

// dmlPicture is a shape's picture: its SVG and where it lies against the
// shape's box (offset and size, which turned and outlined shapes widen).
type dmlPicture struct {
	svg            string
	dx, dy, bw, bh float64
}

// shapePicture is the picture of a w by h shape's geometry, filled and
// outlined as its properties and style say, turned as its xfrm says,
// with the arrowheads its line ends carry; false for a shape that draws
// neither fill nor line.
func (t ooxmlTheme) shapePicture(spPr, style *xnode, w, h float64) (dmlPicture, bool) {
	fill, hasFill := t.shapeFill(spPr, style, "f")
	line, hasLine := t.shapeLine(spPr, style)
	if (!hasFill || fill.paint == "none") && !hasLine || w < 0 || h < 0 || w == 0 && h == 0 {
		return dmlPicture{}, false
	}
	turn := turnOf(spPr)
	geom := spPr.child("prstGeom")
	ex0, ey0, ex1, ey1 := presetExtent(geom.at("prst"), adjustments(geom), w, h)
	dx, dy, bw, bh := turn.bounds(ex1-ex0, ey1-ey0)
	dx, dy = dx+ex0, dy+ey0
	pad := 0.0
	if hasLine {
		pad = float64(line.width*2) + 1
	}
	effects := t.shapeEffects(spPr, style)
	pad += effects.reach()
	dx, dy, bw, bh = dx-pad, dy-pad, bw+float64(2*pad), bh+float64(2*pad)
	if r := effects.reflection; r != nil {
		bh = math.Max(bh, float64(h+r.dist+float64(h*r.endAt)+float64(r.blur*2))-dy)
	}
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + f2(bw) + `" height="` + f2(bh) + `" viewBox="` + f2(dx) + " " + f2(dy) + " " + f2(bw) + " " + f2(bh) + `">`)
	b.WriteString("<defs>" + fill.defs)
	if !effects.none() {
		b.WriteString(effects.filter(dx, dy, bw, bh))
	}
	if r := effects.reflection; r != nil {
		b.WriteString(r.defs(w, h))
	}
	ln := spPr.child("ln")
	for _, end := range []string{"headEnd", "tailEnd"} {
		if shape, ok := dmlArrows[ln.child(end).at("type")]; ok && hasLine {
			b.WriteString(`<marker id="` + end + `" viewBox="0 0 10 10" refX="5" refY="5" markerWidth="3" markerHeight="3" orient="auto-start-reverse">` + strings.ReplaceAll(shape, `"C"`, `"`+line.color+`"`) + `</marker>`)
		}
	}
	b.WriteString("</defs>")
	if !effects.none() {
		b.WriteString(`<g filter="url(#effects)">`)
	}
	b.WriteString(turn.group(w, h) + `<g id="shape">`)
	for _, p := range geometryOf(spPr, w, h) {
		if p.d == "" {
			continue
		}
		b.WriteString(`<path d="` + p.d + `"`)
		if hasFill && p.filled {
			b.WriteString(` fill="` + fill.paint + `"`)
			if fill.alpha < 1 {
				b.WriteString(` fill-opacity="` + f2(fill.alpha) + `"`)
			}
		} else {
			b.WriteString(` fill="none"`)
		}
		if hasLine && p.stroke {
			b.WriteString(` stroke="` + line.color + `" stroke-width="` + f2(line.width) + `"`)
			if line.alpha < 1 {
				b.WriteString(` stroke-opacity="` + f2(line.alpha) + `"`)
			}
			if line.dash != "" {
				var dash []string
				for _, d := range strings.Fields(line.dash) {
					n, _ := strconv.ParseFloat(d, 64)
					dash = append(dash, f2(float64(n*math.Max(line.width, 1))))
				}
				b.WriteString(` stroke-dasharray="` + strings.Join(dash, " ") + `"`)
			}
			if _, ok := dmlArrows[ln.child("headEnd").at("type")]; ok && !p.filled {
				b.WriteString(` marker-start="url(#headEnd)"`)
			}
			if _, ok := dmlArrows[ln.child("tailEnd").at("type")]; ok && !p.filled {
				b.WriteString(` marker-end="url(#tailEnd)"`)
			}
		}
		b.WriteString("/>")
	}
	b.WriteString("</g></g>")
	if !effects.none() {
		b.WriteString("</g>")
	}
	if r := effects.reflection; r != nil {
		b.WriteString(turn.group(w, h) + r.use(h) + "</g>")
	}
	b.WriteString("</svg>")
	return dmlPicture{svg: b.String(), dx: dx, dy: dy, bw: bw, bh: bh}, true
}
