package html

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// xlsxMaxTableCells bounds the cells a sheet's tables dress.
const xlsxMaxTableCells = 1 << 20

// presetTableStylesXML are SpreadsheetML's built-in table styles,
// TableStyleLight1 to TableStyleDark11, each its differential formats
// and the style naming them by dxfId counted from one, and
// presetPivotStylesXML its built-in pivot table styles, PivotStyleLight1
// to PivotStyleDark28, naming theirs by dxfId counted from zero
// (ECMA-376 Part 1, presetTableStyles.xml, as it writes them).
var (
	//go:embed tablestyles.xml
	presetTableStylesXML []byte
	//go:embed pivotstyles.xml
	presetPivotStylesXML []byte
)

// presetStyle is a built-in table or pivot table style: its element,
// and the number its dxfIds count from.
type presetStyle struct {
	n    *xnode
	base int
}

// presetTableStyles are the built-in table and pivot table styles by
// name.
var presetTableStyles = sync.OnceValue(func() map[string]presetStyle {
	out := map[string]presetStyle{}
	for _, set := range []struct {
		xml  []byte
		base int
	}{{presetTableStylesXML, 1}, {presetPivotStylesXML, 0}} {
		root, err := parseXML(set.xml)
		if err != nil {
			panic(fmt.Errorf("parse the built-in table styles: %w", err))
		}
		for _, k := range root.kids {
			out[k.name] = presetStyle{n: k, base: set.base}
		}
	}
	return out
})

// tableStyleOrder are the elements of a table style in the order they
// dress a cell, each taking the properties it sets from those before it.
var tableStyleOrder = [...]string{"wholeTable", "firstColumnStripe", "secondColumnStripe", "firstRowStripe", "secondRowStripe",
	"lastColumn", "firstColumn", "headerRow", "totalRow", "firstHeaderCell", "lastHeaderCell", "firstTotalCell", "lastTotalCell",
	"firstSubtotalColumn", "secondSubtotalColumn", "thirdSubtotalColumn", "blankRow", "firstSubtotalRow", "secondSubtotalRow", "thirdSubtotalRow",
	"firstColumnSubheading", "secondColumnSubheading", "thirdColumnSubheading", "firstRowSubheading", "secondRowSubheading", "thirdRowSubheading"}

// tableStyleElement is an element of a table style: its differential
// format and, for a stripe, how many rows or columns it takes.
type tableStyleElement struct {
	dxf  xlsxDXF
	size int
}

// tableStyleParts is a table style's elements by their types.
type tableStyleParts map[string]tableStyleElement

// tableCellDress is what a table's style dresses a cell with: its font's
// CSS, its fill's colour, and its four sides' borders.
type tableCellDress struct {
	font, fill string
	border     [4]string
}

// borderCSS is the CSS of the cell's borders.
func (t tableCellDress) borderCSS() string {
	var css []string
	for side, v := range t.border {
		if v != "" {
			css = append(css, "border-"+xlsxSideNames[side]+":"+v)
		}
	}
	return strings.Join(css, ";")
}

// tableStyle is the table style of name: the workbook's own, else the
// built-in one; false for none.
func (c *xlsx) tableStyle(name string) (tableStyleParts, bool) {
	if s, ok := c.tableStyles[name]; ok {
		return s, true
	}
	p, ok := presetTableStyles()[name]
	if !ok {
		return nil, false
	}
	dxfs := p.n.child("dxfs").all("dxf")
	s := c.readTableStyle(p.n.child("tableStyles").child("tableStyle"), func(id int) (xlsxDXF, bool) {
		if id < p.base || id-p.base >= len(dxfs) {
			return xlsxDXF{}, false
		}
		return c.dxf(dxfs[id-p.base]), true
	})
	c.tableStyles[name] = s
	return s, true
}

// readTableStyles reads the workbook's own table styles, of the style
// table at root, their elements naming its differential formats.
func (c *xlsx) readTableStyles(root *xnode) {
	for _, t := range root.child("tableStyles").all("tableStyle") {
		if t.at("pivot") == "1" || t.at("table") == "0" {
			continue
		}
		c.tableStyles[t.at("name")] = c.readTableStyle(t, func(id int) (xlsxDXF, bool) {
			if id < 0 || id >= len(c.dxfs) {
				return xlsxDXF{}, false
			}
			return c.dxfs[id], true
		})
	}
}

// readTableStyle reads a table style's elements, dxf finding the
// differential format a dxfId names.
func (c *xlsx) readTableStyle(t *xnode, dxf func(int) (xlsxDXF, bool)) tableStyleParts {
	s := tableStyleParts{}
	for _, e := range t.all("tableStyleElement") {
		id, err := strconv.Atoi(e.at("dxfId"))
		if err != nil {
			continue
		}
		d, ok := dxf(id)
		if !ok {
			continue
		}
		size, err := strconv.Atoi(e.at("size"))
		if err != nil || size < 1 || size > 9 {
			size = 1
		}
		s[e.at("type")] = tableStyleElement{dxf: d, size: size}
	}
	return s
}

