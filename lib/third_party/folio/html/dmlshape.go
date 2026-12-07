package html

import (
	"math"
	"strconv"
	"strings"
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

// geometryPath is the outline of preset geometry prst over a w by h
// box, as an SVG path: rectangles, rounded rectangles and ellipses, the
// others their box until their own paths are written.
func geometryPath(prst string, adj map[string]float64, w, h float64) string {
	switch prst {
	case "roundRect":
		r := float64(math.Min(w, h) * adjust(adj, "adj", 16667))
		return "M" + f2(r) + " 0H" + f2(w-r) + "A" + f2(r) + " " + f2(r) + " 0 0 1 " + f2(w) + " " + f2(r) + "V" + f2(h-r) +
			"A" + f2(r) + " " + f2(r) + " 0 0 1 " + f2(w-r) + " " + f2(h) + "H" + f2(r) + "A" + f2(r) + " " + f2(r) + " 0 0 1 0 " + f2(h-r) +
			"V" + f2(r) + "A" + f2(r) + " " + f2(r) + " 0 0 1 " + f2(r) + " 0Z"
	case "ellipse":
		return "M0 " + f2(float64(h/2)) + "A" + f2(float64(w/2)) + " " + f2(float64(h/2)) + " 0 1 1 " + f2(w) + " " + f2(float64(h/2)) + "A" + f2(float64(w/2)) + " " + f2(float64(h/2)) + " 0 1 1 0 " + f2(float64(h/2)) + "Z"
	}
	return "M0 0H" + f2(w) + "V" + f2(h) + "H0Z"
}

// adjust is the adjust value name of a shape's guides as a fraction,
// def (in 100000ths) where it sets none.
func adjust(adj map[string]float64, name string, def float64) float64 {
	if v, ok := adj[name]; ok {
		return float64(v / 100000)
	}
	return float64(def / 100000)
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

// shapePicture is the picture of a w by h shape's geometry, filled and
// outlined as its properties and style say; false for a shape that
// draws neither.
func (t ooxmlTheme) shapePicture(spPr, style *xnode, w, h float64) (string, bool) {
	fill, hasFill := t.shapeFill(spPr, style, "f")
	line, hasLine := t.shapeLine(spPr, style)
	if (!hasFill || fill.paint == "none") && !hasLine || w <= 0 || h <= 0 {
		return "", false
	}
	geom := spPr.child("prstGeom")
	pad := 0.0
	if hasLine {
		pad = float64(line.width / 2)
	}
	var b strings.Builder
	sw, sh := f2(w+float64(2*pad)), f2(h+float64(2*pad))
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + sw + `" height="` + sh + `" viewBox="` + f2(-pad) + " " + f2(-pad) + " " + sw + " " + sh + `">`)
	if fill.defs != "" {
		b.WriteString("<defs>" + fill.defs + "</defs>")
	}
	b.WriteString(`<path d="` + geometryPath(geom.at("prst"), adjustments(geom), w, h) + `"`)
	if hasFill {
		b.WriteString(` fill="` + fill.paint + `"`)
		if fill.alpha < 1 {
			b.WriteString(` fill-opacity="` + f2(fill.alpha) + `"`)
		}
	} else {
		b.WriteString(` fill="none"`)
	}
	if hasLine {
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
	}
	b.WriteString("/></svg>")
	return b.String(), true
}
