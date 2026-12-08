package html

import (
	"strconv"
	"strings"
)

// wordBorderStyles are the CSS styles of Word's border kinds; a kind not
// here draws solid.
var wordBorderStyles = map[string]string{
	"double": "double", "triple": "double", "dotted": "dotted", "dashed": "dashed", "dashSmallGap": "dashed",
	"dotDash": "dashed", "dotDotDash": "dashed", "inset": "inset", "outset": "outset",
}

// wordBorder is the CSS of a Word border element (w:top, w:insideH and
// the like): its width, kind and colour, black for auto; "none" for
// none or nil.
func wordBorder(b *xnode) string {
	w := wordBorderWidth(b)
	if w == 0 {
		return "none"
	}
	style, ok := wordBorderStyles[b.at("val")]
	if !ok {
		style = "solid"
	}
	col := ooxmlColor(b.at("color"))
	if col == "" {
		col = "#000000"
	}
	return px(w) + "px " + style + " " + col
}

// wordBorderWidth is how wide a Word border draws, in CSS pixels: its sz,
// in eighths of a point, at least a hairline, and room for a double
// line's two; 0 for none or nil.
func wordBorderWidth(b *xnode) float64 {
	v := b.at("val")
	if b == nil || v == "" || v == "nil" || v == "none" {
		return 0
	}
	n, err := strconv.ParseFloat(b.at("sz"), 64)
	if err != nil || n <= 0 {
		n = 4
	}
	w := max(round2(float64(float64(float64(n/8)*4)/3)), 1)
	if wordBorderStyles[v] == "double" {
		w = max(w, 3)
	}
	return w
}

// wordHighlights are the colours of Word's highlights.
var wordHighlights = map[string]string{
	"black": "#000000", "blue": "#0000ff", "cyan": "#00ffff", "green": "#00ff00", "magenta": "#ff00ff", "red": "#ff0000",
	"yellow": "#ffff00", "white": "#ffffff", "darkBlue": "#000080", "darkCyan": "#008080", "darkGreen": "#008000",
	"darkMagenta": "#800080", "darkRed": "#800000", "darkYellow": "#808000", "darkGray": "#808080", "lightGray": "#c0c0c0",
}

// shading is the background colour of a Word shading element: its fill,
// or its pattern colour for a solid pattern; "" for none.
func shading(s *xnode) string {
	if s == nil {
		return ""
	}
	if s.at("val") == "solid" {
		if col := ooxmlColor(s.at("color")); col != "" {
			return col
		}
	}
	return ooxmlColor(s.at("fill"))
}

// paragraphBorders is the CSS of a paragraph's borders (w:pBdr): each
// side's border, and its space from the text, in points, as padding.
func paragraphBorders(bdr *xnode) []string {
	if bdr == nil {
		return nil
	}
	var out []string
	for _, side := range [][2]string{{"top", "top"}, {"right", "right"}, {"bottom", "bottom"}, {"left", "left"}} {
		b := bdr.child(side[0])
		if b == nil {
			continue
		}
		out = append(out, "border-"+side[1]+":"+wordBorder(b))
		if n, err := strconv.ParseFloat(b.at("space"), 64); err == nil && n > 0 {
			out = append(out, "padding-"+side[1]+":"+px(round2(float64(float64(n*4)/3)))+"px")
		}
	}
	return out
}

// tableProp is a table property: the table's own (tblPr), else its
// style's or a style that is based on.
func (c *docx) tableProp(tblPr *xnode, name string) *xnode {
	if v := tblPr.child(name); v != nil {
		return v
	}
	style, _ := tblPr.val("tblStyle")
	for i := 0; style != "" && i < ooxmlMaxDepth; i++ {
		s, ok := c.styles[style]
		if !ok {
			break
		}
		if v := s.tblPr.child(name); v != nil {
			return v
		}
		style = s.base
	}
	return nil
}

// tableSide is a side of a table's borders or cell margins: the side
// named, or its logical name (start for left, end for right).
func tableSide(set *xnode, side string) *xnode {
	if v := set.child(side); v != nil {
		return v
	}
	switch side {
	case "left":
		return set.child("start")
	case "right":
		return set.child("end")
	}
	return nil
}

// wordCell is a cell of a table as laid on its grid: its element, the
// grid column it starts at, how many it spans, and how many rows it
// spans down, 0 for one a cell above it merges into.
type wordCell struct {
	tc        *xnode
	col, span int
	rows      int
}

// tableGrid places a table's cells on its grid, merging each cell that
// continues a vertical merge (w:vMerge) into the one above it.
func tableGrid(rows []*xnode) [][]wordCell {
	grid := make([][]wordCell, len(rows))
	open := map[int]*wordCell{}
	for r, tr := range rows {
		col := 0
		for _, tc := range tr.all("tc") {
			pr := tc.child("tcPr")
			span := 1
			if n, ok := pr.num("gridSpan"); ok && n > 1 && n <= 64 {
				span = int(n)
			}
			cell := wordCell{tc: tc, col: col, span: span, rows: 1}
			if m := pr.child("vMerge"); m != nil && m.at("val") != "restart" {
				if above := open[col]; above != nil {
					above.rows++
					cell.rows = 0
				}
			}
			grid[r] = append(grid[r], cell)
			col += span
		}
		for i := range grid[r] {
			cell := &grid[r][i]
			switch {
			case cell.rows > 0 && cell.tc.child("tcPr").child("vMerge") != nil:
				open[cell.col] = cell
			case cell.rows > 0:
				delete(open, cell.col)
			}
		}
	}
	return grid
}

