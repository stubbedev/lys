package html

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// An OpenDocument chart (a frame's draw:object whose content holds a
// chart:chart) is read from the values its own table caches into the
// model a DrawingML chart reads into, and drawn by the same renderer.

// The reasons a frame's object draws no chart, and its frame shows its
// replacement picture instead.
var (
	errODFNoChart     = errors.New("the object holds no chart")
	errODFChartClass  = errors.New("the chart is of a class lys does not draw")
	errODFChartValues = errors.New("the chart has no table of its values")
)

// odfChartKinds are the chart classes drawn, as the kinds of plot the
// renderer draws them as.
var odfChartKinds = map[string]string{
	"bar": "bar", "line": "line", "area": "area", "circle": "pie", "ring": "doughnut", "scatter": "scatter",
	"radar": "radar", "filled-radar": "radar", "bubble": "bubble", "stock": "stock", "surface": "surface", "gantt": "gantt",
}

// odfChartPalette are the colours an OpenDocument chart's series take,
// in order, where their styles name none, and a surface's bands where
// its first series' points name none: LibreOffice's.
var odfChartPalette = [...]string{"#004586", "#ff420e", "#ffd320", "#579d1c", "#7e0021", "#83caff", "#314004", "#aecf00", "#4b1f6f", "#ff950e", "#c5000b", "#0084d1"}

// odfChartMaxColumns bounds the columns of a chart's own table read.
const odfChartMaxColumns = 4 * chartMaxSeries

// odfFramePicture is the picture a frame of the package o shows, w by
// h pixels: its chart object drawn, else its image (a chart's
// replacement picture among them); false for none.
func odfFramePicture(o *ooxml, f *xnode, w, h float64) (docPicture, bool) {
	if obj := f.child("object"); obj != nil {
		if svg, err := odfChartSVG(o, obj, w, h); err == nil {
			return docPicture{data: []byte(svg), kind: "image/svg+xml"}, true
		}
	}
	return odfImage(o, f.child("image"))
}

// odfImage is the picture an image element holds: its file in the
// package, or its base64 data in a flat file; false for none.
func odfImage(o *ooxml, img *xnode) (docPicture, bool) {
	if img == nil {
		return docPicture{}, false
	}
	if data := img.child("binary-data"); data != nil {
		b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(data.content()), ""))
		if err != nil {
			return docPicture{}, false
		}
		return docPicture{data: b, kind: sniffPicture(b)}, true
	}
	href := strings.TrimPrefix(img.at("href"), "./")
	if href == "" || strings.Contains(href, "://") {
		return docPicture{}, false
	}
	b, err := o.read(href)
	if err != nil {
		return docPicture{}, false
	}
	return docPicture{data: b, kind: chmType(href), name: href}, true
}

// odfChartSVG is the chart object obj of the package o drawn w by h
// pixels (its own size where the frame gives none): its content in the
// package, or inline in a flat file.
func odfChartSVG(o *ooxml, obj *xnode, w, h float64) (string, error) {
	root := obj.child("document")
	if root == nil {
		href := strings.TrimSuffix(strings.TrimPrefix(obj.at("href"), "./"), "/")
		if href == "" || strings.Contains(href, "://") {
			return "", errODFNoChart
		}
		b, err := o.read(href + "/content.xml")
		if err != nil {
			return "", fmt.Errorf("%w: %w", errODFNoChart, err)
		}
		if root, err = parseMixed(b); err != nil {
			return "", fmt.Errorf("%w: %w", errODFNoChart, err)
		}
	}
	el := root.child("body").child("chart").child("chart")
	if el == nil {
		return "", errODFNoChart
	}
	if w <= 0 || h <= 0 {
		w, h = cssPixels(el.at("width")), cssPixels(el.at("height"))
	}
	if w < 1 || h < 1 || w >= 1<<15 || h >= 1<<15 {
		return "", fmt.Errorf("%w: a chart %gx%g pixels", errODFNoChart, w, h)
	}
	c, err := readODFChart(el, readODFStyles(root))
	if err != nil {
		return "", err
	}
	return c.svg(int(math.Round(w)), int(math.Round(h))), nil
}

// odfChart is an OpenDocument chart being read: its styles, its own
// table, and how many of its series' sequences were taken from that
// table by place.
type odfChart struct {
	*odfStyles
	table  odfTable
	placed int
}

