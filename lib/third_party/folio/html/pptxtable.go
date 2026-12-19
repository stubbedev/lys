package html

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// pptxBaseTableStylesXML are PowerPoint's fifteen base built-in table
// styles ([MS-OE376] Part 4 §5.1.6.10), which a presentation names by id
// without defining them.
//
//go:embed pptxtablestyles.xml
var pptxBaseTableStylesXML []byte

// pptxBaseTableStyles are the base built-in table styles by id.
var pptxBaseTableStyles = sync.OnceValue(func() map[string]*xnode {
	root, err := parseXML(pptxBaseTableStylesXML)
	if err != nil {
		panic(fmt.Errorf("parse the built-in slide table styles: %w", err))
	}
	out := map[string]*xnode{}
	for _, s := range root.all("tblStyle") {
		out[s.at("styleId")] = s
	}
	return out
})

// The base built-in table styles the others derive from.
const (
	pptxThemedStyle1Accent1 = "{3C2FFA5D-87B4-456A-9821-1D502468CF0F}"
	pptxThemedStyle2Accent1 = "{D113A9D2-9D6B-4929-AA2D-F23B5EE8CBE7}"
	pptxLightStyle1         = "{9D7B26C5-4107-4FEC-AEDC-1716B250A1EF}"
	pptxLightStyle2         = "{7E9639D4-E3E2-4D34-9284-5A2195B3D0D7}"
	pptxLightStyle3         = "{616DA210-FB5B-4158-B5E0-FEB733F419BA}"
	pptxMediumStyle1        = "{793D81CF-94F2-401A-BA57-92F5A7B2D0C5}"
	pptxMediumStyle2        = "{073A0DAA-6AF3-43AB-8588-CEC1D06C72B9}"
	pptxMediumStyle3Accent1 = "{6E25E649-3F16-4E02-A733-19D2CDBF48F0}"
	pptxMediumStyle4        = "{D7AC3CCA-C797-4891-BE02-D94E43425B78}"
	pptxDarkStyle1Accent1   = "{125E5076-3810-47DD-B79F-674D7AD40C01}"
	pptxDarkStyle2          = "{5202B0CA-FC54-4496-8BCA-5EF66A818D29}"
)

