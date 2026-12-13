package html

import (
	"strconv"
	"strings"
)

// xlsxMaxDrawings bounds the drawings a sheet places.
const xlsxMaxDrawings = 1 << 10

// xlsxGrid is where a sheet's columns and rows lie on its page, for
// placing what its drawings anchor to them: each column's width and
// whether it is hidden, the width of one past them, and each row's
// height by number.
type xlsxGrid struct {
	l      xlsxSheetLayout
	defCol int
	rowPx  func(row int) int
}

// x is how far right of the sheet's left edge column col (from zero)
// starts.
func (g xlsxGrid) x(col int) int {
	x := 0
	for i := range min(col, xlsxMaxCols) {
		x += g.colWidth(i)
	}
	return x
}

// colWidth is the width of column col, none for a hidden one or one past
// the widths the sheet gives.
func (g xlsxGrid) colWidth(col int) int {
	switch {
	case col < 0:
		return 0
	case col >= len(g.l.colPx):
		return g.defCol
	case g.l.colHidden[col]:
		return 0
	}
	return g.l.colPx[col]
}

// y is how far below the sheet's top edge row (from zero) starts.
func (g xlsxGrid) y(row int) int {
	y := 0
	for i := 1; i <= min(row, xlsxMaxRows); i++ {
		y += g.rowPx(i)
	}
	return y
}

// xlsxBox is where a drawing lies on a sheet's page, in pixels.
type xlsxBox struct{ x, y, w, h int }

// xlsxGridOf is where the cells of a sheet laid out as l, its rows in
// order, lie on its page: each column's width from l, and every row's
// height its own, a hidden one taking none.
func xlsxGridOf(l xlsxSheetLayout, rows []xlsxRow) xlsxGrid {
	px := make(map[int]int, len(rows))
	for _, r := range rows {
		switch {
		case r.hidden:
			px[r.at] = 0
		case r.px > 0:
			px[r.at] = r.px
		default:
			px[r.at] = l.rowPx
		}
	}
	return xlsxGrid{l: l, defCol: l.defColPx, rowPx: func(at int) int {
		if h, ok := px[at]; ok {
			return h
		}
		return l.rowPx
	}}
}

// anchorBox is where an anchor of a sheet's drawing puts what it holds:
// between two cells, from one cell at a size, or at a place and size.
func (g xlsxGrid) anchorBox(a *xnode) (xlsxBox, bool) {
	at := g.markerAt
	ext := func(n *xnode) (int, int) {
		cx, _ := strconv.ParseInt(n.at("cx"), 10, 64)
		cy, _ := strconv.ParseInt(n.at("cy"), 10, 64)
		return int(cx / emuPerPixel), int(cy / emuPerPixel)
	}
	var b xlsxBox
	switch a.name {
	case "twoCellAnchor":
		b = g.cellBox(a.child("from"), a.child("to"))
	case "oneCellAnchor":
		b.x, b.y = at(a.child("from"))
		b.w, b.h = ext(a.child("ext"))
	case "absoluteAnchor":
		x, _ := strconv.ParseInt(a.child("pos").at("x"), 10, 64)
		y, _ := strconv.ParseInt(a.child("pos").at("y"), 10, 64)
		b.x, b.y = int(x/emuPerPixel), int(y/emuPerPixel)
		b.w, b.h = ext(a.child("ext"))
	default:
		return b, false
	}
	return b, b.w > 0 && b.h > 0 && b.w < 1<<15 && b.h < 1<<15
}

// xlsxAnchor is an anchor of a sheet's drawing: the drawing part d it
// is in, the anchor, its markup compatibility choice made, and the
// anchor the choice falls back on, nil for none.
type xlsxAnchor struct {
	d           string
	a, fallback *xnode
}

// anchors are the anchors of the drawings of the sheet at part, at most
// xlsxMaxDrawings of them.
func (c *xlsx) anchors(part string) []xlsxAnchor {
	var out []xlsxAnchor
	for _, d := range c.o.targetsOfType(part, "/drawing") {
		root, err := c.o.part(d)
		if err != nil {
			continue
		}
		for _, a := range root.kids {
			if len(out) >= xlsxMaxDrawings {
				return out
			}
			out = append(out, xlsxAnchor{d: d, a: chosen(a), fallback: fallbackOf(a)})
		}
	}
	return out
}

// extent is how far right and down of the sheet's top left corner the
// anchors reach, in pixels, on the grid g.
func (g xlsxGrid) extent(anchors []xlsxAnchor) (right, bottom int) {
	for _, a := range anchors {
		if box, ok := g.anchorBox(a.a); ok {
			right, bottom = max(right, box.x+box.w), max(bottom, box.y+box.h)
		}
	}
	return right, bottom
}

// markerAt is where a cell marker (from, to: a column and row, from
// zero, and offsets into them in EMU) lies on the sheet's page.
func (g xlsxGrid) markerAt(n *xnode) (int, int) {
	col, _ := strconv.Atoi(strings.TrimSpace(n.child("col").content()))
	row, _ := strconv.Atoi(strings.TrimSpace(n.child("row").content()))
	dx, _ := strconv.ParseInt(strings.TrimSpace(n.child("colOff").content()), 10, 64)
	dy, _ := strconv.ParseInt(strings.TrimSpace(n.child("rowOff").content()), 10, 64)
	return g.x(max(col, 0)) + int(dx/emuPerPixel), g.y(max(row, 0)) + int(dy/emuPerPixel)
}

// cellBox is the box between two cell markers.
func (g xlsxGrid) cellBox(from, to *xnode) xlsxBox {
	x0, y0 := g.markerAt(from)
	x1, y1 := g.markerAt(to)
	return xlsxBox{x0, y0, x1 - x0, y1 - y0}
}