// table writes a table as its properties and its style's lay it out:
// its borders, the inside ones between its cells, each cell's own over
// them; its cell margins, width, alignment and indent; its rows'
// heights; each cell's shading, width, alignment and spans across and,
// merged, down.
func (c *docx) table(n *xnode, depth int) {
	tblPr := n.child("tblPr")
	borders := c.tableProp(tblPr, "tblBorders")
	margins := c.tableProp(tblPr, "tblCellMar")
	var style []string
	for _, side := range []string{"top", "right", "bottom", "left"} {
		if b := tableSide(borders, side); b != nil {
			style = append(style, "border-"+side+":"+wordBorder(b))
		}
	}
	if w := tblPr.child("tblW"); w != nil {
		switch w.at("type") {
		case "dxa":
			if v := twips(w.at("w")); v > 0 {
				style = append(style, "width:"+px(float64(v))+"px")
			}
		case "pct":
			if v, err := strconv.ParseFloat(strings.TrimSuffix(w.at("w"), "%"), 64); err == nil && v > 0 {
				if !strings.HasSuffix(w.at("w"), "%") {
					v = float64(v / (50))
				}
				style = append(style, "width:"+px(round2(v))+"%")
			}
		}
	}
	switch v := c.tableProp(tblPr, "jc").at("val"); v {
	case "center":
		style = append(style, "margin-left:auto", "margin-right:auto")
	case "right", "end":
		style = append(style, "margin-left:auto")
	}
	if v, ok := indentAt(c.tableProp(tblPr, "tblInd"), "w"); ok && v != 0 {
		style = append(style, "margin-left:"+px(v)+"px")
	}
	c.body.WriteString("<table" + styleAttr(strings.Join(style, ";")) + ">")
	rows := n.all("tr")
	grid := tableGrid(rows)
	insideH, insideV := wordBorder(borders.child("insideH")), wordBorder(borders.child("insideV"))
	styleID, _ := tblPr.val("tblStyle")
	parts, look := c.tableParts(styleID), c.tableLook(tblPr)
	cols, band := 0, 1
	for _, row := range grid {
		if n := len(row); n > 0 {
			cols = max(cols, row[n-1].col+row[n-1].span)
		}
	}
	if n, ok := c.tableProp(tblPr, "tblStyleRowBandSize").num("val"); ok && n > 1 {
		band = int(n)
	}
	for r, tr := range rows {
		var trStyle string
		if h := tr.child("trPr").child("trHeight"); h != nil {
			if v := twips(h.at("val")); v > 0 {
				trStyle = "height:" + px(float64(v)) + "px"
			}
		}
		c.body.WriteString("<tr" + styleAttr(trStyle) + ">")
		for _, cell := range grid[r] {
			if c.o.full(c.body.Len()) {
				break
			}
			if cell.rows == 0 {
				continue
			}
			pr := cell.tc.child("tcPr")
			var cs []string
			for _, kind := range look.kinds(r, len(rows), cell.col, cell.span, cols, band) {
				if part := parts[kind]; part != nil {
					cs = append(cs, c.partRules(part)...)
				}
			}
			cs = append(cs, c.cellRules(pr, margins)...)
			if r > 0 {
				cs = append([]string{"border-top:" + insideH}, cs...)
			}
			if cell.col > 0 {
				cs = append([]string{"border-left:" + insideV}, cs...)
			}
			c.body.WriteString("<td")
			if cell.span > 1 {
				c.body.WriteString(` colspan="` + strconv.Itoa(cell.span) + `"`)
			}
			if cell.rows > 1 {
				c.body.WriteString(` rowspan="` + strconv.Itoa(cell.rows) + `"`)
			}
			c.body.WriteString(styleAttr(strings.Join(cs, ";")) + ">")
			c.block(cell.tc, depth+1)
			c.body.WriteString("</td>")
		}
		c.body.WriteString("</tr>")
	}
	c.body.WriteString("</table>")
}