// readODFChart reads the chart element el, styled by styles: its title
// and subtitle, legend, axes and series, each series' values, and its
// categories, x values and bubble sizes, from the values its own table
// caches.
func readODFChart(el *xnode, styles *odfStyles) (chart, error) {
	class := odfClass(el.at("class"))
	if _, ok := odfChartKinds[class]; !ok {
		return chart{}, fmt.Errorf("%w: %q", errODFChartClass, class)
	}
	t := el.child("table")
	if t == nil {
		return chart{}, errODFChartValues
	}
	r := &odfChart{odfStyles: styles, table: readODFTable(t)}
	accents := map[string]string{}
	for i, col := range odfChartPalette[:6] {
		accents["accent"+strconv.Itoa(i+1)] = col
	}
	c := chart{theme: ooxmlTheme{colors: accents}, epoch: time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)}
	c.title = odfText(el.child("title"))
	if sub := odfText(el.child("subtitle")); sub != "" {
		c.title = strings.TrimPrefix(c.title+"\n"+sub, "\n")
	}
	if l := el.child("legend"); l != nil {
		c.legend = odfLegend(l.at("legend-position"))
	}
	area := el.child("plot-area")
	plotStyle := area.at("style-name")
	c.span = r.prop("chart", plotStyle, "treat-empty-cells") == "ignore"
	var cats []string
	secondary := ""
	catDeleted := false
	for _, a := range area.all("axis") {
		style := a.at("style-name")
		switch {
		case a.at("dimension") == "x":
			catDeleted = r.prop("chart", style, "display-label") == "false"
			c.catTitle = odfText(a.child("title"))
			if cr := a.child("categories"); cr != nil {
				cats = r.texts(cr.at("cell-range-address"))
			}
		case a.at("dimension") == "y" && a.at("name") == "secondary-y":
			axis := r.axis(a)
			c.secondary, secondary = &axis, "secondary-y"
		case a.at("dimension") == "y" && class == "surface", a.at("dimension") == "z" && class != "surface":
			c.serTitle = odfText(a.child("title"))
		case a.at("dimension") == "y", a.at("dimension") == "z":
			c.axis = r.axis(a)
		}
	}
	c.axis.catDeleted = catDeleted
	if cats == nil {
		cats = r.table.column(0)
	}
	index := 0
	for _, s := range area.all("series") {
		if index >= chartMaxSeries {
			break
		}
		kind := odfChartKinds[class]
		if sc := odfClass(s.at("class")); sc != "" {
			k, ok := odfChartKinds[sc]
			if !ok {
				continue
			}
			kind = k
		}
		onSecondary := secondary != "" && s.at("attached-axis") == secondary && kind != "scatter" && kind != "bubble"
		if n := len(c.plots); n == 0 || c.plots[n-1].kind != kind || c.plots[n-1].secondary != onSecondary {
			if len(c.plots) >= chartMaxPlots {
				break
			}
			c.plots = append(c.plots, r.plot(kind, class, plotStyle, onSecondary))
		}
		p := &c.plots[len(c.plots)-1]
		sr := r.series(s, index, *p, cats)
		if rows := r.surfaceRows(s, sr); kind == "surface" && len(p.series) == 0 && rows != nil {
			p.series = rows
			index++
			continue
		}
		p.series = append(p.series, sr)
		index++
	}
	for i := range c.plots {
		if c.plots[i].kind == "stock" {
			c.plots[i].series = odfStockOrder(c.plots[i].series)
		}
	}
	if c.secondary != nil && !slices.ContainsFunc(c.plots, func(p chartPlot) bool { return p.secondary }) {
		c.secondary = nil
	}
	return c, nil
}

// odfClass is a chart class without its namespace prefix ("chart:bar"
// is bar).
func odfClass(v string) string {
	if i := strings.IndexByte(v, ':'); i >= 0 {
		return v[i+1:]
	}
	return v
}

// odfText is the text of a title's paragraphs, a line each.
func odfText(n *xnode) string {
	if n == nil {
		return ""
	}
	text, _ := cellText(n)
	return strings.TrimSpace(text)
}

// odfLegend is the side a legend position puts the legend on, as the
// renderer names it.
func odfLegend(pos string) string {
	switch {
	case strings.HasPrefix(pos, "top"):
		return "t"
	case strings.HasPrefix(pos, "bottom"):
		return "b"
	case pos == "start":
		return "l"
	}
	return "r"
}

// prop is a property of a style of family, or of the styles it is
// based on, "" for none.
func (c *odfStyles) prop(family, name, attr string) string {
	return c.styleOf(family, name, func(s *odfStyle) string { return propOf(s, attr) })
}

