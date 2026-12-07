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
		switch {
		case i >= len(g.l.colPx):
			x += g.defCol
		case !g.l.colHidden[i]:
			x += g.l.colPx[i]
		}
	}
	return x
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

// anchorBox is where an anchor of a sheet's drawing puts what it holds:
// between two cells, from one cell at a size, or at a place and size.
func (g xlsxGrid) anchorBox(a *xnode) (xlsxBox, bool) {
	at := func(n *xnode) (int, int) {
		col, _ := strconv.Atoi(strings.TrimSpace(n.child("col").content()))
		row, _ := strconv.Atoi(strings.TrimSpace(n.child("row").content()))
		dx, _ := strconv.ParseInt(strings.TrimSpace(n.child("colOff").content()), 10, 64)
		dy, _ := strconv.ParseInt(strings.TrimSpace(n.child("rowOff").content()), 10, 64)
		return g.x(max(col, 0)) + int(dx/emuPerPixel), g.y(max(row, 0)) + int(dy/emuPerPixel)
	}
	ext := func(n *xnode) (int, int) {
		cx, _ := strconv.ParseInt(n.at("cx"), 10, 64)
		cy, _ := strconv.ParseInt(n.at("cy"), 10, 64)
		return int(cx / emuPerPixel), int(cy / emuPerPixel)
	}
	var b xlsxBox
	switch a.name {
	case "twoCellAnchor":
		x0, y0 := at(a.child("from"))
		x1, y1 := at(a.child("to"))
		b = xlsxBox{x0, y0, x1 - x0, y1 - y0}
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

// writeDrawings places the drawings of the sheet at part over its
// table: its pictures, each a link where it carries one.
func (c *xlsx) writeDrawings(b *strings.Builder, part, path string, g xlsxGrid) {
	placed := 0
	for _, d := range c.o.targetsOfType(part, "/drawing") {
		root, err := c.o.part(d)
		if err != nil {
			continue
		}
		for _, a := range root.kids {
			if placed >= xlsxMaxDrawings || c.o.full(b.Len()) {
				return
			}
			a = chosen(a)
			box, ok := g.anchorBox(a)
			if !ok {
				continue
			}
			if c.writeDrawing(b, d, path, a, box) {
				placed++
			}
		}
	}
}

// writeDrawing writes what anchor a of the drawing part d holds at box,
// and reports whether it wrote anything.
func (c *xlsx) writeDrawing(b *strings.Builder, d, path string, a *xnode, box xlsxBox) bool {
	if frame := a.child("graphicFrame"); frame != nil {
		return c.writeChart(b, d, frame, box)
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
	b.WriteString(`<div class="drawing" style="left:` + strconv.Itoa(box.x) + "px;top:" + strconv.Itoa(box.y) + "px;width:" + strconv.Itoa(box.w) +
		"px;height:" + strconv.Itoa(box.h) + `px">` + img + "</div>")
	return true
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
	part := c.o.target(d, frame.child("graphic").child("graphicData").child("chart").rel("id"))
	if part == "" {
		return false
	}
	root, err := c.o.part(part)
	if err != nil {
		return false
	}
	name := "chart" + strconv.Itoa(len(c.pages)) + ".svg"
	if root.child("chartData") != nil {
		c.pages[name] = []byte(chartexSVG(root, c.theme, box.w, box.h))
	} else {
		c.pages[name] = []byte(chartSVG(root, c.theme, box.w, box.h))
	}
	b.WriteString(`<div class="drawing" style="left:` + strconv.Itoa(box.x) + "px;top:" + strconv.Itoa(box.y) + "px;width:" + strconv.Itoa(box.w) +
		"px;height:" + strconv.Itoa(box.h) + `px"><img src="` + name + `" alt="` + esc(frame.child("nvGraphicFramePr").child("cNvPr").at("name")) +
		`" style="width:` + strconv.Itoa(box.w) + "px;height:" + strconv.Itoa(box.h) + `px"/></div>`)
	return true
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
