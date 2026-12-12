package html

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// odsMaxRepeat bounds the rows or columns a repeated one of a sheet is
// written out as: the trailing empty ones a spreadsheet application
// repeats to its grid's end draw nothing. odsMaxCells bounds the cells
// a sheet's repeated rows and columns come to in all.
const (
	odsMaxRepeat = 1 << 10
	odsMaxCells  = 1 << 20
)

// odsNumeric are the value types a cell right-aligns, as a number.
var odsNumeric = map[string]bool{"float": true, "percentage": true, "currency": true, "date": true, "time": true, "boolean": true}

// openODS reads an OpenDocument spreadsheet from its package.
func openODS(o *ooxml) (*Document, error) {
	styles, content, meta, err := odfParts(o)
	if err != nil {
		return nil, err
	}
	return readODS(o, styles, content, meta)
}

// ods is an OpenDocument spreadsheet being made the SpreadsheetML parts
// the workbook reader lays out: its styles, the cell formats its cells'
// styles become by name and by whether they right-align, and the fonts,
// fills and borders those take.
type ods struct {
	*odfStyles
	o                                  *ooxml
	xfs                                map[string]int
	fontXML, fillXML, borderXML, xfXML []string
	// media are the pictures the sheets' drawings show, by the file of
	// the package each is, for the pictures a file holds to be kept once.
	media map[string]string
}

// odsFrame is a frame a sheet places: one its shapes place at its place
// on the sheet (row -1), or one a cell holds, placed from the cell's
// corner.
type odsFrame struct {
	f        *xnode
	row, col int
}

// readODS reads an OpenDocument spreadsheet from its styles, content and
// meta elements: each table a worksheet of its cells' shown text, in
// their cell styles, with its columns' widths, rows' heights, hidden
// rows, columns and sheets, merged cells, links, and the pictures and
// charts its frames show.
func readODS(o *ooxml, styles, content, meta *xnode) (*Document, error) {
	sheet := content.child("body").child("spreadsheet")
	if sheet == nil {
		return nil, fmt.Errorf("%w: the document has no spreadsheet body", ErrInvalid)
	}
	c := &ods{odfStyles: readODFStyles(styles, content), o: o, xfs: map[string]int{}, media: map[string]string{}}
	c.xf("", false)
	if o.mem == nil {
		o.mem = map[string][]byte{}
	}
	var sheets, rels strings.Builder
	for i, t := range sheet.all("table") {
		if i >= xlsxMaxSheet {
			break
		}
		n := strconv.Itoa(i + 1)
		part, links := c.worksheet(t, n)
		o.mem["xl/worksheets/odsheet"+n+".xml"] = []byte(part)
		if links != "" {
			o.mem["xl/worksheets/_rels/odsheet"+n+".xml.rels"] = []byte(links)
		}
		state := "visible"
		if c.styleOf("table", t.at("style-name"), func(s *odfStyle) string {
			for _, p := range s.props {
				if v := p.at("display"); v != "" {
					return v
				}
			}
			return ""
		}) == "false" {
			state = "hidden"
		}
		sheets.WriteString(`<sheet name="` + xmlAttr(t.at("name")) + `" state="` + state + `" r:id="s` + n + `"/>`)
		rels.WriteString(`<Relationship Id="s` + n + `" Target="worksheets/odsheet` + n + `.xml"/>`)
	}
	o.mem["xl/workbook.xml"] = []byte(`<workbook xmlns:r="` + relNS + `"><sheets>` + sheets.String() + "</sheets></workbook>")
	o.mem["xl/_rels/workbook.xml.rels"] = []byte("<Relationships>" + rels.String() + "</Relationships>")
	o.mem["xl/styles.xml"] = []byte("<styleSheet><fonts>" + strings.Join(c.fontXML, "") + "</fonts><fills>" + strings.Join(c.fillXML, "") +
		"</fills><borders>" + strings.Join(c.borderXML, "") + "</borders><cellXfs>" + strings.Join(c.xfXML, "") + "</cellXfs></styleSheet>")
	d, err := openXLSX(o)
	if err != nil {
		return nil, err
	}
	d.kind, d.meta = KindODS, odfMeta(meta.child("meta"))
	return d, nil
}

// repeat is how many times a row or column repeats, at most limit.
func repeat(n *xnode, attr string, limit int) int {
	v, _ := strconv.Atoi(n.at(attr))
	return min(max(v, 1), limit)
}