// axis reads a value axis (a surface's z axis, of its altitudes, among
// them): its fixed bounds and major interval, its gridlines, whether it
// is logarithmic, whether its labels show, and its title.
func (r *odfChart) axis(a *xnode) chartAxis {
	style := a.at("style-name")
	out := chartAxis{deleted: r.prop("chart", style, "display-label") == "false", title: odfText(a.child("title"))}
	for _, g := range a.all("grid") {
		if cl := g.at("class"); cl == "" || cl == "major" {
			out.gridlines = true
		}
	}
	if f, ok := chartNumber(r.prop("chart", style, "minimum")); ok {
		out.min = &f
	}
	if f, ok := chartNumber(r.prop("chart", style, "maximum")); ok {
		out.max = &f
	}
	if f, ok := chartNumber(r.prop("chart", style, "interval-major")); ok && f > 0 {
		out.major = f
	}
	if r.prop("chart", style, "logarithmic") == "true" {
		out.logBase = 10
	}
	return out
}

// plot is a plot of kind, of a chart of class whose plot area is styled
// plotStyle: how its series stack, which way its bars run, its pie's
// hole and first angle, its radar's style and its labels.
func (r *odfChart) plot(kind, class, plotStyle string, secondary bool) chartPlot {
	p := chartPlot{kind: kind, secondary: secondary, grouping: "standard"}
	if kind == "bar" {
		p.grouping = "clustered"
	}
	prop := func(attr string) string { return r.prop("chart", plotStyle, attr) }
	switch {
	case prop("percentage") == "true":
		p.grouping = "percentStacked"
	case prop("stacked") == "true":
		p.grouping = "stacked"
	}
	p.horiz = (kind == "bar" || kind == "gantt") && prop("vertical") == "true"
	switch kind {
	case "pie", "doughnut":
		p.vary = true
		offset := 90.0
		if v, ok := chartNumber(prop("angle-offset")); ok {
			offset = v
		}
		p.firstAng = math.Mod(450-offset, 360)
		if kind == "doughnut" {
			p.hole = 0.5
			if v, ok := chartNumber(strings.TrimSuffix(prop("hole-size"), "%")); ok && v > 0 && v < 100 {
				p.hole = v / 100
			}
		}
	case "radar":
		p.radarStyle = "marker"
		if class == "filled-radar" {
			p.radarStyle = "filled"
		}
	}
	p.labels = r.labels(plotStyle)
	return p
}

// labels are what the data labels a chart style sets show.
func (r *odfChart) labels(style string) chartLabels {
	number := r.prop("chart", style, "data-label-number")
	return chartLabels{
		value:    number == "value" || number == "value-and-percentage",
		percent:  number == "percentage" || number == "value-and-percentage",
		category: r.prop("chart", style, "data-label-text") == "true",
	}
}

// series reads series s, the index'th of the chart, of plot p, over the
// chart's categories cats: its name, its values (a bubble series' y
// values, its own being its sizes), its x values, its colours and its
// markers.
func (r *odfChart) series(s *xnode, index int, p chartPlot, cats []string) chartSeries {
	style := s.at("style-name")
	domains := s.all("domain")
	var seqs [][]float64
	for _, d := range slices.Backward(domains) {
		seqs = append(seqs, r.numbers(d.at("cell-range-address")))
	}
	vals, column := r.values(s.at("values-cell-range-address"))
	sr := chartSeries{alpha: 1, points: map[int]string{}, cats: cats, vals: vals}
	sr.name = r.label(s.at("label-cell-address"), column)
	if sr.name == "" {
		sr.name = "Series" + strconv.Itoa(index+1)
	}
	switch p.kind {
	case "scatter":
		if len(seqs) > 0 {
			sr.xs = seqs[0]
		}
	case "bubble":
		sr.sizes, sr.vals = vals, nil
		switch len(seqs) {
		case 0:
		case 1:
			sr.vals = seqs[0]
		default:
			sr.xs, sr.vals = seqs[0], seqs[1]
		}
	}
	if (p.kind == "scatter" || p.kind == "bubble") && sr.xs == nil {
		sr.xs = make([]float64, len(sr.vals))
		for i := range sr.xs {
			sr.xs[i] = float64(i + 1)
		}
	}
	sr.color = r.color(style, p.kind)
	if sr.color == "" {
		sr.color = odfChartPalette[index%len(odfChartPalette)]
	}
	point := 0
	for _, d := range s.all("data-point") {
		n := repeat(d, "repeated", chartMaxPoints)
		col := r.color(d.at("style-name"), p.kind)
		for range n {
			if point >= chartMaxPoints {
				break
			}
			if col != "" {
				sr.points[point] = col
			}
			point++
		}
	}
	if p.vary {
		for i := range sr.vals {
			if _, ok := sr.points[i]; !ok {
				sr.points[i] = odfChartPalette[i%len(odfChartPalette)]
			}
		}
	}
	symbol := r.prop("chart", style, "symbol-type")
	sr.marker = (p.kind == "line" || p.kind == "scatter" || p.kind == "radar") && symbol != "" && symbol != "none"
	sr.noLine = r.prop("graphic", style, "stroke") == "none" || r.prop("chart", style, "stroke") == "none"
	return sr
}

