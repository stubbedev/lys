package html

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	xlsxSheet    = "sheets.css"
	xlsxMaxSheet = 1 << 10
	xlsxMaxCols  = 1 << 12
	xlsxMaxRows  = 1 << 20
	// The limits on merged cells per sheet and on a number format's length.
	xlsxMaxMerged = 1 << 20
	xlsxMaxFormat = 255
	// xlsxMaxGap is the most rows a sheet's page lays out where its part
	// holds none in a row.
	xlsxMaxGap = 1 << 10
	// xlsxDigitPx is the width of the widest digit of the workbook's
	// default font at 100%, which column widths count in, and
	// xlsxDefaultColPx and xlsxDefaultRowPx Excel's column and row of
	// Calibri 11.
	xlsxDigitPx      = 7
	xlsxDefaultColPx = 64
	xlsxDefaultRowPx = 20
)

// xlsxSpan is a merged range: the cell it starts at and how far it reaches.
type xlsxSpan struct{ cols, rows int }

type xlsx struct {
	o      *ooxml
	shared []string
	styles []xlsxStyle
	// dxfs are the styles conditional formats and table styles give,
	// and tableStyles the table styles by name, the workbook's own and
	// the built-in ones it uses.
	dxfs        []xlsxDXF
	tableStyles map[string]tableStyleParts
	// indexed is the workbook's own palette, theme its theme.
	indexed []string
	theme   ooxmlTheme
	// epoch is the day a serial number counts from.
	epoch time.Time
	pages map[string][]byte
	sheet []byte
	// paths are the sheets' pages by their names, lower case, parts
	// their parts, hidden sheets' among them, and names the references
	// the workbook's names stand for.
	paths map[string]string
	parts map[string]string
	names map[string]string
	// values are what the cells of sheets other than the one being laid
	// out hold, by their parts, read once one is asked for.
	values map[string]map[[2]int]xlsxValue
	// people are the authors of threaded comments by their ids, read
	// once one is asked for.
	people map[string]string
}