// worksheet is the n'th table's worksheet part and the relationships
// its links leave the workbook by and its drawing is found by.
func (c *ods) worksheet(t *xnode, n string) (string, string) {
	g := newGridSheet(xlsxMaxRows, xlsxMaxCols)
	var rels strings.Builder
	col := 0
	var defaults []string
	for _, k := range t.kids {
		if k.name != "table-column" && k.name != "table-columns" && k.name != "table-header-columns" {
			continue
		}
		cols := []*xnode{k}
		if k.name != "table-column" {
			cols = k.all("table-column")
		}
		for _, tc := range cols {
			n := repeat(tc, "number-columns-repeated", odsMaxRepeat)
			width := cssPixels(c.prop("table-column", tc.at("style-name"), "column-width"))
			hidden := tc.at("visibility") == "collapse"
			if width > 0 || hidden {
				g.col(col, col+n-1, int(float64(float64(width/xlsxDigitPx)*256)), hidden)
			}
			for range n {
				defaults = append(defaults, tc.at("default-cell-style-name"))
			}
			col += n
		}
	}
	var rows []*xnode
	for _, k := range t.kids {
		switch k.name {
		case "table-row":
			rows = append(rows, k)
		case "table-rows", "table-header-rows", "table-row-group":
			rows = append(rows, k.all("table-row")...)
		}
	}
	var frames []odsFrame
	for _, f := range t.child("shapes").all("frame") {
		frames = append(frames, odsFrame{f: f, row: -1})
	}
	row, written := 0, 0
	for _, r := range rows {
		if row >= xlsxMaxRows || written >= odsMaxCells {
			break
		}
		repeated := repeat(r, "number-rows-repeated", odsMaxRepeat)
		height := cssPixels(c.prop("table-row", r.at("style-name"), "row-height"))
		hidden := r.at("visibility") == "collapse" || r.at("visibility") == "filter"
		cells, held := c.rowCells(r, defaults)
		for _, f := range held {
			frames = append(frames, odsFrame{f: f.f, row: row, col: f.col})
		}
		for range repeated {
			if written += len(cells); written > odsMaxCells {
				break
			}
			if height > 0 || hidden {
				g.row(row, gridRow{twips: int(float64(height * 15)), hidden: hidden, sized: height > 0})
			}
			for _, cell := range cells {
				g.put(row, cell.cell)
				if cell.rows > 1 || cell.cols > 1 {
					g.merge(row, row+cell.rows-1, cell.cell.col, cell.cell.col+cell.cols-1)
				}
				if cell.href == "" {
					continue
				}
				if loc, ok := strings.CutPrefix(cell.href, "#"); ok {
					g.link(row, cell.cell.col, "", odsLocation(loc))
					continue
				}
				id := "rId" + strconv.Itoa(strings.Count(rels.String(), "<Relationship ")+1)
				rels.WriteString(`<Relationship Id="` + id + `" Type="` + relNS + `/hyperlink" Target="` + xmlAttr(cell.href) + `" TargetMode="External"/>`)
				g.link(row, cell.cell.col, id, "")
			}
			row++
		}
	}
	if drawing := c.drawing(n, frames); drawing != "" {
		id := "rId" + strconv.Itoa(strings.Count(rels.String(), "<Relationship ")+1)
		rels.WriteString(`<Relationship Id="` + id + `" Type="` + relNS + `/drawing" Target="` + drawing + `"/>`)
	}
	if rels.Len() == 0 {
		return g.part(), ""
	}
	return g.part(), relsOpen + rels.String() + "</Relationships>"
}

// drawing writes the drawing part of the n'th sheet, placing the
// pictures its frames show (odfFramePicture), and is its path from the
// sheet's; "" for a sheet whose frames show none.
func (c *ods) drawing(n string, frames []odsFrame) string {
	var anchors, rels strings.Builder
	for i, fr := range frames {
		if i >= xlsxMaxDrawings {
			break
		}
		w, h := cssPixels(fr.f.at("width")), cssPixels(fr.f.at("height"))
		pic, ok := odfFramePicture(c.o, fr.f, w, h)
		if !ok || w < 1 || h < 1 {
			continue
		}
		media := c.keep(pic)
		id := "rId" + strconv.Itoa(i+1)
		rels.WriteString(`<Relationship Id="` + id + `" Type="` + relNS + `/image" Target="../media/` + media + `"/>`)
		emu := func(v float64) string { return strconv.FormatInt(int64(math.Round(v))*emuPerPixel, 10) }
		ext := `<ext cx="` + emu(w) + `" cy="` + emu(h) + `"/>`
		body := `<pic><nvPicPr><cNvPr name="` + xmlAttr(fr.f.at("name")) + `"/></nvPicPr><blipFill><blip r:embed="` + id + `"/></blipFill></pic>`
		x, y := cssPixels(fr.f.at("x")), cssPixels(fr.f.at("y"))
		if fr.row < 0 {
			anchors.WriteString(`<absoluteAnchor><pos x="` + emu(x) + `" y="` + emu(y) + `"/>` + ext + body + `</absoluteAnchor>`)
			continue
		}
		anchors.WriteString(`<oneCellAnchor><from><col>` + strconv.Itoa(fr.col) + `</col><colOff>` + emu(x) + `</colOff><row>` + strconv.Itoa(fr.row) +
			`</row><rowOff>` + emu(y) + `</rowOff></from>` + ext + body + `</oneCellAnchor>`)
	}
	if anchors.Len() == 0 {
		return ""
	}
	part := "odsdrawing" + n + ".xml"
	c.o.mem["xl/drawings/"+part] = []byte(`<wsDr xmlns:r="` + relNS + `">` + anchors.String() + `</wsDr>`)
	c.o.mem["xl/drawings/_rels/"+part+".rels"] = []byte(relsOpen + rels.String() + "</Relationships>")
	return "../drawings/" + part
}