// pptxDerivedTableStyles are the built-in table styles PowerPoint draws
// from a base one in other colours, by id ([MS-OE376] Part 4 §5.1.6.10).
var pptxDerivedTableStyles = map[string]pptxDerivedTableStyle{
	"{284E427A-3D55-4303-BF80-6455036E1DE7}": {pptxThemedStyle1Accent1, swapColors("accent1", "accent2")},
	"{69C7853C-536D-4A76-A0AE-DD22124D55A5}": {pptxThemedStyle1Accent1, swapColors("accent1", "accent3")},
	"{775DCB02-9BB8-47FD-8907-85C794F793BA}": {pptxThemedStyle1Accent1, swapColors("accent1", "accent4")},
	"{35758FB7-9AC5-4552-8A53-C91805E547FA}": {pptxThemedStyle1Accent1, swapColors("accent1", "accent5")},
	"{08FB837D-C827-4EFA-A057-4D05807E0F7C}": {pptxThemedStyle1Accent1, swapColors("accent1", "accent6")},
	"{18603FDC-E32A-4AB5-989C-0864C3EAD2B8}": {pptxThemedStyle2Accent1, swapColors("accent1", "accent2")},
	"{306799F8-075E-4A3A-A7F6-7FBC6576F1A4}": {pptxThemedStyle2Accent1, swapColors("accent1", "accent3")},
	"{E269D01E-BC32-4049-B463-5C60D7B0CCD2}": {pptxThemedStyle2Accent1, swapColors("accent1", "accent4")},
	"{327F97BB-C833-4FB7-BDE5-3F7075034690}": {pptxThemedStyle2Accent1, swapColors("accent1", "accent5")},
	"{638B1855-1B75-4FBE-930C-398BA8C253C6}": {pptxThemedStyle2Accent1, swapColors("accent1", "accent6")},
	"{3B4B98B0-60AC-42C2-AFA5-B58CD77FA1E5}": {pptxLightStyle1, swapColors("tx1", "accent1")},
	"{0E3FDE45-AF77-4B5C-9715-49D594BDF05E}": {pptxLightStyle1, swapColors("tx1", "accent2")},
	"{C083E6E3-FA7D-4D7B-A595-EF9225AFEA82}": {pptxLightStyle1, swapColors("tx1", "accent3")},
	"{D27102A9-8310-4765-A935-A1911B00CA55}": {pptxLightStyle1, swapColors("tx1", "accent4")},
	"{5FD0F851-EC5A-4D38-B0AD-8093EC10F338}": {pptxLightStyle1, swapColors("tx1", "accent5")},
	"{68D230F3-CF80-4859-8CE7-A43EE81993B5}": {pptxLightStyle1, swapColors("tx1", "accent6")},
	"{69012ECD-51FC-41F1-AA8D-1B2483CD663E}": {pptxLightStyle2, swapColors("tx1", "accent1")},
	"{72833802-FEF1-4C79-8D5D-14CF1EAF98D9}": {pptxLightStyle2, swapColors("tx1", "accent2")},
	"{F2DE63D5-997A-4646-A377-4702673A728D}": {pptxLightStyle2, swapColors("tx1", "accent3")},
	"{17292A2E-F333-43FB-9621-5CBBE7FDCDCB}": {pptxLightStyle2, swapColors("tx1", "accent4")},
	"{5A111915-BE36-4E01-A7E5-04B1672EAD32}": {pptxLightStyle2, swapColors("tx1", "accent5")},
	"{912C8C85-51F0-491E-9774-3900AFEF0FD7}": {pptxLightStyle2, swapColors("tx1", "accent6")},
	"{BC89EF96-8CEA-46FF-86C4-4CE0E7609802}": {pptxLightStyle3, swapColors("tx1", "accent1")},
	"{5DA37D80-6434-44D0-A028-1B22A696006F}": {pptxLightStyle3, swapColors("tx1", "accent2")},
	"{8799B23B-EC83-4686-B30A-512413B5E67A}": {pptxLightStyle3, swapColors("tx1", "accent3")},
	"{ED083AE6-46FA-4A59-8FB0-9F97EB10719F}": {pptxLightStyle3, swapColors("tx1", "accent4")},
	"{BDBED569-4797-4DF1-A0F4-6AAB3CD982D8}": {pptxLightStyle3, swapColors("tx1", "accent5")},
	"{E8B1032C-EA38-4F05-BA0D-38AFFFC7BED3}": {pptxLightStyle3, swapColors("tx1", "accent6")},
	"{B301B821-A1FF-4177-AEE7-76D212191A09}": {pptxMediumStyle1, swapColors("dk1", "accent1")},
	"{9DCAF9ED-07DC-4A11-8D7F-57B35C25682E}": {pptxMediumStyle1, swapColors("dk1", "accent2")},
	"{1FECB4D8-DB02-4DC6-A0A2-4F2EBAE1DC90}": {pptxMediumStyle1, swapColors("dk1", "accent3")},
	"{1E171933-4619-4E11-9A3F-F7608DF75F80}": {pptxMediumStyle1, swapColors("dk1", "accent4")},
	"{FABFCF23-3B69-468F-B69F-88F6DE6A72F2}": {pptxMediumStyle1, swapColors("dk1", "accent5")},
	"{10A1B5D5-9B99-4C35-A422-299274C87663}": {pptxMediumStyle1, swapColors("dk1", "accent6")},
	"{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}": {pptxMediumStyle2, swapColors("dk1", "accent1")},
	"{21E4AEA4-8DFA-4A89-87EB-49C32662AFE0}": {pptxMediumStyle2, swapColors("dk1", "accent2")},
	"{F5AB1C69-6EDB-4FF4-983F-18BD219EF322}": {pptxMediumStyle2, swapColors("dk1", "accent3")},
	"{00A15C55-8517-42AA-B614-E9B94910E393}": {pptxMediumStyle2, swapColors("dk1", "accent4")},
	"{7DF18680-E054-41AD-8BC1-D1AEF772440D}": {pptxMediumStyle2, swapColors("dk1", "accent5")},
	"{93296810-A885-4BE3-A3E7-6D5BEEA58F35}": {pptxMediumStyle2, swapColors("dk1", "accent6")},
	"{85BE263C-DBD7-4A20-BB59-AAB30ACAA65A}": {pptxMediumStyle3Accent1, swapColors("accent1", "accent2")},
	"{EB344D84-9AFB-497E-A393-DC336BA19D2E}": {pptxMediumStyle3Accent1, swapColors("accent1", "accent3")},
	"{EB9631B5-78F2-41C9-869B-9F39066F8104}": {pptxMediumStyle3Accent1, swapColors("accent1", "accent4")},
	"{74C1A8A3-306A-4EB7-A6B1-4F7E0EB9C5D6}": {pptxMediumStyle3Accent1, swapColors("accent1", "accent5")},
	"{2A488322-F2BA-4B5B-9748-0D474271808F}": {pptxMediumStyle3Accent1, swapColors("accent1", "accent6")},
	"{69CF1AB2-1976-4502-BF36-3FF5EA218861}": {pptxMediumStyle4, swapColors("dk1", "accent1")},
	"{8A107856-5554-42FB-B03E-39F5DBC370BA}": {pptxMediumStyle4, swapColors("dk1", "accent2")},
	"{0505E3EF-67EA-436B-97B2-0124C06EBD24}": {pptxMediumStyle4, swapColors("dk1", "accent3")},
	"{C4B1156A-380E-4F78-BDF5-A606A8083BF9}": {pptxMediumStyle4, swapColors("dk1", "accent4")},
	"{22838BEF-8BB2-4498-84A7-C5851F593DF1}": {pptxMediumStyle4, swapColors("dk1", "accent5")},
	"{16D9F66E-5EB9-4882-86FB-DCBF35E3C3E4}": {pptxMediumStyle4, swapColors("dk1", "accent6")},
	"{37CE84F3-28C3-443E-9E96-99CF82512B78}": {pptxDarkStyle1Accent1, swapColors("accent1", "accent2")},
	"{D03447BB-5D67-496B-8E87-E561075AD55C}": {pptxDarkStyle1Accent1, swapColors("accent1", "accent3")},
	"{E929F9F4-4A8F-4326-A1B4-22849713DDAB}": {pptxDarkStyle1Accent1, swapColors("accent1", "accent4")},
	"{8FD4443E-F989-4FC4-A0C8-D5A2AF1F390B}": {pptxDarkStyle1Accent1, swapColors("accent1", "accent5")},
	"{AF606853-7671-496A-8E4F-DF71F8EC918B}": {pptxDarkStyle1Accent1, swapColors("accent1", "accent6")},
	"{0660B408-B3CF-4A94-85FC-2B1E0A45F4A2}": {pptxDarkStyle2, darkStyle2Colors("accent1", "accent2")},
	"{91EBBBCC-DAD2-459C-BE2E-F6DE35CF9A28}": {pptxDarkStyle2, darkStyle2Colors("accent3", "accent4")},
	"{46F890A9-2807-4EBB-B81D-B2AA78EC7F39}": {pptxDarkStyle2, darkStyle2Colors("accent5", "accent6")},
}