// styledTable is a table on a sheet or a slide, or a pivot table: its
// range, how many header and total rows it has, its style, which of the
// style's optional elements it shows, how many columns lead its body
// before its data columns (a pivot table's row headers, which its first
// column element covers, 1 where 0, and its column stripes start
// after), the filter its header shows buttons for, nil for none, and a
// pivot table's lines: the element dressing each of its body rows and
// columns by their place (a subtotal, a subheading, a blank row), each
// of its header rows over its data columns (a column subheading), and
// its page fields' cells above it.
type styledTable struct {
	area                                xlsxArea
	header, totals                      int
	style                               tableStyleParts
	rowStripes, colStripes, first, last bool
	firstCols                           int
	filter                              *xnode
	rowKinds, colKinds, headKinds       map[int]string
	pages                               []tablePageCell
}

// tablePageCell is a cell of a pivot table's page fields: where it is
// and the element dressing it (pageFieldLabels, pageFieldValues).
type tablePageCell struct {
	at   [2]int
	kind string
}

// tableDress is what tables dress the cells they cover with.
func tableDress(tables []styledTable) map[[2]int]tableCellDress {
	out := map[[2]int]tableCellDress{}
	for _, t := range tables {
		if t.style == nil {
			continue
		}
		for y := t.area.y0; y <= t.area.y1; y++ {
			for x := t.area.x0; x <= t.area.x1; x++ {
				if len(out) >= xlsxMaxTableCells {
					return out
				}
				out[[2]int{x, y}] = t.dress(x, y)
			}
		}
		for _, p := range t.pages {
			if len(out) >= xlsxMaxTableCells {
				return out
			}
			if e, ok := t.style[p.kind]; ok {
				var d tableCellDress
				d.take(e.dxf, xlsxArea{p.at[0], p.at[1], p.at[0], p.at[1]}, p.at[0], p.at[1])
				out[p.at] = d
			}
		}
	}
	return out
}

// tables are the tables of the sheet at part, whose part is root, that
// the sheet names (tableParts) and their parts hold.
func (c *xlsx) tables(part string, root *xnode) []styledTable {
	var out []styledTable
	for _, tp := range root.child("tableParts").all("tablePart") {
		target := c.o.target(part, tp.rel("id"))
		if target == "" {
			continue
		}
		tn, err := c.o.part(target)
		if err != nil {
			continue
		}
		a, ok := areaOf(tn.at("ref"))
		if !ok {
			continue
		}
		t := styledTable{area: a, header: 1}
		if n, err := strconv.Atoi(tn.at("headerRowCount")); err == nil && n >= 0 {
			t.header = min(n, 1)
		}
		if n, err := strconv.Atoi(tn.at("totalsRowCount")); err == nil && n >= 0 {
			t.totals = min(n, 1)
		}
		info := tn.child("tableStyleInfo")
		if s, ok := c.tableStyle(info.at("name")); ok {
			t.style = s
		}
		t.rowStripes, t.colStripes = attrOn(info.at("showRowStripes")), attrOn(info.at("showColumnStripes"))
		t.first, t.last = attrOn(info.at("showFirstColumn")), attrOn(info.at("showLastColumn"))
		if t.header > 0 {
			t.filter = tn.child("autoFilter")
		}
		out = append(out, t)
	}
	return out
}

