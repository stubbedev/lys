package html

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// odfShapeTypes are the DrawingML presets of the enhanced geometry
// types ODF names its custom shapes by.
var odfShapeTypes = map[string]string{
	"rectangle": "rect", "round-rectangle": "roundRect", "ellipse": "ellipse", "circle": "ellipse", "isosceles-triangle": "triangle",
	"right-triangle": "rtTriangle", "diamond": "diamond", "parallelogram": "parallelogram", "trapezoid": "trapezoid",
	"pentagon": "pentagon", "hexagon": "hexagon", "octagon": "octagon", "cross": "plus", "star4": "star4", "star5": "star5",
	"star6": "star6", "star8": "star8", "star12": "star12", "star24": "star24", "right-arrow": "rightArrow", "left-arrow": "leftArrow",
	"up-arrow": "upArrow", "down-arrow": "downArrow", "left-right-arrow": "leftRightArrow", "up-down-arrow": "upDownArrow",
	"heart": "heart", "lightning": "lightningBolt", "cube": "cube", "can": "can", "ring": "donut", "chevron": "chevron",
	"pentagon-right": "homePlate", "flowchart-process": "flowChartProcess", "flowchart-decision": "flowChartDecision",
	"flowchart-terminator": "flowChartTerminator", "flowchart-connector": "flowChartConnector",
}

// odpPage is a page of a presentation or drawing: its own shapes, its
// master page's, and its background.
type odpPage struct {
	shapes, master *xnode
	background     string
}

// openODP reads an OpenDocument presentation or drawing from its
// package.
func openODP(o *ooxml) (*Document, error) {
	styles, content, meta, err := odfParts(o)
	if err != nil {
		return nil, err
	}
	return readODP(o, styles, content, meta)
}