// writeDrawings places the drawings of the sheet at path, its anchors,
// over its table: its pictures, each a link where it carries one, its
// charts, shapes, diagrams and slicers (of the sheet's slicers by
// their names); an anchor that draws nothing, its fallback.
func (c *xlsx) writeDrawings(b *strings.Builder, path string, anchors []xlsxAnchor, g xlsxGrid, slicers map[string]xlsxSlicer) {
	for _, a := range anchors {
		if c.o.full(b.Len()) {
			return
		}
		box, ok := g.anchorBox(a.a)
		if ok && c.writeDrawing(b, a.d, path, a.a, box, slicers) || a.fallback == nil {
			continue
		}
		if box, ok := g.anchorBox(a.fallback); ok {
			c.writeDrawing(b, a.d, path, a.fallback, box, slicers)
		}
	}
}

// writeDrawing writes what anchor a of the drawing part d holds at box,
// a slicer from those of the sheet by their names, and reports whether
// it wrote anything.
func (c *xlsx) writeDrawing(b *strings.Builder, d, path string, a *xnode, box xlsxBox, slicers map[string]xlsxSlicer) bool {
	if frame := a.child("graphicFrame"); frame != nil {
		if sl := frame.child("graphic").child("graphicData").child("slicer"); sl != nil {
			s, ok := slicers[sl.at("name")]
			if ok {
				c.writePicture(b, "slicer", []byte(s.svg(c.theme, box)), s.caption, box)
			}
			return ok
		}
		if tree := c.o.diagramDrawing(d, findChild(frame, "relIds", 0)); tree != nil {
			return c.writeDiagram(b, d, tree, box)
		}
		return c.writeChart(b, d, frame, box)
	}
	if sp := a.child("sp"); sp != nil {
		return c.writeShape(b, d, sp, box)
	}
	if sp := a.child("cxnSp"); sp != nil {
		return c.writeShape(b, d, sp, box)
	}
	pic := a.child("pic")
	if pic == nil {
		return false
	}
	media := c.o.target(d, pic.child("blipFill").child("blip").rel("embed"))
	if media == "" || !c.o.has(media) {
		return false
	}
	props := pic.child("nvPicPr").child("cNvPr")
	img := `<img src="` + esc(media) + `" alt="` + esc(props.at("descr")) + `" style="width:` + strconv.Itoa(box.w) + "px;height:" + strconv.Itoa(box.h) + `px"/>`
	if href := c.drawingLink(d, path, props.child("hlinkClick")); href != "" {
		img = `<a href="` + esc(href) + `">` + img + "</a>"
	}
	b.WriteString(drawingDiv(box) + img + "</div>")
	return true
}

// drawingDiv opens the block a drawing lies in at box over the sheet.
func drawingDiv(box xlsxBox) string {
	return `<div class="drawing" style="left:` + strconv.Itoa(box.x) + "px;top:" + strconv.Itoa(box.y) + "px;width:" + strconv.Itoa(box.w) +
		"px;height:" + strconv.Itoa(box.h) + `px">`
}

// writePicture writes the SVG picture svg at box as a page beside the
// sheet's, named for its kind, its alternative text alt.
func (c *xlsx) writePicture(b *strings.Builder, kind string, svg []byte, alt string, box xlsxBox) {
	name := kind + strconv.Itoa(len(c.pages)) + ".svg"
	c.pages[name] = svg
	b.WriteString(drawingDiv(box) + `<img src="` + name + `" alt="` + esc(alt) + `" style="width:` + strconv.Itoa(box.w) + "px;height:" + strconv.Itoa(box.h) + `px"/></div>`)
}

// drawingLink is where a drawing's hlinkClick leads: out of the
// workbook through its relationship, or to a place in it ("#Sheet!A1");
// "" for none.
func (c *xlsx) drawingLink(d, path string, h *xnode) string {
	if h == nil {
		return ""
	}
	id := h.rel("id")
	if ext := c.o.external(d, id); ext != "" {
		if strings.HasPrefix(ext, "#") {
			return c.place(ext, path)
		}
		return ext
	}
	if t := c.o.target(d, id); strings.Contains(t, "#") {
		return c.place(t[strings.Index(t, "#"):], path)
	}
	return ""
}

// writeChart writes the chart, a DrawingML or a chartex one, a graphic
// frame of the drawing part d holds at box, drawn from the values its
// part caches; false for a
// frame that holds no chart the workbook has.
func (c *xlsx) writeChart(b *strings.Builder, d string, frame *xnode, box xlsxBox) bool {
	svg, ok := c.o.chartPart(d, frame.child("graphic").child("graphicData").child("chart"), c.theme, box.w, box.h)
	if !ok {
		return false
	}
	c.writePicture(b, "chart", svg, frame.child("nvGraphicFramePr").child("cNvPr").at("name"), box)
	return true
}

// fallbackOf is what a markup compatibility choice falls back on where
// its Choice draws nothing: its Fallback's content; nil for any other
// element, and for a choice with no Choice, which chosen gives the
// Fallback already.
func fallbackOf(n *xnode) *xnode {
	if n.name != "AlternateContent" || len(n.child("Choice").children()) == 0 {
		return nil
	}
	if k := n.child("Fallback").children(); len(k) > 0 {
		return k[0]
	}
	return nil
}

// chosen is what an element stands for: itself, or, for a markup
// compatibility choice, the content of its first Choice (lys reads every
// extension Office writes so: chartex, Office 2010 drawing), else of its
// Fallback.
func chosen(n *xnode) *xnode {
	if n.name != "AlternateContent" {
		return n
	}
	for _, branch := range []string{"Choice", "Fallback"} {
		if k := n.child(branch).children(); len(k) > 0 {
			return k[0]
		}
	}
	return n
}