// dress is what the table's style dresses its cell at x, y with: each
// element that covers the cell, in tableStyleOrder, its font, its fill,
// and its borders on the sides of the range the element covers the
// cell in, the lines between that range's rows and columns inside it.
func (t styledTable) dress(x, y int) tableCellDress {
	var out tableCellDress
	a := t.area
	top, bottom := a.y0+t.header, a.y1-t.totals
	header, total := y < top, y > bottom
	body := !header && !total
	data := a.x0 + t.firstCols
	for _, kind := range tableStyleOrder {
		e, ok := t.style[kind]
		if !ok {
			continue
		}
		r, covers := xlsxArea{}, false
		switch kind {
		case "wholeTable":
			r, covers = a, true
		case "firstColumnStripe", "secondColumnStripe":
			r, covers = t.stripe(kind == "firstColumnStripe", x-data, "firstColumnStripe", "secondColumnStripe", body && t.colStripes && x >= data)
			r = xlsxArea{data + r.x0, top, data + r.x1, bottom}
		case "firstRowStripe", "secondRowStripe":
			r, covers = t.stripe(kind == "firstRowStripe", y-top, "firstRowStripe", "secondRowStripe", body && t.rowStripes)
			r = xlsxArea{a.x0, top + r.x0, a.x1, top + r.x1}
		case "lastColumn":
			r, covers = xlsxArea{a.x1, a.y0, a.x1, a.y1}, t.last && x == a.x1
		case "firstColumn":
			last := a.x0 + max(t.firstCols, 1) - 1
			r, covers = xlsxArea{a.x0, a.y0, last, a.y1}, t.first && x <= last
		case "blankRow", "firstSubtotalRow", "secondSubtotalRow", "thirdSubtotalRow", "firstRowSubheading", "secondRowSubheading", "thirdRowSubheading":
			r, covers = xlsxArea{a.x0, y, a.x1, y}, body && t.rowKinds[y] == kind
		case "firstSubtotalColumn", "secondSubtotalColumn", "thirdSubtotalColumn":
			r, covers = xlsxArea{x, top, x, bottom}, body && t.colKinds[x] == kind
		case "firstColumnSubheading", "secondColumnSubheading", "thirdColumnSubheading":
			r, covers = xlsxArea{data, y, a.x1, y}, header && x >= data && t.headKinds[y] == kind
		case "headerRow":
			r, covers = xlsxArea{a.x0, a.y0, a.x1, top - 1}, header
		case "totalRow":
			r, covers = xlsxArea{a.x0, bottom + 1, a.x1, a.y1}, total
		case "firstHeaderCell":
			r, covers = xlsxArea{x, y, x, y}, header && t.first && x == a.x0
		case "lastHeaderCell":
			r, covers = xlsxArea{x, y, x, y}, header && t.last && x == a.x1
		case "firstTotalCell":
			r, covers = xlsxArea{x, y, x, y}, total && t.first && x == a.x0
		case "lastTotalCell":
			r, covers = xlsxArea{x, y, x, y}, total && t.last && x == a.x1
		}
		if covers {
			out.take(e.dxf, r, x, y)
		}
	}
	return out
}

// pivotTables are the pivot tables of the sheet at part, as their
// definitions (the sheet's pivotTable parts) lay them over its cells,
// which hold their cached values: each its location, its header rows
// and row header columns, its pivot table style and the elements of it
// it shows, and the lines its row and column items and its fields make:
// its grand total row, its subtotal, subheading and blank rows, its
// subtotal columns, its column subheadings and its page fields.
func (c *xlsx) pivotTables(part string) []styledTable {
	var out []styledTable
	for _, p := range c.o.targetsOfType(part, "/pivotTable") {
		root, err := c.o.part(p)
		if err != nil {
			continue
		}
		loc := root.child("location")
		a, ok := areaOf(loc.at("ref"))
		if !ok {
			continue
		}
		info := root.child("pivotTableStyleInfo")
		t := styledTable{area: a, rowStripes: attrOn(info.at("showRowStripes")), colStripes: attrOn(info.at("showColStripes")),
			first: attrOn(info.at("showRowHeaders")), last: attrOn(info.at("showLastColumn")),
			rowKinds: map[int]string{}, colKinds: map[int]string{}, headKinds: map[int]string{}}
		if s, ok := c.tableStyle(info.at("name")); ok {
			t.style = s
		}
		dataRow, _ := strconv.Atoi(loc.at("firstDataRow"))
		dataCol, _ := strconv.Atoi(loc.at("firstDataCol"))
		headRow, _ := strconv.Atoi(loc.at("firstHeaderRow"))
		if attrOn(info.at("showColHeaders")) {
			t.header = max(0, min(dataRow, a.y1-a.y0))
		}
		t.firstCols = max(1, min(dataCol, a.x1-a.x0+1))
		rowFields, colFields := len(root.child("rowFields").all("field")), len(root.child("colFields").all("field"))
		pivotLines(root.child("rowItems"), a.y0+max(0, dataRow), a.y1, func(y int, kind string, level int) {
			switch {
			case kind == "grand":
				if y == a.y1 {
					t.totals = 1
				}
			case kind == "blank":
				t.rowKinds[y] = "blankRow"
			case kind == "" || kind == "data":
				if level < rowFields-1 {
					t.rowKinds[y] = levelKind(level, "RowSubheading")
				}
			default:
				t.rowKinds[y] = levelKind(level, "SubtotalRow")
			}
		})
		pivotLines(root.child("colItems"), a.x0+t.firstCols, a.x1, func(x int, kind string, level int) {
			if kind != "" && kind != "data" && kind != "blank" && kind != "grand" {
				t.colKinds[x] = levelKind(level, "SubtotalColumn")
			}
		})
		for k := 0; k < colFields-1 && headRow+k < t.header; k++ {
			t.headKinds[a.y0+headRow+k] = levelKind(k, "ColumnSubheading")
		}
		t.pages = pivotPages(root, loc, a)
		out = append(out, t)
	}
	return out
}