// keep keeps a picture a drawing shows among the workbook's media, and
// is its name there: a file of the package once however many frames
// show it.
func (c *ods) keep(pic docPicture) string {
	if name, ok := c.media[pic.name]; ok && pic.name != "" {
		return name
	}
	name := "odsframe" + strconv.Itoa(len(c.o.mem)) + odsPictureExt(pic.kind)
	c.o.mem["xl/media/"+name] = pic.data
	if pic.name != "" {
		c.media[pic.name] = name
	}
	return name
}

// odsPictureExt is the extension a picture of media type kind is served
// by, which tells an SVG drawing; "" for any other.
func odsPictureExt(kind string) string {
	if kind == "image/svg+xml" {
		return ".svg"
	}
	return ""
}

// odsLocation is a place in the spreadsheet an ODS link names
// (Sheet.A1, or 'Sheet 2'.A1) as a SpreadsheetML location (Sheet!A1).
func odsLocation(loc string) string {
	at := strings.LastIndexByte(loc, '.')
	if at < 0 {
		return loc
	}
	return loc[:at] + "!" + loc[at+1:]
}

// odsCell is a cell written: its cell, the rows and columns it spans,
// and where its link leads.
type odsCell struct {
	cell       biffCell
	rows, cols int
	href       string
}

// rowCells are a row's cells that show anything: their shown text in
// their style, or their style alone; repeated cells as many times, at
// most odsMaxRepeat, a cell of no text and the default style none; and
// the frames its cells hold, by column (row unset).
func (c *ods) rowCells(r *xnode, defaults []string) ([]odsCell, []odsFrame) {
	var out []odsCell
	var frames []odsFrame
	col := 0
	for _, k := range r.kids {
		if k.name != "table-cell" && k.name != "covered-table-cell" {
			continue
		}
		for _, f := range k.all("frame") {
			frames = append(frames, odsFrame{f: f, col: col})
		}
		n := repeat(k, "number-columns-repeated", odsMaxRepeat)
		if k.name == "covered-table-cell" || col >= xlsxMaxCols {
			col += n
			continue
		}
		style := k.at("style-name")
		if style == "" && col < len(defaults) {
			style = defaults[col]
		}
		text, href := cellText(k)
		numeric := odsNumeric[k.at("value-type")]
		for i := range n {
			if text == "" && style == "" {
				break
			}
			cell := odsCell{cell: biffCell{col: col + i, xf: c.xf(style, numeric)}, href: href}
			if text != "" {
				cell.cell.kind, cell.cell.value = "inlineStr", `<is><t xml:space="preserve">`+xmlText(text)+"</t></is>"
			}
			if i == 0 {
				cell.rows = repeat(k, "number-rows-spanned", xlsxMaxRows)
				cell.cols = repeat(k, "number-columns-spanned", xlsxMaxCols)
			}
			out = append(out, cell)
		}
		col += n
	}
	return out, frames
}

// cellText is the text a cell shows, its paragraphs a line each, and the
// address of the first link in it.
func cellText(cell *xnode) (string, string) {
	var lines []string
	href := ""
	for _, p := range cell.all("p") {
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
				case "s":
					v, _ := strconv.Atoi(k.at("c"))
					b.WriteString(strings.Repeat(" ", min(max(v, 1), odsMaxRepeat)))
				case "tab":
					b.WriteString("\t")
				case "line-break":
					b.WriteString("\n")
				case "a":
					if href == "" {
						href = k.at("href")
					}
					walk(k, depth+1)
				case "annotation":
				default:
					walk(k, depth+1)
				}
			}
		}
		walk(p, 0)
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n"), href
}