// color is the colour a chart style paints a series or point of a plot
// of kind in: a line's stroke, anything else's fill; "" for none.
func (r *odfChart) color(style, kind string) string {
	attr := "fill-color"
	if kind == "line" || kind == "scatter" || kind == "radar" {
		attr = "stroke-color"
	}
	for _, family := range []string{"chart", "graphic"} {
		if v := ooxmlColor(r.prop(family, style, attr)); v != "" {
			return v
		}
	}
	return ""
}

// surfaceRows are the series a surface's series s, read as sr, stands
// for where its values range in the chart's own table spans more than
// one row and column: a series of each row, the values of the row's
// cells, each named by its place; nil for any other range.
func (r *odfChart) surfaceRows(s *xnode, sr chartSeries) []chartSeries {
	rows, ok := r.table.cellRows(s.at("values-cell-range-address"))
	if !ok || len(rows) < 2 || len(rows[0]) < 2 {
		return nil
	}
	out := make([]chartSeries, 0, min(len(rows), chartMaxSeries))
	for j := range min(len(rows), chartMaxSeries) {
		row := sr
		row.name, row.vals = strconv.Itoa(j+1), numbersOf(rows[j])
		out = append(out, row)
	}
	return out
}

// odfStockOrder is a stock plot's series, low, high and close with the
// open before them where it has one, in the order the renderer draws
// them: high, low and close, the open first.
func odfStockOrder(s []chartSeries) []chartSeries {
	switch {
	case len(s) >= 4:
		return append([]chartSeries{s[0], s[2], s[1], s[3]}, s[4:]...)
	case len(s) == 3:
		return []chartSeries{s[1], s[0], s[2]}
	}
	return s
}

// values are the numbers a series' values range holds, and the column
// of the chart's own table they were taken from by place, -1 for a
// range in that table.
func (r *odfChart) values(addr string) ([]float64, int) {
	if cells, ok := r.table.cells(addr); ok {
		return numbersOf(cells), -1
	}
	col := r.placedColumn()
	return numbersOf(r.table.columnCells(col)), col
}

// numbers are the numbers a range holds: its cells in the chart's own
// table, else the next column of it by place.
func (r *odfChart) numbers(addr string) []float64 {
	if cells, ok := r.table.cells(addr); ok {
		return numbersOf(cells)
	}
	return numbersOf(r.table.columnCells(r.placedColumn()))
}

// placedColumn is the column of the chart's own table the next sequence
// taken by place reads: a chart over a spreadsheet's cells names them,
// and its table holds their values a column each in the order its series
// read them, after a column of categories.
func (r *odfChart) placedColumn() int {
	r.placed++
	return r.placed
}

// texts are the texts a categories range holds, nil for a range outside
// the chart's own table.
func (r *odfChart) texts(addr string) []string {
	cells, ok := r.table.cells(addr)
	if !ok {
		return nil
	}
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = c.text
	}
	return out
}

// label is a series' name: the text of its label cell in the chart's
// own table, else the header of the column its values were taken from
// by place.
func (r *odfChart) label(addr string, column int) string {
	if cells, ok := r.table.cells(addr); ok && len(cells) > 0 {
		return cells[0].text
	}
	if column >= 0 && r.table.header > 0 {
		return r.table.at(0, column).text
	}
	return ""
}

// numbersOf are the values of cells, NaN where one has none.
func numbersOf(cells []odfCell) []float64 {
	out := make([]float64, len(cells))
	for i, c := range cells {
		out[i] = c.value
	}
	return out
}

// odfTable is a chart's own table: its name, its rows of cells, and how
// many of them head it.
type odfTable struct {
	name   string
	rows   [][]odfCell
	header int
}

// odfCell is a cell of a chart's own table: its text, and its value,
// NaN for none.
type odfCell struct {
	text  string
	value float64
}