func openXLSX(o *ooxml) (*Document, error) {
	root, err := o.part("xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	c := &xlsx{o: o, epoch: time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC),
		pages: map[string][]byte{}, paths: map[string]string{}, parts: map[string]string{}, names: map[string]string{},
		values: map[string]map[[2]int]xlsxValue{}, tableStyles: map[string]tableStyleParts{}}
	if pr := root.child("workbookPr"); pr != nil && attrOn(pr.at("date1904")) {
		c.epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	c.theme = o.readThemeOrOffice(o.themePart("xl/workbook.xml"))
	c.readStyles()
	c.readShared()

	d := &Document{kind: KindXLSX}
	d.meta = c.metadata()
	c.sheet = []byte("body{margin:0}\ntable{border-collapse:collapse}\n" +
		"td{padding:0 3px;vertical-align:bottom;white-space:pre;font-size:14.67px;font-family:" + cssFamily(c.defaultFont()) + "}\n" +
		"table.grid td{border:0.75px solid " + xlsxGridColor + "}\n" +
		"table{table-layout:fixed}\ntr.widths td{border:none;padding:0}\n" +
		"h1{font-size:14px;margin:8px 0 4px}\na[href]{color:#0563c1}\n" +
		"div.sheet{position:relative}\ndiv.drawing{position:absolute}\ndiv.drawing p{margin:0}\ndiv.drawing img{display:block}\n" +
		dmlTextSheet + mathSheet +
		"div.notes{margin-top:12px;font-size:12px;font-family:" + cssFamily(c.defaultFont()) + "}\ndiv.notes p{margin:2px 0}\n")

	d.zooms = map[string]float32{}
	for _, s := range c.readSheets(root) {
		page, zoom := c.sheetPart(s.part, s.name, s.path)
		c.pages[s.path] = page
		if zoom != 1 {
			d.zooms[s.path] = zoom
		}
		item := Item{Path: s.path, Type: "application/xhtml+xml", Linear: true}
		d.spine = append(d.spine, item)
		d.manifest = append(d.manifest, item)
		d.outline = append(d.outline, Outline{Title: s.name, Path: s.path})
	}
	if len(d.spine) == 0 {
		return nil, fmt.Errorf("%w: the workbook has no sheets", ErrInvalid)
	}
	d.manifest = append(d.manifest, Item{Path: xlsxSheet, Type: "text/css"})
	d.read = func(p string) ([]byte, error) {
		if b, ok := c.pages[p]; ok {
			return b, nil
		}
		if p == xlsxSheet {
			return c.sheet, nil
		}
		if strings.HasPrefix(p, "xl/media/") && o.has(p) {
			return o.read(p)
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}

// sheetZoom is the scale the view of the sheet whose part is root shows
// it at: its zoomScale, a percentage from 10 to 400, else 1.
func sheetZoom(root *xnode) float32 {
	z, err := strconv.Atoi(root.child("sheetViews").child("sheetView").at("zoomScale"))
	if err != nil || z < 10 || z > 400 {
		return 1
	}
	return float32(z) / 100
}

// defaultFont is the typeface cells take that name none: the theme's
// body font, else Excel's.
func (c *xlsx) defaultFont() string {
	if c.theme.minor != "" {
		return c.theme.minor
	}
	return "Calibri"
}

func (c *xlsx) metadata() Metadata {
	var m Metadata
	root, err := c.o.part("docProps/core.xml")
	if err != nil {
		return m
	}
	for _, k := range root.kids {
		v := strings.TrimSpace(k.text)
		switch k.name {
		case "title":
			m.Title = v
		case "creator":
			m.Author = v
		case "description":
			m.Description = v
		}
	}
	return m
}

// readShared reads the shared strings, each as the markup its runs come
// to.
func (c *xlsx) readShared() {
	root, err := c.o.part("xl/sharedStrings.xml")
	if err != nil {
		return
	}
	for _, si := range root.all("si") {
		c.shared = append(c.shared, c.runsHTML(si))
	}
}

// xlsxSheetLayout is what a sheet says of its grid: whether it shows
// gridlines, its columns' widths and which are hidden, its rows'
// default height, and how many of its first columns and rows its view
// freezes.
type xlsxSheetLayout struct {
	grid                   bool
	defColPx               int
	colPx                  []int
	colHidden              []bool
	rowPx                  int
	frozenCols, frozenRows int
}

// xlsxFreezeLine is the line a sheet's view draws along the edge of its
// frozen columns and rows.
const xlsxFreezeLine = "1px solid #404040"

// layoutOf reads a sheet's view, its default sizes and its columns, as
// many as cols counts.
func layoutOf(root *xnode, cols int) xlsxSheetLayout {
	l := xlsxSheetLayout{grid: true, colPx: make([]int, cols), colHidden: make([]bool, cols), rowPx: xlsxDefaultRowPx}
	if v := root.child("sheetViews").child("sheetView"); v != nil {
		if g := v.at("showGridLines"); g == "0" || g == "false" {
			l.grid = false
		}
		if p := v.child("pane"); p.at("state") == "frozen" || p.at("state") == "frozenSplit" {
			if n, err := strconv.Atoi(p.at("xSplit")); err == nil && n > 0 && n < xlsxMaxCols {
				l.frozenCols = n
			}
			if n, err := strconv.Atoi(p.at("ySplit")); err == nil && n > 0 && n < xlsxMaxRows {
				l.frozenRows = n
			}
		}
	}
	def := xlsxDefaultColPx
	if f := root.child("sheetFormatPr"); f != nil {
		if w, err := strconv.ParseFloat(f.at("defaultColWidth"), 64); err == nil && w > 0 && w < 256 {
			def = xlsxColPx(w)
		} else if w, err := strconv.ParseFloat(f.at("baseColWidth"), 64); err == nil && w > 0 && w < 256 {
			def = xlsxColPx(float64(w + float64(5)/xlsxDigitPx))
		}
		if h, err := strconv.ParseFloat(f.at("defaultRowHeight"), 64); err == nil && h > 0 && h < 1000 {
			l.rowPx = int(float64(float64(h*4)/3) + 0.5)
		}
	}
	l.defColPx = def
	for i := range l.colPx {
		l.colPx[i] = def
	}
	for _, col := range root.child("cols").all("col") {
		from, _ := strconv.Atoi(col.at("min"))
		to, _ := strconv.Atoi(col.at("max"))
		if from <= 0 || to < from {
			continue
		}
		w, err := strconv.ParseFloat(col.at("width"), 64)
		hidden := col.at("hidden") == "1" || col.at("hidden") == "true"
		for i := from - 1; i < to && i < cols; i++ {
			if err == nil && w >= 0 && w < 256 {
				l.colPx[i] = xlsxColPx(w)
			}
			l.colHidden[i] = hidden || l.colPx[i] == 0
		}
	}
	return l
}

// xlsxColPx is the pixels a column of width w (in characters of the
// default font's widest digit, padding included) takes at 100%.
func xlsxColPx(w float64) int {
	return int(float64(float64((float64(256*w)+float64(128/xlsxDigitPx))/256) * xlsxDigitPx))
}

// xlsxRow is one row of a sheet's part: its number, its height in
// pixels (0 for the default), whether it is hidden, and its cells in
// column order with their columns.
type xlsxRow struct {
	at     int
	px     int
	hidden bool
	cells  []*xnode
	cols   []int
}

// rowsOf reads a sheet's rows in order, numbering those that carry no
// number after the one before, and the last column any cell is in.
func rowsOf(root *xnode) (rows []xlsxRow, lastCol int) {
	lastCol = -1
	data := root.child("sheetData")
	next := 1
	for _, row := range data.all("row") {
		if len(rows) >= xlsxMaxRows {
			break
		}
		at, err := strconv.Atoi(row.at("r"))
		if err != nil || at < next || at > xlsxMaxRows {
			at = next
		}
		next = at + 1
		r := xlsxRow{at: at, cells: row.all("c"), hidden: row.at("hidden") == "1" || row.at("hidden") == "true"}
		if h, err := strconv.ParseFloat(row.at("ht"), 64); err == nil && h >= 0 && h < 2000 && (row.at("customHeight") == "1" || row.at("customHeight") == "true" || h > 0) {
			r.px = int(float64(float64(h*4)/3) + 0.5)
			r.hidden = r.hidden || r.px == 0
		}
		r.cells, r.cols = inColumnOrder(r.cells)
		for _, x := range r.cols {
			lastCol = max(lastCol, x)
		}
		rows = append(rows, r)
	}
	if d := root.child("dimension").at("ref"); d != "" {
		_, to, _ := strings.Cut(d, ":")
		if x, _ := cellRef(strings.ReplaceAll(to, "$", "")); x >= 0 && x < xlsxMaxCols {
			lastCol = max(lastCol, x)
		}
	}
	return rows, min(lastCol, xlsxMaxCols-1)
}

// inColumnOrder is a row's cells in the order of their columns, and
// each one's column: its reference's, or, for a cell that names none it
// can read, the one after the cell before it.
func inColumnOrder(cells []*xnode) ([]*xnode, []int) {
	idx := make([]int, len(cells))
	cols := make([]int, len(cells))
	col := 0
	for i, cell := range cells {
		x, _ := cellRef(cell.at("r"))
		if x < 0 {
			x = col
		}
		col = x + 1
		idx[i], cols[i] = i, x
	}
	slices.SortStableFunc(idx, func(a, b int) int { return cols[a] - cols[b] })
	sortedCells, sortedCols := make([]*xnode, len(cells)), make([]int, len(cells))
	for i, j := range idx {
		sortedCells[i], sortedCols[i] = cells[j], cols[j]
	}
	return sortedCells, sortedCols
}

// sheetPart is the page a sheet becomes, and the scale its view shows
// it at: its rows as a table laid out as the sheet lays them out, every
// row between the first and the last there even where the part holds
// none, hidden rows and columns left out.
func (c *xlsx) sheetPart(part, name, path string) ([]byte, float32) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" +
		`<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
		`<link rel="stylesheet" type="text/css" href="` + xlsxSheet + `"/>` +
		`<title>` + esc(name) + `</title></head><body><h1>` + esc(name) + "</h1>")
	root, err := c.o.part(part)
	if err != nil {
		b.WriteString("</body></html>")
		return []byte(b.String()), 1
	}
	rows, lastCol := rowsOf(root)
	notes := c.sheetNotes(part)
	vals := c.sheetValues(rows)
	tables := append(c.tables(part, root), c.pivotTables(part)...)
	marks := c.sheetMarks(root, notes, vals, tables)
	lastRow := 0
	if len(rows) > 0 {
		lastRow = rows[len(rows)-1].at
	}
	markRow := lastRow
	for at := range marks {
		lastCol = max(lastCol, min(at[0], xlsxMaxCols-1))
		markRow = max(markRow, min(at[1], lastRow+xlsxMaxGap))
	}
	anchors := c.anchors(part)
	full := xlsxGridOf(layoutOf(root, xlsxMaxCols), rows)
	controls := c.sheetControls(part, root, vals, full)
	if len(anchors) > 0 || len(controls) > 0 {
		g := full
		right, bottom := g.extent(anchors)
		for _, k := range controls {
			right, bottom = max(right, k.box.x+k.box.w), max(bottom, k.box.y+k.box.h)
		}
		for x := g.x(lastCol + 1); x < right && lastCol+1 < xlsxMaxCols; {
			lastCol++
			x += g.colWidth(lastCol)
		}
		for y := g.y(markRow); y < bottom && markRow < lastRow+xlsxMaxGap; {
			markRow++
			y += g.rowPx(markRow)
		}
	}
	l := layoutOf(root, lastCol+1)
	cfs := c.conditionalFormats(root, vals)
	dressed := tableDress(tables)
	dress := func(at [2]int) xlsxDress {
		return xlsxDress{mark: marks[at], cf: cfs[at], table: dressed[at],
			frozenRight: at[0] == l.frozenCols-1, frozenBelow: at[1] == l.frozenRows}
	}
	merged, spans := xlsxMerges(root)
	links := c.sheetLinks(part, path, root)
	blanks := xlsxBlanks{c: c, l: l, merged: merged, dress: dress}
	hiddenRows, rowPx := map[int]bool{}, map[int]int{}
	for _, r := range rows {
		switch {
		case r.hidden:
			hiddenRows[r.at] = true
		case r.px > 0:
			rowPx[r.at] = r.px
		}
	}
	pixels := func(x, y int, span xlsxSpan) (w, h int) {
		for i := x; i < x+max(span.cols, 1) && i < len(l.colPx); i++ {
			if !l.colHidden[i] {
				w += l.colPx[i]
			}
		}
		for i := y; i < y+max(span.rows, 1); i++ {
			switch {
			case hiddenRows[i]:
			case rowPx[i] > 0:
				h += rowPx[i]
			default:
				h += l.rowPx
			}
		}
		return w, h
	}
	b.WriteString(`<div class="sheet">`)
	if l.grid {
		b.WriteString(`<table class="grid">`)
	} else {
		b.WriteString("<table>")
	}
	b.WriteString(`<tr class="widths">`)
	for i, w := range l.colPx {
		if !l.colHidden[i] {
			b.WriteString(`<td style="width:` + strconv.Itoa(w) + `px"></td>`)
		}
	}
	b.WriteString("</tr>")
	prev := 0
	for _, row := range rows {
		if c.o.full(b.Len()) {
			break
		}
		for gap := prev + 1; gap < row.at && gap-prev <= xlsxMaxGap && !c.o.full(b.Len()); gap++ {
			blanks.row(&b, gap)
		}
		prev = row.at
		if row.hidden {
			continue
		}
		height := l.rowPx
		if row.px > 0 {
			height = row.px
		}
		b.WriteString(`<tr id="` + xlsxRowID(row.at) + `" style="height:` + strconv.Itoa(height) + `px">`)
		col := 0
		for i, cell := range row.cells {
			x := row.cols[i]
			if x < col {
				continue
			}
			if x > lastCol || c.o.full(b.Len()) {
				break
			}
			for ; col < x; col++ {
				blanks.cell(&b, col, row.at, height)
			}
			col = x + 1
			if merged[[2]int{x, row.at}] || l.colHidden[x] {
				continue
			}
			span := spans[[2]int{x, row.at}]
			w, h := pixels(x, row.at, span)
			span.cols = visibleSpan(x, span.cols, func(i int) bool { return i < len(l.colHidden) && l.colHidden[i] })
			span.rows = visibleSpan(row.at, span.rows, func(i int) bool { return hiddenRows[i] })
			href := links[[2]int{x, row.at}]
			if href == "" {
				href = c.formulaLink(cell, path)
			}
			c.cell(&b, cell, span, href, dress([2]int{x, row.at}), w, h)
		}
		for ; col <= lastCol; col++ {
			blanks.cell(&b, col, row.at, height)
		}
		b.WriteString("</tr>")
	}
	for at := prev + 1; at <= markRow && !c.o.full(b.Len()); at++ {
		blanks.row(&b, at)
	}
	b.WriteString("</table>")
	grid := xlsxGridOf(l, rows)
	c.writeDrawings(&b, path, anchors, grid, c.sheetSlicers(part))
	c.writeControls(&b, controls)
	b.WriteString("</div>")
	writeNotes(&b, notes)
	b.WriteString("</body></html>")
	c.o.spent += b.Len()
	return []byte(b.String()), sheetZoom(root)
}

// visibleSpan is how many of the n rows or columns from first are not
// hidden.
func visibleSpan(first, n int, hidden func(int) bool) int {
	shown := 0
	for i := first; i < first+n; i++ {
		if !hidden(i) {
			shown++
		}
	}
	return shown
}

// xlsxBlanks writes the cells a sheet's part leaves out: a row it holds
// nothing in, or a cell of a row it does; a mark on one still shows.
type xlsxBlanks struct {
	c      *xlsx
	l      xlsxSheetLayout
	merged map[[2]int]bool
	dress  func([2]int) xlsxDress
}

// row writes row number at, which the part holds nothing in.
func (k xlsxBlanks) row(b *strings.Builder, at int) {
	b.WriteString(`<tr id="` + xlsxRowID(at) + `" style="height:` + strconv.Itoa(k.l.rowPx) + `px">`)
	for i := range k.l.colPx {
		k.cell(b, i, at, k.l.rowPx)
	}
	b.WriteString("</tr>")
}

// cell writes the cell of column col in row at, h pixels tall, unless a
// merged range or a hidden column covers it.
func (k xlsxBlanks) cell(b *strings.Builder, col, at, h int) {
	if col >= len(k.l.colHidden) || k.l.colHidden[col] || k.merged[[2]int{col, at}] {
		return
	}
	d := k.dress([2]int{col, at})
	if d.none() {
		b.WriteString("<td></td>")
		return
	}
	b.WriteString(`<td style="` + esc(joinCSS(d.table.borderCSS(), d.freezeCSS(), k.c.background(xlsxStyle{}, d, k.l.colPx[col], h))) + `"></td>`)
}

// xlsxMerges is which cells a merged range covers and how far the first goes.
func xlsxMerges(root *xnode) (map[[2]int]bool, map[[2]int]xlsxSpan) {
	covered := map[[2]int]bool{}
	spans := map[[2]int]xlsxSpan{}
	for _, r := range root.child("mergeCells").all("mergeCell") {
		a, ok := areaOf(r.at("ref"))
		if !ok || a.x1-a.x0 >= xlsxMaxCols || a.y1 > xlsxMaxRows {
			continue
		}
		x0, y0, x1, y1 := a.x0, a.y0, a.x1, a.y1
		if int64(len(covered))+int64(x1-x0+1)*int64(y1-y0+1) > xlsxMaxMerged {
			break
		}
		spans[[2]int{x0, y0}] = xlsxSpan{cols: x1 - x0 + 1, rows: y1 - y0 + 1}
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if x != x0 || y != y0 {
					covered[[2]int{x, y}] = true
				}
			}
		}
	}
	return covered, spans
}

// xlsxArea is a range of cells: its first and last columns, from zero,
// and rows, from one.
type xlsxArea struct{ x0, y0, x1, y1 int }

// areaOf is the range a reference writes (A1:C3, $B$2, or a cell, its
// one cell), false for one it cannot read or that runs backwards.
func areaOf(ref string) (xlsxArea, bool) {
	from, to, _ := strings.Cut(ref, ":")
	if to == "" {
		to = from
	}
	x0, y0 := cellRef(strings.ReplaceAll(from, "$", ""))
	x1, y1 := cellRef(strings.ReplaceAll(to, "$", ""))
	if x0 < 0 || x1 < x0 || y1 < y0 {
		return xlsxArea{}, false
	}
	return xlsxArea{x0, y0, x1, y1}, true
}

// xlsxKind is what kind of value a cell holds, which General aligns by.
type xlsxKind uint8

const (
	xlsxText xlsxKind = iota
	xlsxNumber
	xlsxLogical
)

// xlsxGeneral is the format of a cell that names none.
var xlsxGeneral = parseNumFormat("General", nil)

// xlsxDress is what dresses a cell beyond its own style: its marks, its
// conditional formats, its table's style, and whether the sheet's
// frozen columns end at its right or its frozen rows below it.
type xlsxDress struct {
	mark                     xlsxMark
	cf                       xlsxCF
	table                    tableCellDress
	frozenRight, frozenBelow bool
}

// none reports a cell nothing dresses.
func (d xlsxDress) none() bool {
	return d.mark.none() && d.cf == (xlsxCF{}) && d.table == (tableCellDress{}) && !d.frozenRight && !d.frozenBelow
}

// freezeCSS is the CSS of the line along the edge of the sheet's frozen
// columns and rows the cell lies on.
func (d xlsxDress) freezeCSS() string {
	var css []string
	if d.frozenRight {
		css = append(css, "border-right:"+xlsxFreezeLine)
	}
	if d.frozenBelow {
		css = append(css, "border-bottom:"+xlsxFreezeLine)
	}
	return strings.Join(css, ";")
}

// cell writes a cell spanning span, w by h pixels, its text a link to
// href unless that is "", dressed as d says: its table's style under
// its own, which gives way to its conditional formats.
func (c *xlsx) cell(b *strings.Builder, cell *xnode, span xlsxSpan, href string, d xlsxDress, w, h int) {
	cf, mark := d.cf, d.mark
	style := xlsxStyle{format: xlsxGeneral}
	if i, err := strconv.Atoi(cell.at("s")); err == nil && i >= 0 && i < len(c.styles) {
		style = c.styles[i]
	}
	b.WriteString("<td")
	if span.cols > 1 {
		b.WriteString(` colspan="` + strconv.Itoa(span.cols) + `"`)
	}
	if span.rows > 1 {
		b.WriteString(` rowspan="` + strconv.Itoa(span.rows) + `"`)
	}
	markup, color, kind := c.value(cell, style.format)
	font := style.font
	if !style.ownFont {
		font = joinCSS(font, d.table.font)
	}
	css := []string{font, d.table.borderCSS(), style.border, d.freezeCSS(), style.align, c.background(style, d, w, h)}
	if !style.aligned {
		switch kind {
		case xlsxNumber:
			css = append(css, "text-align:right")
		case xlsxLogical:
			css = append(css, "text-align:center")
		}
	}
	if color != "" {
		css = append(css, "color:"+color)
	}
	css = append(css, cf.font)
	if mark.dropDown {
		css = append(css, "padding-right:"+strconv.Itoa(xlsxDropDown+3)+"px")
	}
	if v := joinCSS(css...); v != "" {
		b.WriteString(` style="` + esc(v) + `"`)
	}
	if href != "" && markup != "" {
		markup = `<a href="` + esc(href) + `">` + markup + "</a>"
	}
	if cf.icon != "" {
		markup = `<img src="` + cf.icon + `" alt="" style="width:12px;height:12px;vertical-align:middle"/> ` + markup
	}
	b.WriteString(">" + markup + "</td>")
}

// value is the markup of a cell's value written in format, the colour
// the format gives it, and what kind of value it is.
func (c *xlsx) value(cell *xnode, format numFormat) (markup, color string, kind xlsxKind) {
	text := func(t string) (string, string, xlsxKind) {
		f := format.text(t)
		return esc(f.text), f.color, xlsxText
	}
	raw := ""
	if v := cell.child("v"); v != nil {
		raw = strings.TrimSpace(v.text)
	}
	switch cell.at("t") {
	case "s":
		i, err := strconv.Atoi(raw)
		if err != nil || i < 0 || i >= len(c.shared) {
			return "", "", xlsxText
		}
		if format.hasTextSection() {
			return text(unescapeMarkup(stripTags(c.shared[i])))
		}
		return c.shared[i], "", xlsxText
	case "inlineStr":
		runs := c.runsHTML(cell.child("is"))
		if format.hasTextSection() {
			return text(unescapeMarkup(stripTags(runs)))
		}
		return runs, "", xlsxText
	case "str":
		if v := cell.child("v"); v != nil {
			return text(v.text)
		}
		return "", "", xlsxText
	case "b":
		if raw == "1" || strings.EqualFold(raw, "true") {
			return "TRUE", "", xlsxLogical
		}
		return "FALSE", "", xlsxLogical
	case "e":
		return esc(raw), "", xlsxLogical
	case "d":
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			if at, err = time.Parse("2006-01-02T15:04:05", raw); err != nil {
				return esc(raw), "", xlsxText
			}
		}
		raw = strconv.FormatFloat(float64(at.Sub(c.epoch).Hours()/24), 'f', -1, 64)
	}
	if raw == "" {
		return "", "", xlsxText
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return esc(raw), "", xlsxText
	}
	f := format.number(n, c.epoch)
	return esc(f.text), f.color, xlsxNumber
}

// unescapeMarkup undoes esc.
func unescapeMarkup(s string) string {
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&amp;", "&").Replace(s)
}

func lowerByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}
func cellRef(ref string) (col, row int) {
	i := 0
	for ; i < len(ref); i++ {
		c := lowerByte(ref[i])
		if c < 'a' || c > 'z' {
			break
		}
		col = col*26 + int(c-'a') + 1
		if col > xlsxMaxCols {
			return -1, 0
		}
	}
	if i == 0 || i >= len(ref) {
		return -1, 0
	}
	n, err := strconv.Atoi(ref[i:])
	if err != nil || n <= 0 {
		return -1, 0
	}
	return col - 1, n
}

func groupThousands(s string) string {
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	whole, rest, _ := strings.Cut(s, ".")
	if rest != "" {
		rest = "." + rest
	}
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return sign + b.String() + rest
}

// xlsxBuiltin is the format a code below 164 stands for, ECMA-376 18.8.30.
func xlsxBuiltin(id string) string {
	switch id {
	case "1":
		return "0"
	case "2":
		return "0.00"
	case "3":
		return "#,##0"
	case "4":
		return "#,##0.00"
	case "9":
		return "0%"
	case "10":
		return "0.00%"
	case "11":
		return "0.00E+00"
	case "14":
		return "mm-dd-yy"
	case "15":
		return "d-mmm-yy"
	case "16":
		return "d-mmm"
	case "17":
		return "mmm-yy"
	case "18":
		return "h:mm AM/PM"
	case "19":
		return "h:mm:ss AM/PM"
	case "20":
		return "h:mm"
	case "21":
		return "h:mm:ss"
	case "22":
		return "m/d/yy h:mm"
	case "37", "38":
		return "#,##0"
	case "39", "40":
		return "#,##0.00"
	case "45":
		return "mm:ss"
	case "46":
		return "[h]:mm:ss"
	case "47":
		return "mm:ss.0"
	case "48":
		return "##0.0E+0"
	case "49":
		return "@"
	}
	return ""
}