// cellRules is the CSS of a cell's own properties: its margins, the
// table's where it has none, its borders, shading, width and vertical
// alignment.
func (c *docx) cellRules(pr, margins *xnode) []string {
	var out []string
	own := pr.child("tcMar")
	for _, side := range []string{"top", "right", "bottom", "left"} {
		m := tableSide(own, side)
		if m == nil {
			m = tableSide(margins, side)
		}
		if v, ok := indentAt(m, "w"); ok && m.at("type") != "pct" {
			out = append(out, "padding-"+side+":"+px(max(v, 0))+"px")
		}
	}
	borders := pr.child("tcBorders")
	for _, side := range []string{"top", "right", "bottom", "left"} {
		if b := tableSide(borders, side); b != nil {
			out = append(out, "border-"+side+":"+wordBorder(b))
		}
	}
	if v := shading(pr.child("shd")); v != "" {
		out = append(out, "background-color:"+v)
	}
	if w := pr.child("tcW"); w != nil && w.at("type") == "dxa" {
		if v := twips(w.at("w")); v > 0 {
			out = append(out, "width:"+px(float64(v))+"px")
		}
	}
	switch v, _ := pr.val("vAlign"); v {
	case "center":
		out = append(out, "vertical-align:middle")
	case "bottom":
		out = append(out, "vertical-align:bottom")
	}
	return out
}

// tableParts are a table style's conditional formatting by type, a
// style's own over that of the style it is based on; a style's own cell,
// paragraph and run properties are its wholeTable part, which its own
// wholeTable part, written after them, overrides.
func (c *docx) tableParts(style string) map[string]*xnode {
	var chain []docxStyle
	for i := 0; style != "" && i < ooxmlMaxDepth; i++ {
		s, ok := c.styles[style]
		if !ok {
			break
		}
		chain, style = append(chain, s), s.base
	}
	out := map[string]*xnode{}
	for i := len(chain) - 1; i >= 0; i-- {
		var whole []*xnode
		for _, k := range []*xnode{chain[i].tcPr, chain[i].pPr, chain[i].rPr} {
			if k != nil {
				whole = append(whole, k)
			}
		}
		if len(whole) > 0 {
			out["wholeTable"] = &xnode{name: "tblStylePr", kids: whole}
		}
		for _, p := range chain[i].parts {
			out[p.at("type")] = p
		}
	}
	return out
}

// partRules is the CSS a part of a table style gives a cell: its cell
// properties' shading and borders, and its paragraph and run
// properties, which the cell's paragraphs inherit.
func (c *docx) partRules(part *xnode) []string {
	var out []string
	tc := part.child("tcPr")
	if v := shading(tc.child("shd")); v != "" {
		out = append(out, "background-color:"+v)
	}
	borders := tc.child("tcBorders")
	for _, side := range []string{"top", "right", "bottom", "left"} {
		if b := tableSide(borders, side); b != nil {
			out = append(out, "border-"+side+":"+wordBorder(b))
		}
	}
	if v := c.rules(part.child("pPr"), part.child("rPr")); v != "" {
		out = append(out, v)
	}
	return out
}

// tableLook is which of its style's conditional formatting a table
// shows (w:tblLook): its first and last rows and columns, and banded
// rows and columns.
type tableLook struct {
	firstRow, lastRow, firstCol, lastCol, hBand, vBand bool
}

// tableLook reads a table's look: its attributes, or the bits of its
// legacy val; Word's default is the first row, the first column and
// banded rows.
func (c *docx) tableLook(tblPr *xnode) tableLook {
	l := tblPr.child("tblLook")
	if l == nil {
		return tableLook{firstRow: true, firstCol: true, hBand: true}
	}
	bits, err := strconv.ParseUint(l.at("val"), 16, 16)
	on := func(name string, bit uint64, invert bool) bool {
		if v := l.at(name); v != "" {
			return attrOn(v)
		}
		return err == nil && (bits&bit != 0) != invert
	}
	return tableLook{
		firstRow: on("firstRow", 0x20, false), lastRow: on("lastRow", 0x40, false),
		firstCol: on("firstColumn", 0x80, false), lastCol: on("lastColumn", 0x100, false),
		hBand: !on("noHBand", 0x200, false), vBand: !on("noVBand", 0x400, false),
	}
}

// kinds are the parts of a table style a cell takes, the least binding
// first: the whole table, its column band, its row band, its first or
// last column, its first or last row, its corner.
func (l tableLook) kinds(row, rows, col, span, cols, band int) []string {
	out := []string{"wholeTable"}
	first, last := l.firstRow && row == 0, l.lastRow && row == rows-1
	left, right := l.firstCol && col == 0, l.lastCol && col+span == cols
	if l.vBand && !left && !right {
		at := col
		if l.firstCol {
			at--
		}
		out = append(out, [2]string{"band1Vert", "band2Vert"}[at%2])
	}
	if l.hBand && !first && !last {
		at := row
		if l.firstRow {
			at--
		}
		out = append(out, [2]string{"band1Horz", "band2Horz"}[at/band%2])
	}
	if left {
		out = append(out, "firstCol")
	}
	if right {
		out = append(out, "lastCol")
	}
	if first {
		out = append(out, "firstRow")
	}
	if last {
		out = append(out, "lastRow")
	}
	switch {
	case first && left:
		out = append(out, "nwCell")
	case first && right:
		out = append(out, "neCell")
	case last && left:
		out = append(out, "swCell")
	case last && right:
		out = append(out, "seCell")
	}
	return out
}