// readODFTable reads a chart's own table, its repeated rows and columns
// as many times, within the points and columns a chart reads.
func readODFTable(t *xnode) odfTable {
	out := odfTable{name: t.at("name")}
	add := func(r *xnode) {
		cells := odfRowCells(r)
		for range repeat(r, "number-rows-repeated", chartMaxPoints) {
			if len(out.rows) > chartMaxPoints {
				return
			}
			out.rows = append(out.rows, cells)
		}
	}
	for _, k := range t.kids {
		switch k.name {
		case "table-header-rows":
			for _, r := range k.all("table-row") {
				add(r)
			}
			out.header = len(out.rows)
		case "table-row":
			add(k)
		case "table-rows", "table-row-group":
			for _, r := range k.all("table-row") {
				add(r)
			}
		}
	}
	return out
}

// odfRowCells are the cells of a row of a chart's own table.
func odfRowCells(r *xnode) []odfCell {
	var out []odfCell
	for _, k := range r.kids {
		if k.name != "table-cell" && k.name != "covered-table-cell" {
			continue
		}
		text, _ := cellText(k)
		v := chartValue(k.at("value"))
		for range repeat(k, "number-columns-repeated", odfChartMaxColumns) {
			if len(out) >= odfChartMaxColumns {
				return out
			}
			out = append(out, odfCell{text: text, value: v})
		}
	}
	return out
}

// at is the cell at row and col, an empty one outside the table.
func (t odfTable) at(row, col int) odfCell {
	if row < 0 || row >= len(t.rows) || col < 0 || col >= len(t.rows[row]) {
		return odfCell{value: math.NaN()}
	}
	return t.rows[row][col]
}

// column are the texts of column col of the rows under the header, nil
// for a table with no text in it.
func (t odfTable) column(col int) []string {
	cells := t.columnCells(col)
	out := make([]string, len(cells))
	written := false
	for i, c := range cells {
		out[i] = c.text
		written = written || c.text != ""
	}
	if !written {
		return nil
	}
	return out
}

// columnCells are the cells of column col of the rows under the header.
func (t odfTable) columnCells(col int) []odfCell {
	out := make([]odfCell, 0, max(0, len(t.rows)-t.header))
	for row := t.header; row < len(t.rows); row++ {
		out = append(out, t.at(row, col))
	}
	return out
}

// cells are the cells the ranges addr names (cellRows), in rows then
// columns.
func (t odfTable) cells(addr string) ([]odfCell, bool) {
	rows, ok := t.cellRows(addr)
	if !ok {
		return nil, false
	}
	var out []odfCell
	for _, row := range rows {
		out = append(out, row...)
	}
	return out, true
}

// cellRows are the cells the ranges addr names, each a table's name, a dot
// and a cell or two joined by a colon, the ranges apart by spaces: a
// row of cells for each row of each range, chartMaxPoints cells in all
// at most; false where a range names a table other than this one, or
// none parses.
func (t odfTable) cellRows(addr string) ([][]odfCell, bool) {
	ranges := strings.Fields(addr)
	if len(ranges) == 0 {
		return nil, false
	}
	var out [][]odfCell
	n := 0
	for _, rg := range ranges {
		from, to, ok := strings.Cut(rg, ":")
		if !ok {
			to = from
		}
		c0, r0, ok0 := t.cellRef(from)
		c1, r1, ok1 := t.cellRef(to)
		if !ok0 || !ok1 {
			return nil, false
		}
		for row := min(r0, r1); row <= max(r0, r1); row++ {
			var cells []odfCell
			for col := min(c0, c1); col <= max(c0, c1) && n < chartMaxPoints; col++ {
				cells = append(cells, t.at(row, col))
				n++
			}
			if len(cells) == 0 {
				return out, true
			}
			out = append(out, cells)
		}
	}
	return out, true
}

// cellRef is the column and row (from zero) a cell address of this
// table names (local-table.$B$2, or .B2 after a colon); false for a cell
// of another table, or no cell.
func (t odfTable) cellRef(ref string) (int, int, bool) {
	dot := strings.LastIndexByte(ref, '.')
	if dot < 0 {
		return 0, 0, false
	}
	if table := strings.Trim(strings.TrimPrefix(ref[:dot], "$"), "'"); table != "" && table != t.name {
		return 0, 0, false
	}
	col, row := cellRef(strings.ReplaceAll(ref[dot+1:], "$", ""))
	return col, row - 1, col >= 0
}
