package html

import (
	"strconv"
	"strings"
)

// pptxTableParts are the parts of a DrawingML table style by the
// elements of a table style they stand for, which dress a table alike.
var pptxTableParts = map[string]string{
	"wholeTbl": "wholeTable", "band1H": "firstRowStripe", "band2H": "secondRowStripe", "band1V": "firstColumnStripe", "band2V": "secondColumnStripe",
	"firstCol": "firstColumn", "lastCol": "lastColumn", "firstRow": "headerRow", "lastRow": "totalRow",
	"nwCell": "firstHeaderCell", "neCell": "lastHeaderCell", "swCell": "firstTotalCell", "seCell": "lastTotalCell",
}

// pptxTableSides are the borders of a table style part (tcBdr) and of a
// cell (tcPr) by the sides they set.
var pptxTableSides = map[string]xlsxSide{
	"left": sideLeft, "right": sideRight, "top": sideTop, "bottom": sideBottom, "insideH": sideHorizontal, "insideV": sideVertical,
	"lnL": sideLeft, "lnR": sideRight, "lnT": sideTop, "lnB": sideBottom,
}

// readTableStyles reads the presentation's table styles (its
// tableStyles part's tblStyleLst) by id, and the id of its default.
func (c *pptx) readTableStyles() {
	c.tableStyles = map[string]*xnode{}
	parts := c.o.targetsOfType("ppt/presentation.xml", "/tableStyles")
	if len(parts) == 0 {
		return
	}
	root, err := c.o.part(parts[0])
	if err != nil {
		return
	}
	c.defaultTable = root.at("def")
	for _, s := range root.all("tblStyle") {
		c.tableStyles[s.at("styleId")] = s
	}
}

// tableStyleOf is the table style a table of properties tblPr names
// (tableStyleId), or the presentation's default, as its parts dress
// cells, in the slide's theme; false for one the presentation does not
// define, a built-in style among them.
func (c *pptx) tableStyleOf(tblPr *xnode) (tableStyleParts, bool) {
	id := strings.TrimSpace(tblPr.child("tableStyleId").content())
	if id == "" {
		id = c.defaultTable
	}
	s, ok := c.tableStyles[id]
	if !ok {
		return nil, false
	}
	out := tableStyleParts{}
	for _, part := range s.children() {
		kind, ok := pptxTableParts[part.name]
		if ok {
			out[kind] = tableStyleElement{dxf: c.tablePart(part), size: 1}
		}
	}
	return out, true
}

// tablePart is what a part of a table style sets: its text's weight,
// slant and colour (tcTxStyle), its fill and its borders (tcStyle).
func (c *pptx) tablePart(part *xnode) xlsxDXF {
	var d xlsxDXF
	tx := part.child("tcTxStyle")
	var font []string
	switch tx.at("b") {
	case "on":
		font = append(font, "font-weight:bold")
	case "off":
		font = append(font, "font-weight:normal")
	}
	if tx.at("i") == "on" {
		font = append(font, "font-style:italic")
	}
	col, _ := c.th.drawingColor(tx)
	if col == "" {
		col, _ = c.th.drawingColor(tx.child("fontRef"))
	}
	if col != "" {
		font = append(font, "color:"+col)
	}
	d.font = strings.Join(font, ";")
	st := part.child("tcStyle")
	d.fill = c.tableFill(st.child("fill"), st.child("fillRef"))
	for _, side := range st.child("tcBdr").children() {
		if at, ok := pptxTableSides[side.name]; ok {
			d.border[at] = c.tableBorder(side.child("ln"), side.child("lnRef"))
		}
	}
	return d
}

// tableFill is the colour a table style's fill (its solid fill), else
// its fill reference (fillRef, in its colour), paints, "" for none.
func (c *pptx) tableFill(fill, ref *xnode) string {
	if col, _ := c.th.drawingColor(fill.child("solidFill")); col != "" {
		return col
	}
	if fill == nil && ref != nil && ref.at("idx") != "0" {
		col, _ := c.th.drawingColor(ref)
		return col
	}
	return ""
}

// tableBorder is the CSS border a table line (ln) or line reference
// (lnRef, the theme's line in its colour) draws, "none" for no line, ""
// for neither.
func (c *pptx) tableBorder(ln, ref *xnode) string {
	width, col := 1.0, ""
	switch {
	case ln != nil:
		if ln.child("noFill") != nil {
			return "none"
		}
		col, _ = c.th.drawingColor(ln.child("solidFill"))
		if v, ok := chartNumber(ln.at("w")); ok && v >= 0 && v < 20*emuPerPixel {
			width = v / emuPerPixel
		}
	case ref != nil:
		idx, err := strconv.Atoi(ref.at("idx"))
		if err != nil || idx < 1 || idx > len(c.th.lines) {
			return ""
		}
		col, _ = c.th.drawingColor(ref)
		if v, ok := chartNumber(c.th.lines[idx-1].at("w")); ok && v >= 0 && v < 20*emuPerPixel {
			width = v / emuPerPixel
		}
	default:
		return ""
	}
	if col == "" {
		return ""
	}
	return px(round2(width)) + "px solid " + col
}