// pptxDerivedTableStyle is a built-in table style drawn from the base
// style base, its cell styles recoloured.
type pptxDerivedTableStyle struct {
	base    string
	recolor pptxRecolor
}

// pptxRecolor is the scheme colour a table style swaps in its part's
// cell style (tcStyle) at element, its fill or the border of a side.
type pptxRecolor func(part, element string) schemeSwap

// keepColors swaps no colour.
func keepColors(string, string) schemeSwap { return schemeSwap{} }

// swapColors swaps scheme colour from for to throughout.
func swapColors(from, to string) pptxRecolor {
	return func(string, string) schemeSwap { return schemeSwap{from: from, to: to} }
}

// darkStyle2Colors swaps dk1 for header in the header row and for body
// elsewhere, but for the line over the total row, which stays dk1.
func darkStyle2Colors(body, header string) pptxRecolor {
	return func(part, element string) schemeSwap {
		switch {
		case part == "firstRow":
			return schemeSwap{from: "dk1", to: header}
		case part == "lastRow" && element == "top":
			return schemeSwap{}
		}
		return schemeSwap{from: "dk1", to: body}
	}
}

// pptxTableStyle is a table style (a:tblStyle) and how it recolours its
// cell styles.
type pptxTableStyle struct {
	n       *xnode
	recolor pptxRecolor
}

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
// cells, in the slide's theme; false for one neither the presentation
// nor PowerPoint's built-in styles define.
func (c *pptx) tableStyleOf(tblPr *xnode) (tableStyleParts, bool) {
	id := strings.TrimSpace(tblPr.child("tableStyleId").content())
	if id == "" {
		id = c.defaultTable
	}
	s, ok := c.tableStyle(id)
	if !ok {
		return nil, false
	}
	out := tableStyleParts{}
	for _, part := range s.n.children() {
		kind, ok := pptxTableParts[part.name]
		if ok {
			out[kind] = tableStyleElement{dxf: c.tablePart(part, s.recolor), size: 1}
		}
	}
	return out, true
}