// pivotLines calls line for each item of a pivot table's row or column
// items, from the line at from to the one at to: where it lies, its
// type (t: "" for a data line, "grand", "blank", or the function of a
// subtotal) and the level of the field it closes, the repeated fields
// (r) and those it names (x) less one.
func pivotLines(items *xnode, from, to int, line func(at int, kind string, level int)) {
	at := from
	for _, i := range items.all("i") {
		if at > to {
			return
		}
		r, _ := strconv.Atoi(i.at("r"))
		line(at, i.at("t"), max(0, r)+len(i.all("x"))-1)
		at++
	}
}

// levelKind is the table style element of a pivot table's line at
// level of its fields, of the kind given (SubtotalRow, RowSubheading,
// SubtotalColumn, ColumnSubheading): the first, second or third, the
// third for every level past it.
func levelKind(level int, kind string) string {
	return [...]string{"first", "second", "third"}[max(0, min(level, 2))] + kind
}

// pivotPages are the cells of the page fields of the pivot table root
// lays at loc over a: their label and value cells side by side, in as
// many rows as rowPageCount and groups as colPageCount give (one row,
// one group, for a count missing), over then down where
// pageOverThenDown says so and down then over otherwise, their groups
// a column apart and their last row a row above the table, those that
// would fall above the sheet left out.
func pivotPages(root, loc *xnode, a xlsxArea) []tablePageCell {
	fields := root.child("pageFields").all("pageField")
	if len(fields) == 0 {
		return nil
	}
	rows, _ := strconv.Atoi(loc.at("rowPageCount"))
	cols, _ := strconv.Atoi(loc.at("colPageCount"))
	rows, cols = max(1, rows), max(1, cols)
	over := attrOn(root.at("pageOverThenDown"))
	var out []tablePageCell
	for i := range fields {
		row, group := i%rows, i/rows
		if over {
			row, group = i/cols, i%cols
		}
		x, y := a.x0+3*group, a.y0-1-rows+row
		if y < 0 || y >= a.y0-1 {
			continue
		}
		out = append(out, tablePageCell{[2]int{x, y}, "pageFieldLabels"}, tablePageCell{[2]int{x + 1, y}, "pageFieldValues"})
	}
	return out
}

// filterCells are the cells of the sheet at root, holding tables, that
// show a filter's button: the header cells of each table, and of the
// sheet's own range, that filter, but for the columns whose buttons
// they hide, xlsxMaxListCells of them at most.
func filterCells(root *xnode, tables []styledTable) [][2]int {
	var out [][2]int
	add := func(f *xnode, a xlsxArea) {
		hidden := map[int]bool{}
		for _, col := range f.all("filterColumn") {
			if id, err := strconv.Atoi(col.at("colId")); err == nil && attrOn(col.at("hiddenButton")) {
				hidden[id] = true
			}
		}
		for x := a.x0; x <= a.x1 && len(out) < xlsxMaxListCells; x++ {
			if !hidden[x-a.x0] {
				out = append(out, [2]int{x, a.y0})
			}
		}
	}
	for _, t := range tables {
		if t.filter != nil {
			add(t.filter, t.area)
		}
	}
	if f := root.child("autoFilter"); f != nil {
		if a, ok := areaOf(f.at("ref")); ok {
			add(f, a)
		}
	}
	return out
}

// stripe is the band of stripes the place at (from zero) lies in, as
// a range from its first to its last place, and whether it is a first
// stripe (first true) or a second one, as first asks; false where
// stripes are off.
func (t styledTable) stripe(first bool, at int, firstKind, secondKind string, on bool) (xlsxArea, bool) {
	if !on {
		return xlsxArea{}, false
	}
	n1, n2 := 1, 1
	if e, ok := t.style[firstKind]; ok {
		n1 = e.size
	}
	if e, ok := t.style[secondKind]; ok {
		n2 = e.size
	}
	period := n1 + n2
	pos := at % period
	start := at - pos
	if pos < n1 {
		return xlsxArea{x0: start, x1: start + n1 - 1}, first
	}
	return xlsxArea{x0: start + n1, x1: start + period - 1}, !first
}

// take dresses the cell at x, y of range r with what format d sets.
func (t *tableCellDress) take(d xlsxDXF, r xlsxArea, x, y int) {
	t.font = joinCSS(t.font, d.font)
	if d.fill != "" {
		t.fill = d.fill
	}
	set := func(side xlsxSide, edge bool, inner xlsxSide) {
		v := d.border[inner]
		if edge {
			v = d.border[side]
		}
		if v != "" {
			t.border[side] = v
		}
	}
	set(sideLeft, x == r.x0, sideVertical)
	set(sideRight, x == r.x1, sideVertical)
	set(sideTop, y == r.y0, sideHorizontal)
	set(sideBottom, y == r.y1, sideHorizontal)
}