// readODP reads an OpenDocument presentation or drawing from its styles,
// content and meta elements: each page a page of its size, its
// background, its master page's shapes that fill no placeholder, and its
// own shapes, their geometry filled and outlined as their styles say,
// their pictures, tables and text.
func readODP(o *ooxml, styles, content, meta *xnode) (*Document, error) {
	body := content.child("body")
	kind, root := KindODP, body.child("presentation")
	if root == nil {
		kind, root = KindODG, body.child("drawing")
	}
	if root == nil {
		return nil, fmt.Errorf("%w: the document has no presentation or drawing body", ErrInvalid)
	}
	c := &odt{odfStyles: readODFStyles(styles, content), o: o, body: &strings.Builder{}, media: map[string]docPicture{}, counters: map[string][]int{}}
	masters := map[string]*xnode{}
	for _, m := range styles.child("master-styles").all("master-page") {
		masters[m.at("name")] = m
	}
	w, h := 960.0, 540.0
	d := &Document{kind: kind, meta: odfMeta(meta.child("meta"))}
	pages := map[string][]byte{}
	for i, pg := range root.all("page") {
		if len(d.spine) >= pptxMaxSlide {
			break
		}
		master := masters[pg.at("master-page-name")]
		if i == 0 {
			w, h = c.pageSize(master, w, h)
		}
		name := slideName(len(d.spine))
		page, err := c.slide(odpPage{shapes: pg, master: master, background: c.background(pg, master)}, w, h)
		if err != nil {
			return nil, err
		}
		pages[name] = page
		item := Item{Path: name, Type: "application/xhtml+xml", Linear: true}
		d.spine = append(d.spine, item)
		d.manifest = append(d.manifest, item)
		title := pg.at("name")
		for _, f := range pg.all("frame") {
			if f.at("class") == "title" {
				if t := strings.Join(strings.Fields(textOf(f)), " "); t != "" {
					title = t
				}
			}
		}
		if title == "" {
			title = "Slide " + strconv.Itoa(i+1)
		}
		d.outline = append(d.outline, Outline{Title: title, Path: name})
	}
	if len(d.spine) == 0 {
		return nil, fmt.Errorf("%w: the document has no pages", ErrInvalid)
	}
	d.natural = LayoutOptions{Width: float32(w), Height: float32(h)}
	sheet := slidesSheet(w, h)
	d.manifest = append(d.manifest, Item{Path: pptxSheet, Type: "text/css"})
	for _, name := range slices.Sorted(maps.Keys(c.media)) {
		d.manifest = append(d.manifest, Item{Path: name, Type: c.media[name].kind})
	}
	d.read = func(p string) ([]byte, error) {
		if b, ok := pages[p]; ok {
			return b, nil
		}
		if p == pptxSheet {
			return sheet, nil
		}
		if m, ok := c.media[p]; ok {
			return m.data, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}

// textOf is the text an element holds, its paragraphs a line each.
func textOf(n *xnode) string {
	var b strings.Builder
	var walk func(n *xnode, depth int)
	walk = func(n *xnode, depth int) {
		if depth > ooxmlMaxDepth {
			return
		}
		for _, k := range n.kids {
			switch k.name {
			case "":
				b.WriteString(k.text)
			case "p", "h":
				walk(k, depth+1)
				b.WriteString("\n")
			default:
				walk(k, depth+1)
			}
		}
	}
	walk(n, 0)
	return b.String()
}

// pageSize is the size of the page layout a master page names, w by h
// where it names none.
func (c *odt) pageSize(master *xnode, w, h float64) (float64, float64) {
	for _, l := range c.pageLayouts {
		if master == nil || l.at("name") != master.at("page-layout-name") {
			continue
		}
		p := l.child("page-layout-properties")
		if v := cssPixels(p.at("page-width")); v > 0 {
			w = v
		}
		if v := cssPixels(p.at("page-height")); v > 0 {
			h = v
		}
	}
	return w, h
}

// background is a page's fill, its own drawing-page style's, else its
// master page's: a colour, "" for none.
func (c *odt) background(pg, master *xnode) string {
	for _, style := range []string{pg.at("style-name"), master.at("style-name")} {
		if style == "" {
			continue
		}
		fill := c.styleOf("drawing-page", style, func(s *odfStyle) string { return propOf(s, "fill") })
		col := c.styleOf("drawing-page", style, func(s *odfStyle) string { return propOf(s, "fill-color") })
		if fill == "solid" && ooxmlColor(col) != "" {
			return ooxmlColor(col)
		}
		if fill == "none" {
			return ""
		}
	}
	return ""
}

// propOf is a property a style itself sets, "" for none.
func propOf(s *odfStyle, attr string) string {
	for _, p := range s.props {
		if v := p.at(attr); v != "" {
			return v
		}
	}
	return ""
}

// slide writes a page w by h: its background, its master's shapes that
// fill no placeholder, and its own.
func (c *odt) slide(p odpPage, w, h float64) ([]byte, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
		`<link rel="stylesheet" type="text/css" href="` + pptxSheet + `"/></head><body><div class="slide">`)
	if p.background != "" {
		b.WriteString(`<div class="shape" style="left:0;top:0;width:` + px(w) + "px;height:" + px(h) + "px;background-color:" + p.background + `"></div>`)
	}
	if err := c.shapes(&b, p.master, true, 0); err != nil {
		return nil, err
	}
	if err := c.shapes(&b, p.shapes, false, 0); err != nil {
		return nil, err
	}
	b.WriteString("</div></body></html>")
	return []byte(b.String()), nil
}

// shapes writes the shapes of a page, a master page's placeholders left
// out, groups' members in turn.
func (c *odt) shapes(b *strings.Builder, n *xnode, master bool, depth int) error {
	if depth > ooxmlMaxDepth {
		return nil
	}
	for _, k := range n.children() {
		if master && k.at("class") != "" {
			continue
		}
		switch k.name {
		case "g":
			if err := c.shapes(b, k, master, depth+1); err != nil {
				return err
			}
		case "frame", "custom-shape", "rect", "ellipse", "circle", "line", "polygon", "polyline", "path", "connector":
			if err := c.shape(b, k, depth); err != nil {
				return err
			}
		}
	}
	return nil
}

// odfFrame is where a shape lies on its page and how it is turned.
type odfFrame struct {
	x, y, w, h, rot float64
}

// frameOfShape is a shape's place: its x, y, width and height; for a
// transformed one, which its transform turns about its top left corner
// (anticlockwise, in radians) and then moves, the frame of the same
// centre turned about that centre (clockwise, in degrees); a line's the
// box its ends span.
func frameOfShape(s *xnode) odfFrame {
	if s.name == "line" {
		x1, y1, x2, y2 := cssPixels(s.at("x1")), cssPixels(s.at("y1")), cssPixels(s.at("x2")), cssPixels(s.at("y2"))
		return odfFrame{x: min(x1, x2), y: min(y1, y2), w: math.Abs(x2 - x1), h: math.Abs(y2 - y1)}
	}
	f := odfFrame{x: cssPixels(s.at("x")), y: cssPixels(s.at("y")), w: cssPixels(s.at("width")), h: cssPixels(s.at("height"))}
	theta := 0.0
	if t := s.at("transform"); t != "" {
		for _, part := range strings.Split(t, ")") {
			name, args, ok := strings.Cut(strings.TrimSpace(part), "(")
			if !ok {
				continue
			}
			vals := strings.Fields(strings.ReplaceAll(args, ",", " "))
			switch strings.TrimSpace(name) {
			case "rotate":
				if len(vals) > 0 {
					if r, err := strconv.ParseFloat(vals[0], 64); err == nil {
						theta = r
					}
				}
			case "translate":
				if len(vals) > 1 {
					f.x, f.y = cssPixels(vals[0]), cssPixels(vals[1])
				}
			}
		}
	}
	if theta != 0 {
		cos, sin := gomath.Cos(theta), gomath.Sin(theta)
		cx := f.x + float64(float64(f.w/2)*cos) + float64(float64(f.h/2)*sin)
		cy := f.y - float64(float64(f.w/2)*sin) + float64(float64(f.h/2)*cos)
		f.x, f.y, f.rot = cx-float64(f.w/2), cy-float64(f.h/2), float64(float64(-theta*180)/math.Pi)
	}
	return f
}

// shape writes a shape where it lies: its geometry filled and outlined,
// a frame's picture or table, and its text in a cell anchored and
// padded as its style says.
func (c *odt) shape(b *strings.Builder, s *xnode, depth int) error {
	f := frameOfShape(s)
	if f.w <= 0 && f.h <= 0 {
		return nil
	}
	family, style := "graphic", attrIn(s, odfDrawNS, "style-name")
	if v := attrIn(s, odfPresentationNS, "style-name"); v != "" {
		family, style = "presentation", v
	}
	var inner strings.Builder
	svg, box, err := c.geometry(s, family, style, f)
	if err != nil {
		return err
	}
	if svg != "" {
		inner.WriteString(`<img src="` + c.keepSVG(svg) + `" style="position:absolute;left:` + px(round2(box[0])) + "px;top:" + px(round2(box[1])) +
			"px;width:" + px(round2(box[2])) + "px;height:" + px(round2(box[3])) + `px"/>`)
	}
	text := s
	if s.name == "frame" {
		switch {
		case s.child("image") != nil:
			if src := c.picture(s.child("image")); src != "" {
				inner.WriteString(`<img src="` + esc(src) + `" style="position:absolute;left:0;top:0;width:` + px(round2(f.w)) + "px;height:" + px(round2(f.h)) + `px"/>`)
			}
			text = nil
		case s.child("table") != nil:
			inner.WriteString(c.capture(func() { c.table(s.child("table"), depth+1) }))
			text = nil
		default:
			text = s.child("text-box")
		}
	}
	if text != nil && (findChild(text, "p", 0) != nil || findChild(text, "list", 0) != nil) {
		markup := c.capture(func() { c.block(text, depth+1) })
		css := c.styleCSS(family, style)
		if d := c.defs["graphic"]; d != nil {
			css = strings.Trim(c.propsCSS(d.props)+";"+css, ";")
		}
		valign := map[string]string{"middle": "middle", "bottom": "bottom"}[c.styleOf(family, style, func(st *odfStyle) string { return propOf(st, "textarea-vertical-align") })]
		if valign == "" {
			valign = "top"
		}
		cell := []string{"vertical-align:" + valign, "width:" + px(round2(f.w)) + "px", "height:" + px(round2(f.h)) + "px"}
		if css != "" {
			cell = append(cell, css)
		}
		inner.WriteString(`<table class="text-box" style="position:absolute;left:0;top:0"><tr><td style="` + esc(strings.Join(cell, ";")) + `">` + markup + `</td></tr></table>`)
	}
	if inner.Len() == 0 {
		return nil
	}
	b.WriteString(`<div class="shape" style="left:` + px(round2(f.x)) + "px;top:" + px(round2(f.y)) + "px;width:" + px(round2(f.w)) + "px;height:" +
		px(round2(f.h)) + `px">` + inner.String() + "</div>")
	return nil
}

// The namespaces of a shape's two style names.
const (
	odfDrawNS         = "urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
	odfPresentationNS = "urn:oasis:names:tc:opendocument:xmlns:presentation:1.0"
)

// attrIn is the value of n's attribute local in namespace space, "" for
// none.
func attrIn(n *xnode, space, local string) string {
	for _, a := range n.attr {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// keepSVG keeps a shape's picture, and is the name it is served by.
func (c *odt) keepSVG(svg string) string {
	name := "media/shape" + strconv.Itoa(len(c.media)+1) + ".svg"
	c.media[name] = docPicture{data: []byte(svg), kind: "image/svg+xml", name: name}
	return name
}

// presetDrawn is whether the fork draws preset geometry prst itself:
// presetPaths writes no case for a preset it does not, and draws it as
// its box, which rect draws by design. A preset's paths scale with its
// box, so a unit one answers for them all.
func presetDrawn(prst string) bool {
	switch prst {
	case "rect", "flowChartProcess":
		return true
	}
	return !slices.Equal(presetPaths(prst, nil, 1, 1), presetPaths("rect", nil, 1, 1))
}

// geometry is the SVG of a shape's geometry in its frame, filled and
// outlined as its style (and those it is based on, and the default
// graphic style) says, turned about its centre as its transform says,
// and the box the picture takes against the frame's top left corner
// (left, top, width, height), wider than the frame by its outline and
// its turn; "" for a shape that draws nothing.
func (c *odt) geometry(s *xnode, family, style string, f odfFrame) (string, [4]float64, error) {
	at := func(attr string) string {
		if v := c.styleOf(family, style, func(st *odfStyle) string { return propOf(st, attr) }); v != "" {
			return v
		}
		if d := c.defs["graphic"]; d != nil {
			return propOf(d, attr)
		}
		return ""
	}
	fill, stroke := "none", "none"
	if v := at("fill"); v == "solid" || v == "" && s.name != "frame" && s.name != "line" && s.name != "polyline" {
		fill = ooxmlColor(at("fill-color"))
		if fill == "" {
			fill = "#729fcf"
		}
	}
	if v := at("stroke"); v != "none" && (v != "" || s.name != "frame") {
		stroke = ooxmlColor(at("stroke-color"))
		if stroke == "" {
			stroke = "#3465a4"
		}
	}
	if fill == "none" && stroke == "none" {
		return "", [4]float64{}, nil
	}
	width := cssPixels(at("stroke-width"))
	if width <= 0 {
		width = 1
	}
	var paths []geomPath
	w, h := max(f.w, 1), max(f.h, 1)
	switch s.name {
	case "frame", "rect":
		paths = presetPaths("rect", nil, w, h)
	case "ellipse", "circle":
		paths = presetPaths("ellipse", nil, w, h)
	case "line":
		x1, y1, x2, y2 := cssPixels(s.at("x1"))-f.x, cssPixels(s.at("y1"))-f.y, cssPixels(s.at("x2"))-f.x, cssPixels(s.at("y2"))-f.y
		paths = []geomPath{{d: "M" + f2(x1) + " " + f2(y1) + "L" + f2(x2) + " " + f2(y2), stroke: true}}
	case "polygon", "polyline":
		paths = pointsPath(s.at("points"), s.at("viewBox"), w, h, s.name == "polygon")
	case "path":
		if d := scaledPath(s.at("d"), s.at("viewBox"), w, h); d != "" {
			paths = []geomPath{{d: d, filled: true, stroke: true}}
		}
	case "custom-shape":
		geom := s.child("enhanced-geometry")
		prst := odfShapeTypes[geom.at("type")]
		if v, ok := strings.CutPrefix(geom.at("type"), "ooxml-"); ok {
			prst = v
		}
		if v, ok := strings.CutPrefix(geom.at("type"), "mso-spt"); ok {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > math.MaxUint16 {
				return "", [4]float64{}, fmt.Errorf("%w: a shape preset of %q", ErrInvalid, geom.at("type"))
			}
			prst = artPresets[uint16(n)]
		}
		if presetDrawn(prst) {
			paths = presetPaths(prst, nil, w, h)
			break
		}
		if d := scaledPath(enhancedPath(geom.at("enhanced-path")), geom.at("viewBox"), w, h); d != "" {
			paths = []geomPath{{d: d, filled: true, stroke: true}}
			break
		}
		return "", [4]float64{}, fmt.Errorf("%w: a shape preset of %q", ErrInvalid, geom.at("type"))
	}
	if len(paths) == 0 {
		return "", [4]float64{}, nil
	}
	pad := 0.0
	if stroke != "none" {
		pad = width
	}
	dx, dy, bw, bh := dmlTurn{rot: f.rot}.bounds(w, h)
	box := [4]float64{dx - float64(pad/2), dy - float64(pad/2), bw + pad, bh + pad}
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + f2(box[2]) + `" height="` + f2(box[3]) + `" viewBox="` + f2(box[0]) + " " + f2(box[1]) + " " +
		f2(box[2]) + " " + f2(box[3]) + `"><g transform="rotate(` + f2(f.rot) + " " + f2(float64(w/2)) + " " + f2(float64(h/2)) + `)">`)
	for _, p := range paths {
		if p.d == "" {
			continue
		}
		pf, ps := "none", "none"
		if p.filled {
			pf = fill
		}
		if p.stroke {
			ps = stroke
		}
		b.WriteString(`<path d="` + p.d + `" fill="` + pf + `" stroke="` + ps + `" stroke-width="` + f2(width) + `"/>`)
	}
	b.WriteString("</g></svg>")
	return b.String(), box, nil
}

// viewBox reads an svg:viewBox: its origin and size, the unit square
// for none.
func viewBox(v string) (x, y, w, h float64) {
	f := strings.Fields(strings.ReplaceAll(v, ",", " "))
	if len(f) != 4 {
		return 0, 0, 1, 1
	}
	var n [4]float64
	for i, s := range f {
		n[i], _ = strconv.ParseFloat(s, 64)
	}
	if n[2] <= 0 || n[3] <= 0 {
		return 0, 0, 1, 1
	}
	return n[0], n[1], n[2], n[3]
}

// pointsPath is the path of an svg:points list in its viewBox's units,
// scaled to w by h, closed and filled for a polygon, open for a
// polyline; none for fewer than two points.
func pointsPath(points, box string, w, h float64, closed bool) []geomPath {
	nums := strings.Fields(strings.ReplaceAll(points, ",", " "))
	if len(nums) < 4 {
		return nil
	}
	var d strings.Builder
	for i := 0; i+1 < len(nums); i += 2 {
		if i == 0 {
			d.WriteString("M")
		} else {
			d.WriteString("L")
		}
		d.WriteString(nums[i] + " " + nums[i+1] + " ")
	}
	if closed {
		d.WriteString("Z")
	}
	scaled := scaledPath(d.String(), box, w, h)
	if scaled == "" {
		return nil
	}
	return []geomPath{{d: scaled, filled: closed, stroke: true}}
}

// scaledPath is an SVG path in its viewBox's units scaled to w by h, its
// absolute and relative coordinates both; "" for none.
func scaledPath(d, box string, w, h float64) string {
	x0, y0, bw, bh := viewBox(box)
	sx, sy := w/bw, h/bh
	var out strings.Builder
	cmd := byte('M')
	axis := 0
	for _, tok := range pathTokens(d) {
		if len(tok) == 1 && strings.ContainsRune("MmLlCcQqZzHhVvSsTt", rune(tok[0])) {
			cmd, axis = tok[0], 0
			out.WriteByte(cmd)
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			return ""
		}
		relative := cmd >= 'a'
		switch {
		case cmd == 'H' || cmd == 'h':
			if !relative {
				v -= x0
			}
			v = float64(v * (sx))
		case cmd == 'V' || cmd == 'v':
			if !relative {
				v -= y0
			}
			v = float64(v * (sy))
		case axis%2 == 0:
			if !relative {
				v -= x0
			}
			v = float64(v * (sx))
		default:
			if !relative {
				v -= y0
			}
			v = float64(v * (sy))
		}
		axis++
		out.WriteString(f2(v) + " ")
	}
	return strings.TrimSpace(out.String())
}

// pathTokens are a path's commands and numbers.
func pathTokens(d string) []string {
	var out []string
	var num strings.Builder
	flush := func() {
		if num.Len() > 0 {
			out = append(out, num.String())
			num.Reset()
		}
	}
	for i := 0; i < len(d) && len(out) < 1<<16; i++ {
		ch := d[i]
		switch {
		case ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z':
			if ch == 'e' || ch == 'E' {
				num.WriteByte(ch)
				continue
			}
			flush()
			out = append(out, string(ch))
		case ch == '-' && num.Len() > 0 && !strings.HasSuffix(num.String(), "e") && !strings.HasSuffix(num.String(), "E"):
			flush()
			num.WriteByte(ch)
		case ch == ',' || ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r':
			flush()
		default:
			num.WriteByte(ch)
		}
	}
	flush()
	return out
}

// enhancedPath is an enhanced geometry's path as an SVG path where it
// holds only moves, lines, curves and closes of plain numbers; "" for
// one of formulas or of the commands SVG has none of.
func enhancedPath(p string) string {
	var out strings.Builder
	for _, tok := range pathTokens(p) {
		switch tok {
		case "M", "L", "C", "Z":
			out.WriteString(tok)
		case "N", "F", "S":
		default:
			if _, err := strconv.ParseFloat(tok, 64); err != nil {
				return ""
			}
			out.WriteString(tok + " ")
		}
	}
	return out.String()
}