// tableStyle is the table style of id: the presentation's own, else
// PowerPoint's built-in one; false for neither.
func (c *pptx) tableStyle(id string) (pptxTableStyle, bool) {
	if s, ok := c.tableStyles[id]; ok {
		return pptxTableStyle{n: s, recolor: keepColors}, true
	}
	if s, ok := pptxBaseTableStyles()[id]; ok {
		return pptxTableStyle{n: s, recolor: keepColors}, true
	}
	d, ok := pptxDerivedTableStyles[id]
	if !ok {
		return pptxTableStyle{}, false
	}
	return pptxTableStyle{n: pptxBaseTableStyles()[d.base], recolor: d.recolor}, true
}

// tablePart is what a part of a table style sets: its text's weight,
// slant and colour (tcTxStyle), its fill and its borders (tcStyle), the
// latter in the colours recolor swaps.
func (c *pptx) tablePart(part *xnode, recolor pptxRecolor) xlsxDXF {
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
	d.fill = c.th.swapped(recolor(part.name, "fill")).tableFill(st.child("fill"), st.child("fillRef"))
	for _, side := range st.child("tcBdr").children() {
		if at, ok := pptxTableSides[side.name]; ok {
			d.border[at] = c.th.swapped(recolor(part.name, side.name)).tableBorder(side.child("ln"), side.child("lnRef"))
		}
	}
	return d
}

// tableFill is the CSS colour a table style's fill (its solid fill, at
// its opacity), else its fill reference (fillRef, in its colour),
// paints, "" for none.
func (t ooxmlTheme) tableFill(fill, ref *xnode) string {
	if col, alpha := t.drawingColor(fill.child("solidFill")); col != "" {
		if alpha < 1 {
			return rgbaCSS(col, alpha)
		}
		return col
	}
	if fill == nil && ref != nil && ref.at("idx") != "0" {
		col, _ := t.drawingColor(ref)
		return col
	}
	return ""
}

// pptxCompoundBorders are the CSS border styles of DrawingML's compound
// lines (cmpd) of more than one stroke; any other draws solid.
var pptxCompoundBorders = map[string]string{"dbl": "double", "thickThin": "double", "thinThick": "double", "tri": "double"}

// tableBorder is the CSS border a table line (ln) or line reference
// (lnRef, the theme's line in its colour) draws, "none" for no line, ""
// for neither.
func (t ooxmlTheme) tableBorder(ln, ref *xnode) string {
	var line *xnode
	col := ""
	switch {
	case ln != nil:
		if ln.child("noFill") != nil {
			return "none"
		}
		line = ln
		col, _ = t.drawingColor(ln.child("solidFill"))
	case ref != nil:
		idx, err := strconv.Atoi(ref.at("idx"))
		if err != nil || idx < 1 || idx > len(t.lines) {
			return ""
		}
		line = t.lines[idx-1]
		col, _ = t.drawingColor(ref)
	default:
		return ""
	}
	if col == "" {
		return ""
	}
	width := 1.0
	if v, ok := chartNumber(line.at("w")); ok && v >= 0 && v < 20*emuPerPixel {
		width = v / emuPerPixel
	}
	style, ok := pptxCompoundBorders[line.at("cmpd")]
	if !ok {
		style = "solid"
	}
	return px(round2(width)) + "px " + style + " " + col
}

// table writes a table (a:tbl) of the slide at part at frame f: its
// columns as wide as its grid says, its rows as high as they ask, each
// cell dressed by the table's style as its properties show its parts
// (first and last rows and columns, banded rows and columns), then by
// its own fill and borders, its text laid out in it; a table of a style
// neither the presentation nor PowerPoint defines draws a grid.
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
			if v := c.th.tableBorder(side, nil); v != "" {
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