// table writes a table (a:tbl) of the slide at part at frame f: its
// columns as wide as its grid says, its rows as high as they ask, each
// cell dressed by the table's style as its properties show its parts
// (first and last rows and columns, banded rows and columns), then by
// its own fill and borders, its text laid out in it; a table of a style
// the presentation does not define draws a grid.
func (c *pptx) table(b *strings.Builder, part string, tbl *xnode, f pptxFrame) {
	pr := tbl.child("tblPr")
	rows := tbl.all("tr")
	cols := tbl.child("tblGrid").all("gridCol")
	style, styled := c.tableStyleOf(pr)
	t := styledTable{area: xlsxArea{x0: 0, y0: 1, x1: max(len(cols), 1) - 1, y1: max(len(rows), 1)}, style: style,
		rowStripes: attrOn(pr.at("bandRow")), colStripes: attrOn(pr.at("bandCol")), first: attrOn(pr.at("firstCol")), last: attrOn(pr.at("lastCol"))}
	if attrOn(pr.at("firstRow")) {
		t.header = 1
	}
	if attrOn(pr.at("lastRow")) {
		t.totals = 1
	}
	b.WriteString(`<div class="shape" style="left:` + px(f.x) + "px;top:" + px(f.y) + "px;width:" + px(f.w) + `px"><table style="border-collapse:collapse;width:100%">`)
	if len(cols) > 0 {
		b.WriteString("<colgroup>")
		for _, col := range cols {
			b.WriteString(`<col style="width:` + px(round2(emu(col.at("w")))) + `px"/>`)
		}
		b.WriteString("</colgroup>")
	}
	for y, tr := range rows {
		b.WriteString(`<tr style="height:` + px(round2(emu(tr.at("h")))) + `px">`)
		for x, tc := range tr.all("tc") {
			if attrOn(tc.at("hMerge")) || attrOn(tc.at("vMerge")) {
				continue
			}
			c.tableCell(b, part, tc, t, styled, x, y+1)
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</table></div>")
}

// tableCell writes cell tc at column x and row y of table t, dressed by
// its style where styled, else in a grid; its text takes no slide text
// style, so that the table style's colours show.
func (c *pptx) tableCell(b *strings.Builder, part string, tc *xnode, t styledTable, styled bool, x, y int) {
	pr := tc.child("tcPr")
	inset := func(name string, def float64) string {
		if v, ok := chartNumber(pr.at(name)); ok && v >= 0 {
			return px(round2(v / emuPerPixel))
		}
		return px(round2(def / emuPerPixel))
	}
	css := []string{"padding:" + inset("marT", 45720) + "px " + inset("marR", 91440) + "px " + inset("marB", 45720) + "px " + inset("marL", 91440) + "px"}
	var dress tableCellDress
	if styled {
		dress = t.dress(x, y)
	} else {
		css = append(css, "border:1px solid #999")
	}
	for _, side := range pr.children() {
		if at, ok := pptxTableSides[side.name]; ok && at < xlsxSides && at <= sideBottom {
			if v := c.tableBorder(side, nil); v != "" {
				dress.border[at] = v
			}
		}
	}
	if col, _ := c.th.drawingColor(pr.child("solidFill")); col != "" {
		dress.fill = col
	} else if pr.child("noFill") != nil {
		dress.fill = ""
	}
	if dress.fill != "" {
		css = append(css, "background-color:"+dress.fill)
	}
	css = append(css, dress.borderCSS(), dress.font)
	switch pr.at("anchor") {
	case "ctr":
		css = append(css, "vertical-align:middle")
	case "b":
		css = append(css, "vertical-align:bottom")
	default:
		css = append(css, "vertical-align:top")
	}
	b.WriteString("<td")
	if n, err := strconv.Atoi(tc.at("gridSpan")); err == nil && n > 1 {
		b.WriteString(` colspan="` + strconv.Itoa(n) + `"`)
	}
	if n, err := strconv.Atoi(tc.at("rowSpan")); err == nil && n > 1 {
		b.WriteString(` rowspan="` + strconv.Itoa(n) + `"`)
	}
	b.WriteString(` style="` + esc(joinCSS(css...)) + `">`)
	if body := tc.child("txBody"); body != nil {
		t := c.newText(part, pptxCascade{}.with(body))
		for _, p := range body.all("p") {
			t.para(b, p)
		}
	}
	b.WriteString("</td>")
}