// xf is the cell format of a cell style, right-aligned where the cell is
// numeric and its style aligns it no way of its own, made once.
func (c *ods) xf(style string, numeric bool) int {
	key := style + ":" + strconv.FormatBool(numeric)
	if i, ok := c.xfs[key]; ok {
		return i
	}
	props := append(c.defaultProps(), c.chain("table-cell", style)...)
	at := func(name string) string {
		v := ""
		for _, p := range props {
			if a := p.at(name); a != "" {
				v = a
			}
		}
		return v
	}
	var font strings.Builder
	if v := at("font-weight"); v == "bold" || v == "700" || v == "800" || v == "900" {
		font.WriteString("<b/>")
	}
	if at("font-style") == "italic" {
		font.WriteString("<i/>")
	}
	if v := at("text-underline-style"); v != "" && v != "none" {
		font.WriteString(`<u val="single"/>`)
	}
	if v := at("text-line-through-style"); v != "" && v != "none" {
		font.WriteString("<strike/>")
	}
	if v := cssPixels(at("font-size")); v > 0 {
		font.WriteString(`<sz val="` + strconv.FormatFloat(round2(float64(v*0.75)), 'f', -1, 64) + `"/>`)
	}
	if v := ooxmlColor(at("color")); v != "" {
		font.WriteString(`<color rgb="FF` + strings.ToUpper(strings.TrimPrefix(v, "#")) + `"/>`)
	}
	if fam, ok := c.fonts[at("font-name")]; ok {
		font.WriteString(`<name val="` + xmlAttr(fam) + `"/>`)
	}
	c.fontXML = append(c.fontXML, "<font>"+font.String()+"</font>")
	fill := `<fill><patternFill patternType="none"/></fill>`
	if v := ooxmlColor(at("background-color")); v != "" {
		fill = `<fill><patternFill patternType="solid"><fgColor rgb="FF` + strings.ToUpper(strings.TrimPrefix(v, "#")) + `"/></patternFill></fill>`
	}
	c.fillXML = append(c.fillXML, fill)
	var border strings.Builder
	border.WriteString("<border>")
	for _, side := range []string{"left", "right", "top", "bottom"} {
		v := at("border-" + side)
		if v == "" {
			v = at("border")
		}
		border.WriteString(odsBorder(side, v))
	}
	border.WriteString("</border>")
	c.borderXML = append(c.borderXML, border.String())
	align := map[string]string{"start": "left", "left": "left", "center": "center", "end": "right", "right": "right", "justify": "justify"}[at("text-align")]
	if align == "" && numeric {
		align = "right"
	}
	vertical := map[string]string{"top": "top", "middle": "center", "bottom": "bottom"}[at("vertical-align")]
	alignment := `<alignment`
	if align != "" {
		alignment += ` horizontal="` + align + `"`
	}
	if vertical != "" {
		alignment += ` vertical="` + vertical + `"`
	}
	if at("wrap-option") == "wrap" {
		alignment += ` wrapText="1"`
	}
	i := len(c.xfXML)
	c.xfXML = append(c.xfXML, `<xf fontId="`+strconv.Itoa(i)+`" fillId="`+strconv.Itoa(i)+`" borderId="`+strconv.Itoa(i)+`">`+alignment+"/></xf>")
	c.xfs[key] = i
	return i
}

// defaultProps are the properties of the default cell style.
func (c *ods) defaultProps() []*xnode {
	var out []*xnode
	if d := c.defs["table-cell"]; d != nil {
		out = append(out, d.props...)
	}
	return append(out, c.chain("table-cell", "Default")...)
}

// odsBorder is a side of a cell's border as SpreadsheetML's: its style
// by its width and line (thin, medium, thick, double), in its colour;
// an empty side for none.
func odsBorder(side, v string) string {
	f := strings.Fields(v)
	if len(f) < 2 || f[0] == "none" || f[1] == "none" {
		return "<" + side + "/>"
	}
	w := cssPixels(f[0])
	style := "thin"
	switch {
	case f[1] == "double":
		style = "double"
	case f[1] == "dashed":
		style = "dashed"
	case f[1] == "dotted":
		style = "dotted"
	case w >= 3:
		style = "thick"
	case w >= 1.5:
		style = "medium"
	}
	col := ""
	if len(f) > 2 {
		if c := ooxmlColor(f[2]); c != "" {
			col = `<color rgb="FF` + strings.ToUpper(strings.TrimPrefix(c, "#")) + `"/>`
		}
	}
	return "<" + side + ` style="` + style + `">` + col + "</" + side + ">"
}
