package html

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// A DrawingML chart (c:chartSpace) is drawn from the values its parts
// cache, as an SVG drawing a page lays out as a picture. One renderer
// serves every format that carries such charts.

// The limits a chart is read within: its plots, series and points.
const (
	chartMaxPlots  = 16
	chartMaxSeries = 256
	chartMaxPoints = 4096
)

// chartFontPx is the size of a chart's labels, and chartTitlePx its
// title's.
const (
	chartFontPx  = 12
	chartTitlePx = 16
)

// chartSeries is one series of a chart: its name, its categories and
// values (NaN where it has none), its colour and opacity, and the
// colours of its points that set their own.
type chartSeries struct {
	name   string
	cats   []string
	vals   []float64
	color  string
	alpha  float64
	points map[int]string
	format string
	marker bool
	// xs are a scatter or bubble series' x values (by index where it
	// gives texts), sizes a bubble series' sizes, and noLine whether
	// its points are not joined.
	xs     []float64
	sizes  []float64
	noLine bool
	trends []chartTrend
	errors []chartErrors
}

// chartPlot is one plot of a chart's plot area: what kind of chart it
// draws, how its series stack, which way bars run, its series, the hole
// of a doughnut and its labels.
type chartPlot struct {
	kind     string
	grouping string
	horiz    bool
	series   []chartSeries
	vary     bool
	hole     float64
	firstAng float64
	labels   chartLabels
	// radarStyle is a radar's style: standard, marker or filled.
	radarStyle string
	// axIDs are the axes the plot is measured by, and secondary whether
	// one of them is the chart's secondary value axis.
	axIDs     []string
	secondary bool
	// n is the plot's element, for what only some kinds read.
	n *xnode
}

// chartLabels are what a plot's data labels show.
type chartLabels struct{ value, percent, category bool }

// chart is a chart read: its title, plots, legend position ("" for no
// legend), value axis, theme and date system.
type chart struct {
	// span joins a line over a point with no value, which otherwise
	// breaks it (dispBlanksAs span, rather than gap).
	span   bool
	title  string
	plots  []chartPlot
	legend string
	axis   chartAxis
	// catFormat is the format a date axis writes its categories, serial
	// dates, in; "" for categories written as they are.
	catFormat string
	// secondary is the value axis on the far side the plots on it are
	// measured by, nil for none.
	secondary *chartAxis
	// catTitle is the title of the category axis (a scatter's x axis),
	// and serTitle that of the series axis, "" for none.
	catTitle, serTitle string
	theme              ooxmlTheme
	// epoch is the day the chart's serial dates count from.
	epoch time.Time
}

// chartAxis is what a chart's value axis says: its bounds if it fixes
// them, its number format, whether it draws gridlines, whether it is
// deleted, and its title.
type chartAxis struct {
	min, max   *float64
	title      string
	format     string
	gridlines  bool
	deleted    bool
	catDeleted bool
	// onEdges puts the first and last categories' points on the plot's
	// edges (crossBetween midCat) rather than in their bands' middles.
	onEdges bool
	// logBase is the base of a logarithmic axis, 0 for a linear one.
	logBase float64
	// major is the step between its major units it sets, which a
	// surface's bands follow, 0 for none.
	major float64
}

// readChart reads the chart part root, colouring by theme.
func readChart(root *xnode, theme ooxmlTheme) chart {
	ch := root.child("chart")
	c := chart{theme: theme, epoch: time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)}
	if on(root.child("date1904")) {
		c.epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	c.title = chartTitle(ch)
	c.span = ch.child("dispBlanksAs").at("val") == "span"
	if l := ch.child("legend"); l != nil {
		c.legend = l.child("legendPos").at("val")
		if c.legend == "" {
			c.legend = "r"
		}
	}
	area := ch.child("plotArea")
	index := 0
	for _, k := range area.children() {
		if len(c.plots) >= chartMaxPlots || !strings.HasSuffix(k.name, "Chart") {
			continue
		}
		p := chartPlot{kind: strings.TrimSuffix(k.name, "Chart"), grouping: k.child("grouping").at("val"), n: k}
		p.horiz = k.child("barDir").at("val") == "bar"
		p.vary = on(k.child("varyColors"))
		if h, ok := chartNumber(k.child("holeSize").at("val")); ok && h >= 1 && h <= 90 {
			p.hole = h / 100
		} else if p.kind == "doughnut" {
			p.hole = 0.5
		}
		if a, ok := chartNumber(k.child("firstSliceAng").at("val")); ok && a >= 0 && a <= 360 {
			p.firstAng = a
		}
		p.labels = readLabels(k.child("dLbls"))
		p.radarStyle = k.child("radarStyle").at("val")
		for _, id := range k.all("axId") {
			p.axIDs = append(p.axIDs, id.at("val"))
		}
		for _, s := range k.all("ser") {
			if len(p.series) >= chartMaxSeries {
				break
			}
			p.series = append(p.series, c.readSeries(s, index, p))
			index++
		}
		c.plots = append(c.plots, p)
	}
	c.readAxes(area)
	return c
}

// on reports a CT_Boolean element set: present, its val not 0 or false.
func on(n *xnode) bool {
	if n == nil {
		return false
	}
	v := n.at("val")
	return v != "0" && v != "false"
}

func readLabels(d *xnode) chartLabels {
	return chartLabels{value: on(d.child("showVal")), percent: on(d.child("showPercent")), category: on(d.child("showCatName"))}
}

// readAxes reads the plot area's axes. Of its value axes the first on
// the near side (left, or bottom for horizontal bars; left or right for
// a scatter's y axis) is the primary, and the next one titled a
// scatter's x axis; another one is the secondary, which the plots
// naming it are measured by.
func (c *chart) readAxes(area *xnode) {
	c.serTitle = chartTitle(area.child("serAx"))
	vals := area.all("valAx")
	if len(vals) == 0 {
		c.readCategoryAxis(area)
		return
	}
	xy := slices.ContainsFunc(c.plots, func(p chartPlot) bool { return p.kind == "scatter" || p.kind == "bubble" })
	near := "b"
	if xy {
		near = "r"
	}
	first := 0
	for i, v := range vals {
		if pos := v.child("axPos").at("val"); pos == "l" || pos == near {
			first = i
			break
		}
	}
	c.axis = readAxis(vals[first])
	c.readCategoryAxis(area)
	for i, v := range vals {
		if i == first {
			continue
		}
		if xy && c.catTitle == "" {
			c.catTitle = chartTitle(v)
		}
		id := v.child("axId").at("val")
		for k := range c.plots {
			if slices.Contains(c.plots[k].axIDs, id) && c.plots[k].kind != "scatter" && c.plots[k].kind != "bubble" {
				c.plots[k].secondary = true
				if c.secondary == nil {
					a := readAxis(v)
					c.secondary = &a
				}
			}
		}
	}
}

// readCategoryAxis reads the category axis, a date axis among them:
// whether it is deleted, its title, and the format a date axis writes
// its dates in.
func (c *chart) readCategoryAxis(area *xnode) {
	cat := area.child("catAx")
	if d := area.child("dateAx"); d != nil {
		cat = d
		c.catFormat = d.child("numFmt").at("formatCode")
		if c.catFormat == "" {
			c.catFormat = "m/d/yyyy"
		}
	}
	c.axis.catDeleted = on(cat.child("delete"))
	c.catTitle = chartTitle(cat)
}

func readAxis(v *xnode) chartAxis {
	a := chartAxis{format: v.child("numFmt").at("formatCode"), gridlines: v.child("majorGridlines") != nil, deleted: on(v.child("delete")),
		onEdges: v.child("crossBetween").at("val") == "midCat", title: chartTitle(v)}
	if f, ok := chartNumber(v.child("scaling").child("min").at("val")); ok {
		a.min = &f
	}
	if f, ok := chartNumber(v.child("scaling").child("max").at("val")); ok {
		a.max = &f
	}
	if b, ok := chartNumber(v.child("scaling").child("logBase").at("val")); ok && b >= 2 && b <= 1000 {
		a.logBase = b
	}
	if m, ok := chartNumber(v.child("majorUnit").at("val")); ok && m > 0 {
		a.major = m
	}
	return a
}

// chartTitle is the text of a chart's or an axis's title: its rich
// text, else, for a title without text, nothing to say it with.
func chartTitle(ch *xnode) string {
	t := ch.child("title")
	if t == nil || on(ch.child("autoTitleDeleted")) && t.child("tx") == nil {
		return ""
	}
	return richText(t.child("tx").child("rich"))
}

// richText is the text of a DrawingML text body's runs, its paragraphs
// on lines of their own.
func richText(body *xnode) string {
	var lines []string
	for _, p := range body.all("p") {
		var b strings.Builder
		for _, r := range p.all("r") {
			b.WriteString(r.child("t").content())
		}
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n")
}

// readSeries reads series s, the index'th of the chart, of plot p.
func (c chart) readSeries(s *xnode, index int, p chartPlot) chartSeries {
	sr := chartSeries{alpha: 1, points: map[int]string{}}
	sr.name = strings.Join(cachedStrings(s.child("tx").child("strRef").child("strCache")), " ")
	if sr.name == "" {
		sr.name = s.child("tx").child("v").content()
	}
	if sr.name == "" {
		sr.name = "Series" + strconv.Itoa(index+1)
	}
	cat := s.child("cat")
	if cat == nil {
		cat = s.child("xVal")
	}
	sr.cats = cachedStrings(cat.child("strRef").child("strCache"))
	if sr.cats == nil {
		sr.cats = cachedStrings(cat.child("numRef").child("numCache"))
	}
	if sr.cats == nil {
		sr.cats = cachedStrings(cat.child("multiLvlStrRef").child("multiLvlStrCache").child("lvl"))
	}
	val := s.child("val")
	if val == nil {
		val = s.child("yVal")
	}
	cache := val.child("numRef").child("numCache")
	sr.vals = cachedNumbers(cache)
	sr.format = cache.child("formatCode").content()
	sr.color, sr.alpha = c.theme.drawingColor(fillOf(s.child("spPr"), p.kind))
	if sr.color == "" {
		sr.color = c.theme.accent(index)
	}
	for _, d := range s.all("dPt") {
		i, err := strconv.Atoi(d.child("idx").at("val"))
		if err != nil || i < 0 || i >= chartMaxPoints {
			continue
		}
		if col, _ := c.theme.drawingColor(fillOf(d.child("spPr"), p.kind)); col != "" {
			sr.points[i] = col
		}
	}
	m := s.child("marker").child("symbol").at("val")
	sr.marker = (p.kind == "line" || p.kind == "scatter" || p.kind == "radar") && m != "none"
	sr.noLine = s.child("spPr").child("ln").child("noFill") != nil
	if x := s.child("xVal"); x != nil {
		sr.xs = cachedNumbers(x.child("numRef").child("numCache"))
		if sr.xs == nil {
			sr.xs = make([]float64, len(sr.cats))
			for i := range sr.xs {
				sr.xs[i] = float64(i + 1)
			}
		}
	}
	sr.sizes = cachedNumbers(s.child("bubbleSize").child("numRef").child("numCache"))
	sr.trends = c.readTrends(s, sr.color)
	sr.errors = c.readErrors(s)
	return sr
}

// fillOf is the colour choice a shape's properties paint a series in:
// a line's stroke, anything else's fill.
func fillOf(sp *xnode, kind string) *xnode {
	if kind == "line" || kind == "scatter" || kind == "radar" {
		if f := sp.child("ln").child("solidFill"); f != nil {
			return f
		}
	}
	return sp.child("solidFill")
}

// cachedStrings are a cache's points as texts, by index; nil for no
// cache.
func cachedStrings(cache *xnode) []string {
	if cache == nil {
		return nil
	}
	n, _ := strconv.Atoi(cache.child("ptCount").at("val"))
	n = max(0, min(n, chartMaxPoints))
	out := make([]string, n)
	for _, pt := range cache.all("pt") {
		i, err := strconv.Atoi(pt.at("idx"))
		if err != nil || i < 0 || i >= chartMaxPoints {
			continue
		}
		for i >= len(out) {
			out = append(out, "")
		}
		out[i] = pt.child("v").content()
	}
	return out
}

// cachedNumbers are a cache's points as numbers, NaN where it has none;
// nil for no cache.
func cachedNumbers(cache *xnode) []float64 {
	texts := cachedStrings(cache)
	if texts == nil {
		return nil
	}
	out := make([]float64, len(texts))
	for i, t := range texts {
		out[i] = chartValue(t)
	}
	return out
}

// chartMaxValue bounds the magnitude of a value a chart draws, far past
// any a chart plots, within which its axes' arithmetic stays finite.
const chartMaxValue = 1e300

// chartNumber is the number s writes, false for none and for one past
// chartMaxValue, an infinity or NaN among them.
func chartNumber(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v, err == nil && math.Abs(v) <= chartMaxValue
}

// chartValue is the value a point writes, NaN for none (chartNumber).
func chartValue(s string) float64 {
	if v, ok := chartNumber(s); ok {
		return v
	}
	return math.NaN()
}

// chartSVG draws the chart part root, coloured by theme, w by h pixels.
func chartSVG(root *xnode, theme ooxmlTheme, w, h int) string {
	return readChart(root, theme).svg(w, h)
}

// svg draws the chart w by h pixels.
func (c chart) svg(w, h int) string {
	d := &chartDraw{c: c, w: float64(w), h: float64(h)}
	d.b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + strconv.Itoa(w) + `" height="` + strconv.Itoa(h) +
		`" viewBox="0 0 ` + strconv.Itoa(w) + " " + strconv.Itoa(h) + `" font-family="Calibri, sans-serif" font-size="` + strconv.Itoa(chartFontPx) + `">`)
	d.b.WriteString(`<rect width="` + strconv.Itoa(w) + `" height="` + strconv.Itoa(h) + `" fill="#ffffff" stroke="#d9d9d9"/>`)
	d.draw()
	d.b.WriteString("</svg>")
	return d.b.String()
}

// chartDraw draws one chart into an SVG drawing: what is left of the
// drawing for the plot (x, y, pw, ph) as the title and legend take
// their room.
type chartDraw struct {
	c             chart
	w, h          float64
	x, y, pw, ph  float64
	b             strings.Builder
	legendEntries []legendEntry
}

type legendEntry struct{ name, color string }

func (d *chartDraw) draw() {
	const pad = 8
	d.x, d.y, d.pw, d.ph = pad, pad, d.w-2*pad, d.h-2*pad
	d.title()
	d.legendEntries = d.entries()
	d.legendRoom()
	for _, p := range d.c.plots {
		switch p.kind {
		case "pie", "pie3D", "doughnut":
			d.pie(p)
		case "ofPie":
			d.ofPie(p)
		case "surface", "surface3D":
			d.surface(p)
			d.legend()
			return
		}
	}
	for _, p := range d.c.plots {
		switch p.kind {
		case "scatter", "bubble":
			d.xy()
		case "radar":
			d.radar(p)
		}
		if p.kind == "scatter" || p.kind == "bubble" || p.kind == "radar" {
			d.legend()
			return
		}
	}
	cartesian := false
	for _, p := range d.c.plots {
		switch p.kind {
		case "bar", "bar3D", "line", "line3D", "area", "area3D", "stock", "gantt":
			cartesian = true
		}
	}
	if cartesian {
		d.cartesian()
	}
	d.legend()
}

// title draws the chart's title, a line for each of its lines, at the
// top, and takes their room from the plot.
func (d *chartDraw) title() {
	if d.c.title == "" {
		return
	}
	d.text(float64(d.w/2), d.y+chartTitlePx, d.c.title, "middle", chartTitlePx, "#404040")
	lines := float64(strings.Count(d.c.title, "\n"))
	room := chartTitlePx + float64(lines*(chartTitlePx+2)) + 8
	d.y += room
	d.ph -= room
}

// entries are the legend's entries: each series, or each point of a
// single pie's or a plot that varies its colours by point.
func (d *chartDraw) entries() []legendEntry {
	if d.c.legend == "" {
		return nil
	}
	var out []legendEntry
	for _, p := range d.c.plots {
		if p.kind == "surface" || p.kind == "surface3D" {
			ticks, ok := surfaceTicks(p, d.c.axis)
			for k := 0; ok && k+1 < len(ticks); k++ {
				out = append(out, legendEntry{d.number(ticks[k], "") + "-" + d.number(ticks[k+1], ""), d.bandColor(p, k)})
			}
			continue
		}
		pie := p.kind == "pie" || p.kind == "pie3D" || p.kind == "doughnut" || p.kind == "ofPie"
		if (pie || p.vary) && len(p.series) == 1 {
			s := p.series[0]
			for i, cat := range s.cats {
				out = append(out, legendEntry{cat, d.pointColor(s, i, true)})
			}
			continue
		}
		for _, s := range p.series {
			out = append(out, legendEntry{s.name, s.color})
		}
	}
	return out
}

// pointColor is the colour of point i of series s: its own, else the
// theme's accent for the point where the plot varies colours by point,
// else the series'.
func (d *chartDraw) pointColor(s chartSeries, i int, vary bool) string {
	if c, ok := s.points[i]; ok {
		return c
	}
	if vary {
		return d.c.theme.accent(i)
	}
	return s.color
}

// legendRoom takes the legend's room from the plot's side it is on.
func (d *chartDraw) legendRoom() {
	if len(d.legendEntries) == 0 {
		return
	}
	switch d.c.legend {
	case "b", "t":
		room := float64(chartFontPx + 12)
		d.ph -= room
		if d.c.legend == "t" {
			d.y += room
		}
	default:
		widest := 0.0
		for _, e := range d.legendEntries {
			widest = max(widest, textWidth(e.name))
		}
		room := math.Min(widest+28, float64(d.pw/3))
		d.pw -= room
		if d.c.legend == "l" {
			d.x += room
		}
	}
}

// legend draws the legend's entries, a swatch and a name each.
func (d *chartDraw) legend() {
	if len(d.legendEntries) == 0 {
		return
	}
	row := float64(chartFontPx + 6)
	switch d.c.legend {
	case "b", "t":
		total := 0.0
		for _, e := range d.legendEntries {
			total += textWidth(e.name) + 24
		}
		x := float64((d.w - total) / 2)
		y := d.h - 8 - chartFontPx/2
		if d.c.legend == "t" {
			y = d.y - chartFontPx
		}
		for _, e := range d.legendEntries {
			d.swatch(x, y-4, e.color)
			d.text(x+12, y+4, e.name, "start", chartFontPx, "#595959")
			x += textWidth(e.name) + 24
		}
	default:
		x := d.x + d.pw + 12
		if d.c.legend == "l" {
			x = 8
		}
		y := d.y + float64(d.ph/2) - float64(float64(float64(len(d.legendEntries))*row)/2)
		for _, e := range d.legendEntries {
			d.swatch(x, y+float64(row/2)-4, e.color)
			d.text(x+12, y+float64(row/2)+4, e.name, "start", chartFontPx, "#595959")
			y += row
		}
	}
}

// chartBox is a rectangle of a chart's drawing.
type chartBox struct{ x, y, w, h float64 }

// plotBox is what the title and legend leave of the drawing.
func (d *chartDraw) plotBox() chartBox { return chartBox{d.x, d.y, d.pw, d.ph} }

// axisTitles are the titles of a plot's axes by the side of the plot
// they stand on, "" for none.
type axisTitles struct{ left, bottom, right, top string }

// axisTitleRoom is how much of the plot box an axis title takes.
const axisTitleRoom = chartFontPx + 6

// inset is what the titles leave of box b.
func (t axisTitles) inset(b chartBox) chartBox {
	if t.left != "" {
		b.x += axisTitleRoom
		b.w -= axisTitleRoom
	}
	if t.right != "" {
		b.w -= axisTitleRoom
	}
	if t.top != "" {
		b.y += axisTitleRoom
		b.h -= axisTitleRoom
	}
	if t.bottom != "" {
		b.h -= axisTitleRoom
	}
	return b
}

// axisTitles draws the titles in the room they take of box b, each
// centred on the side of the plot frame it stands by, those on the left
// and right turned to read upwards.
func (d *chartDraw) axisTitles(t axisTitles, b, frame chartBox) {
	midX, midY := frame.x+float64(frame.w/2), frame.y+float64(frame.h/2)
	if t.left != "" {
		d.turnedText(b.x+chartFontPx, midY, t.left)
	}
	if t.right != "" {
		d.turnedText(b.x+b.w-2, midY, t.right)
	}
	if t.top != "" {
		d.text(midX, b.y+chartFontPx, oneLine(t.top), "middle", chartFontPx, "#595959")
	}
	if t.bottom != "" {
		d.text(midX, b.y+b.h-3, oneLine(t.bottom), "middle", chartFontPx, "#595959")
	}
}

// turnedText writes s centred on x, y, turned a quarter to read upwards.
func (d *chartDraw) turnedText(x, y float64, s string) {
	d.b.WriteString(`<text x="` + f2(x) + `" y="` + f2(y) + `" transform="rotate(-90 ` + f2(x) + " " + f2(y) + `)" text-anchor="middle" font-size="` +
		strconv.Itoa(chartFontPx) + `" fill="#595959">` + esc(oneLine(s)) + "</text>")
}

func (d *chartDraw) swatch(x, y float64, col string) {
	d.b.WriteString(`<rect x="` + f2(x) + `" y="` + f2(y) + `" width="8" height="8" fill="` + col + `"/>`)
}

// text writes s at x, y anchored as anchor says, a line for each of its
// lines.
func (d *chartDraw) text(x, y float64, s, anchor string, size int, col string) {
	for i, line := range strings.Split(s, "\n") {
		d.b.WriteString(`<text x="` + f2(x) + `" y="` + f2(y+float64(i*(size+2))) + `" text-anchor="` + anchor + `" font-size="` + strconv.Itoa(size) +
			`" fill="` + col + `">` + esc(line) + "</text>")
	}
}

// textWidth is about how wide s is at the chart's label size.
func textWidth(s string) float64 { return float64(float64(float64(len([]rune(s)))*chartFontPx) * 0.55) }

func f2(v float64) string {
	return strconv.FormatFloat(float64(math.Round(float64(v*100))/100), 'f', -1, 64)
}

// pie draws a pie's or doughnut's first series, from firstSliceAng
// clockwise from the top, with its labels.
func (d *chartDraw) pie(p chartPlot) {
	if len(p.series) == 0 {
		return
	}
	s := p.series[0]
	total := 0.0
	for _, v := range s.vals {
		if v > 0 {
			total += v
		}
	}
	if total <= 0 {
		return
	}
	cx, cy := d.x+float64(d.pw/2), d.y+float64(d.ph/2)
	r := float64(math.Min(d.pw, d.ph)/2) - 4
	inner := float64(r * p.hole)
	at := float64(float64(p.firstAng*math.Pi) / 180)
	for i, v := range s.vals {
		if !(v > 0) {
			continue
		}
		sweep := float64(float64(v/total*2) * math.Pi)
		d.slice(cx, cy, r, inner, at, at+sweep, d.pointColor(s, i, p.vary || len(s.points) == 0))
		if p.labels.value || p.labels.percent || p.labels.category {
			mid := at + float64(sweep/2)
			lr := float64((r + inner) / 2)
			if inner == 0 {
				lr = float64(r * 0.65)
			}
			var parts []string
			if p.labels.category && i < len(s.cats) {
				parts = append(parts, s.cats[i])
			}
			if p.labels.value {
				parts = append(parts, d.number(v, s.format))
			}
			if p.labels.percent {
				parts = append(parts, strconv.Itoa(int(math.Round(float64(v/total*100))))+"%")
			}
			d.text(cx+float64(lr*gomath.Sin(mid)), cy-float64(lr*gomath.Cos(mid))+4, strings.Join(parts, "\n"), "middle", chartFontPx, "#ffffff")
		}
		at += sweep
	}
}

// slice draws a ring slice (a pie slice where inner is 0) from angle a0
// to a1, clockwise from the top.
func (d *chartDraw) slice(cx, cy, r, inner, a0, a1 float64, col string) {
	pt := func(rad, a float64) string {
		return f2(cx+float64(rad*gomath.Sin(a))) + " " + f2(cy-float64(rad*gomath.Cos(a)))
	}
	large := "0"
	if a1-a0 > math.Pi {
		large = "1"
	}
	if a1-a0 >= 2*math.Pi-1e-9 {
		ring := "M" + f2(cx-r) + " " + f2(cy) + "A" + f2(r) + " " + f2(r) + " 0 1 1 " + f2(cx+r) + " " + f2(cy) + "A" + f2(r) + " " + f2(r) + " 0 1 1 " + f2(cx-r) + " " + f2(cy) + "Z"
		if inner > 0 {
			ring += "M" + f2(cx-inner) + " " + f2(cy) + "A" + f2(inner) + " " + f2(inner) + " 0 1 0 " + f2(cx+inner) + " " + f2(cy) + "A" + f2(inner) + " " + f2(inner) + " 0 1 0 " + f2(cx-inner) + " " + f2(cy) + "Z"
		}
		d.b.WriteString(`<path d="` + ring + `" fill="` + col + `" fill-rule="evenodd"/>`)
		return
	}
	path := "M" + pt(r, a0) + "A" + f2(r) + " " + f2(r) + " 0 " + large + " 1 " + pt(r, a1)
	if inner > 0 {
		path += "L" + pt(inner, a1) + "A" + f2(inner) + " " + f2(inner) + " 0 " + large + " 0 " + pt(inner, a0) + "Z"
	} else {
		path += "L" + f2(cx) + " " + f2(cy) + "Z"
	}
	d.b.WriteString(`<path d="` + path + `" fill="` + col + `" stroke="#ffffff" stroke-width="1"/>`)
}

// number writes v in format, the value axis's when the series has none.
func (d *chartDraw) number(v float64, format string) string {
	if format == "" {
		format = d.c.axis.format
	}
	return parseNumFormat(format, nil).number(v, d.c.epoch).text
}

// axisNumber writes v as axis a labels it.
func (d *chartDraw) axisNumber(v float64, a chartAxis) string {
	return parseNumFormat(a.format, nil).number(v, d.c.epoch).text
}

// cartesian draws the bar, line and area plots over shared axes: the
// primary value axis on the near side, and the secondary, if plots are
// measured by it, on the far side, its labels there and no gridlines.
func (d *chartDraw) cartesian() {
	ncats, horiz := 0, false
	var cats []string
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, p := range d.c.plots {
		if p.kind == "bar" || p.kind == "bar3D" || p.kind == "gantt" {
			horiz = horiz || p.horiz
		}
		for _, s := range p.series {
			if len(s.vals) > ncats {
				ncats, cats = len(s.vals), s.cats
			}
		}
		side := 0
		if p.secondary {
			side = 1
		}
		plo, phi := plotRange(p)
		lo[side], hi[side] = math.Min(lo[side], plo), math.Max(hi[side], phi)
	}
	if ncats == 0 || math.IsInf(lo[0], 0) && math.IsInf(lo[1], 0) {
		return
	}
	ncats = categoryCount(d.c.plots, ncats)
	axes := [2]*chartAxis{&d.c.axis, d.c.secondary}
	var ticks [2][]float64
	var labelW [2]float64
	for side, a := range axes {
		if a == nil || math.IsInf(lo[side], 0) {
			continue
		}
		l, h := math.Min(lo[side], 0), math.Max(hi[side], 0)
		if a.logBase > 0 {
			l, h = lo[side], hi[side]
		}
		if a.min != nil {
			l = *a.min
		}
		if a.max != nil {
			h = *a.max
		}
		if a.logBase > 0 {
			ticks[side] = logTicks(l, h, a.logBase)
		} else {
			ticks[side] = niceTicks(l, h)
		}
		if !a.deleted {
			for _, t := range ticks[side] {
				labelW[side] = math.Max(labelW[side], textWidth(d.axisNumber(t, *a)))
			}
		}
	}
	if ticks[0] == nil {
		ticks[0], axes[0] = ticks[1], axes[1]
		ticks[1], axes[1], labelW[0], labelW[1] = nil, nil, labelW[1], 0
	}
	catH := float64(chartFontPx + 6)
	if d.c.axis.catDeleted {
		catH = 0
	}
	titles := axisTitles{left: axes[0].title, bottom: d.c.catTitle}
	if ticks[1] != nil {
		titles.right = axes[1].title
	}
	if horiz {
		titles = axisTitles{left: titles.bottom, bottom: titles.left, top: titles.right}
	}
	box := d.plotBox()
	in := titles.inset(box)
	frame := chartAxes{x: in.x, y: in.y, w: in.w, h: in.h, n: ncats, horiz: horiz, onEdges: d.c.axis.onEdges && !horiz}
	if horiz {
		catW := 0.0
		for _, c := range cats {
			catW = math.Max(catW, textWidth(c))
		}
		frame.x += catW + 6
		frame.w -= catW + 6
		frame.h -= float64(chartFontPx + 6)
		if ticks[1] != nil {
			frame.y += float64(chartFontPx + 6)
			frame.h -= float64(chartFontPx + 6)
		}
	} else {
		frame.x += labelW[0] + 6
		frame.w -= labelW[0] + 6
		frame.h -= catH
		if ticks[1] != nil {
			frame.w -= labelW[1] + 6
		}
	}
	if frame.w <= 0 || frame.h <= 0 {
		return
	}
	d.axisTitles(titles, box, chartBox{frame.x, frame.y, frame.w, frame.h})
	var frames [2]*chartAxes
	for side := range frames {
		if ticks[side] == nil {
			continue
		}
		f := frame
		f.lo, f.hi = ticks[side][0], ticks[side][len(ticks[side])-1]
		f.logBase = axes[side].logBase
		frames[side] = &f
	}
	d.grid(frames[0], ticks[0], cats, *axes[0])
	if frames[1] != nil {
		d.farLabels(frames[1], ticks[1], *axes[1])
	}
	frameOf := func(p chartPlot) *chartAxes {
		if p.secondary && frames[1] != nil {
			return frames[1]
		}
		return frames[0]
	}
	for _, p := range d.c.plots {
		switch p.kind {
		case "area", "area3D":
			d.areas(frameOf(p), p)
		}
	}
	for _, p := range d.c.plots {
		switch p.kind {
		case "bar", "bar3D":
			d.bars(frameOf(p), p)
			d.categoryTrends(frameOf(p), p)
		case "gantt":
			d.gantt(frameOf(p), p)
		}
	}
	for _, p := range d.c.plots {
		switch p.kind {
		case "line", "line3D":
			d.lines(frameOf(p), p)
			d.categoryTrends(frameOf(p), p)
		case "stock":
			d.stock(frameOf(p), p)
		}
	}
	d.b.WriteString(`<line x1="` + f2(frame.x) + `" y1="` + f2(frame.y+frame.h) + `" x2="` + f2(frame.x+frame.w) + `" y2="` + f2(frame.y+frame.h) + `" stroke="#bfbfbf"/>`)
}

// categoryCount is how many categories a cartesian chart's plots of n
// categories span, widened for as far as their trendlines reach, within
// chartMaxPoints.
func categoryCount(plots []chartPlot, n int) int {
	for _, p := range plots {
		for _, s := range p.series {
			for _, t := range s.trends {
				n = max(n, min(len(s.vals)+int(math.Ceil(math.Min(t.forward, chartMaxPoints))), chartMaxPoints))
			}
		}
	}
	return n
}

// farLabels writes a secondary value axis's labels on the plot's far
// side: the right, or the top for horizontal bars.
func (d *chartDraw) farLabels(a *chartAxes, ticks []float64, axis chartAxis) {
	if axis.deleted {
		return
	}
	for _, t := range ticks {
		p := a.valuePos(t)
		if a.horiz {
			d.text(p, a.y-6, d.axisNumber(t, axis), "middle", chartFontPx, "#595959")
			continue
		}
		d.text(a.x+a.w+6, p+4, d.axisNumber(t, axis), "start", chartFontPx, "#595959")
	}
}

// plotRange is the least and most a plot reaches, its error bars
// included, stacked plots by their stacks and a percent stacked one 0
// to 1.
func plotRange(p chartPlot) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	switch p.grouping {
	case "percentStacked":
		return 0, 1
	case "stacked":
		n := 0
		for _, s := range p.series {
			n = max(n, len(s.vals))
		}
		for i := range n {
			pos, neg := 0.0, 0.0
			for _, s := range p.series {
				if i < len(s.vals) && !math.IsNaN(s.vals[i]) {
					if s.vals[i] >= 0 {
						pos += s.vals[i]
					} else {
						neg += s.vals[i]
					}
				}
			}
			lo, hi = math.Min(lo, neg), math.Max(hi, pos)
		}
		return lo, hi
	}
	for _, s := range p.series {
		for i, v := range s.vals {
			if math.IsNaN(v) {
				continue
			}
			lo, hi = math.Min(lo, v), math.Max(hi, v)
			for _, e := range s.errors {
				if e.dir != "y" {
					continue
				}
				if elo, ehi, _ := e.span(s.vals, i, v); !math.IsNaN(elo) {
					lo, hi = math.Min(lo, elo), math.Max(hi, ehi)
				}
			}
		}
	}
	return lo, hi
}

// chartMaxTicks bounds the ticks of a value axis, and the bands of a
// surface.
const chartMaxTicks = 50

// niceTicks are the value axis's ticks from below lo to above hi in
// steps of 1, 2 or 5 times a power of ten, about five of them.
func niceTicks(lo, hi float64) []float64 {
	lo, hi = clampValue(lo), clampValue(hi)
	if hi <= lo {
		hi = lo + 1
	}
	raw := float64((hi - lo) / 5)
	mag := gomath.Pow(10, math.Floor(gomath.Log10(raw)))
	step := mag
	for _, m := range []float64{1, 2, 5, 10} {
		if raw <= float64(m*mag) {
			step = float64(m * mag)
			break
		}
	}
	start := float64(math.Floor(lo/step) * step)
	var out []float64
	for v := start; v <= hi+float64(step*1e-9) && len(out) < chartMaxTicks; v += step {
		out = append(out, float64(math.Round(v/step)*step))
	}
	if out[len(out)-1] < hi {
		out = append(out, out[len(out)-1]+step)
	}
	return out
}

// clampValue is v within chartMaxValue, 0 for NaN.
func clampValue(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return math.Max(-chartMaxValue, math.Min(v, chartMaxValue))
}

// logTicks are a logarithmic axis's ticks: the powers of base from at
// or below lo to at or above hi, lo taken as 1 when it is not above 0.
func logTicks(lo, hi, base float64) []float64 {
	if !(lo > 0) {
		lo = 1
	}
	hi = math.Max(hi, lo)
	e0 := math.Floor(gomath.Log(lo)/gomath.Log(base) + 1e-9)
	e1 := math.Ceil(gomath.Log(hi)/gomath.Log(base) - 1e-9)
	if e1 <= e0 {
		e1 = e0 + 1
	}
	var out []float64
	for e := e0; e <= e1 && len(out) < 64; e++ {
		out = append(out, gomath.Pow(base, e))
	}
	return out
}

// chartAxes is a cartesian plot's frame: where it lies, the values its
// value axis runs from and to, how many categories it has, and whether
// its categories run down rather than across.
type chartAxes struct {
	x, y, w, h float64
	lo, hi     float64
	n          int
	horiz      bool
	onEdges    bool
	logBase    float64
}

// valuePos is where value v lies along the value axis: up from the
// bottom, or right from the left for horizontal bars.
func (a *chartAxes) valuePos(v float64) float64 {
	f := (v - a.lo) / (a.hi - a.lo)
	if a.logBase > 0 {
		f = (gomath.Log(math.Max(v, a.lo)) - gomath.Log(a.lo)) / (gomath.Log(a.hi) - gomath.Log(a.lo))
	}
	if a.horiz {
		return a.x + float64(f*a.w)
	}
	return a.y + a.h - float64(f*a.h)
}

// band is where category i's band starts and how wide it is, the
// first category at the left, or at the bottom for horizontal bars.
func (a *chartAxes) band(i int) (float64, float64) {
	if a.horiz {
		size := a.h / float64(a.n)
		return a.y + float64(float64(a.n-1-i)*size), size
	}
	size := a.w / float64(a.n)
	return a.x + float64(float64(i)*size), size
}

// point is where category i's point of a line or area lies along the
// category axis: its band's middle, or, on an axis that puts them on
// its edges, evenly from edge to edge.
func (a *chartAxes) point(i int) float64 {
	if a.onEdges && a.n > 1 {
		return a.x + float64(float64(i)*a.w)/float64(a.n-1)
	}
	at, size := a.band(i)
	return at + float64(size/2)
}

// grid draws the gridlines, the value labels and the category labels.
func (d *chartDraw) grid(a *chartAxes, ticks []float64, cats []string, axis chartAxis) {
	for _, t := range ticks {
		p := a.valuePos(t)
		label := d.axisNumber(t, axis)
		if a.horiz {
			if axis.gridlines {
				d.b.WriteString(`<line x1="` + f2(p) + `" y1="` + f2(a.y) + `" x2="` + f2(p) + `" y2="` + f2(a.y+a.h) + `" stroke="#d9d9d9"/>`)
			}
			if !axis.deleted {
				d.text(p, a.y+a.h+chartFontPx+2, label, "middle", chartFontPx, "#595959")
			}
			continue
		}
		if axis.gridlines {
			d.b.WriteString(`<line x1="` + f2(a.x) + `" y1="` + f2(p) + `" x2="` + f2(a.x+a.w) + `" y2="` + f2(p) + `" stroke="#d9d9d9"/>`)
		}
		if !axis.deleted {
			d.text(a.x-6, p+4, label, "end", chartFontPx, "#595959")
		}
	}
	if d.c.axis.catDeleted {
		return
	}
	for i := range a.n {
		if i >= len(cats) {
			break
		}
		label := d.category(cats[i])
		if a.horiz {
			at, size := a.band(i)
			d.text(a.x-6, at+float64(size/2)+4, label, "end", chartFontPx, "#595959")
			continue
		}
		d.text(a.point(i), a.y+a.h+chartFontPx+2, label, "middle", chartFontPx, "#595959")
	}
}

// category is a category's label: a date axis's serial date in its
// format, any other category as it is.
func (d *chartDraw) category(c string) string {
	if d.c.catFormat == "" {
		return c
	}
	v, ok := chartNumber(c)
	if !ok {
		return c
	}
	return parseNumFormat(d.c.catFormat, nil).number(v, d.c.epoch).text
}

// bars draws a bar plot's series: side by side, or stacked.
func (d *chartDraw) bars(a *chartAxes, p chartPlot) {
	stacked := p.grouping == "stacked" || p.grouping == "percentStacked"
	n := len(p.series)
	if n == 0 {
		return
	}
	var errs []func()
	defer func() {
		for _, e := range errs {
			e()
		}
	}()
	for i := range a.n {
		at, size := a.band(i)
		inner := float64(size * 0.7)
		start := at + float64((size-inner)/2)
		pos, neg, total := 0.0, 0.0, 0.0
		if p.grouping == "percentStacked" {
			for _, s := range p.series {
				if i < len(s.vals) && !math.IsNaN(s.vals[i]) {
					total += math.Abs(s.vals[i])
				}
			}
		}
		for k, s := range p.series {
			if i >= len(s.vals) || math.IsNaN(s.vals[i]) {
				continue
			}
			v := s.vals[i]
			if total > 0 {
				v /= total
			}
			base := 0.0
			if stacked {
				if v >= 0 {
					base, pos = pos, pos+v
				} else {
					base, neg = neg, neg+v
				}
			}
			off, thick := start, inner
			if !stacked {
				thick = inner / float64(n)
				off = start + float64(float64(k)*thick)
			}
			v0, v1 := a.valuePos(base), a.valuePos(base+v)
			errs = append(errs, func() { d.valueErrors(a, s, i, base+v, off+float64(thick/2)) })
			col := d.pointColor(s, i, p.vary && n == 1)
			if a.horiz {
				d.rect(math.Min(v0, v1), off, math.Abs(v1-v0), thick, col, s.alpha)
			} else {
				d.rect(off, math.Min(v0, v1), thick, math.Abs(v1-v0), col, s.alpha)
			}
			if p.labels.value {
				if a.horiz {
					d.text(math.Max(v0, v1)+3, off+float64(thick/2)+4, d.number(s.vals[i], s.format), "start", chartFontPx, "#404040")
				} else {
					d.text(off+float64(thick/2), math.Min(v0, v1)-3, d.number(s.vals[i], s.format), "middle", chartFontPx, "#404040")
				}
			}
		}
	}
}

// gantt draws a Gantt plot: its series in pairs of starts and ends, the
// last series left over where they are odd, and for each category of
// each pair side by side a bar from its start to its end, in the start
// series' colour where it ends at or after its start, else in the end
// series'.
func (d *chartDraw) gantt(a *chartAxes, p chartPlot) {
	pairs := len(p.series) / 2
	if pairs == 0 {
		return
	}
	for i := range a.n {
		at, size := a.band(i)
		thick := float64(size*0.7) / float64(pairs)
		for k := range pairs {
			from, to := p.series[2*k], p.series[2*k+1]
			if i >= len(from.vals) || i >= len(to.vals) || math.IsNaN(from.vals[i]) || math.IsNaN(to.vals[i]) {
				continue
			}
			start, end := from.vals[i], to.vals[i]
			s := from
			if end < start {
				s = to
			}
			col := d.pointColor(s, i, false)
			off := at + float64(size*0.15) + float64(float64(k)*thick)
			v0, v1 := a.valuePos(start), a.valuePos(end)
			if a.horiz {
				d.rect(math.Min(v0, v1), off, math.Abs(v1-v0), thick, col, s.alpha)
			} else {
				d.rect(off, math.Min(v0, v1), thick, math.Abs(v1-v0), col, s.alpha)
			}
		}
	}
}

func (d *chartDraw) rect(x, y, w, h float64, col string, alpha float64) {
	d.b.WriteString(`<rect x="` + f2(x) + `" y="` + f2(y) + `" width="` + f2(w) + `" height="` + f2(h) + `" fill="` + col + `"`)
	if alpha < 1 {
		d.b.WriteString(` fill-opacity="` + f2(alpha) + `"`)
	}
	d.b.WriteString("/>")
}

// stacks are the tops each series of a plot reaches at each category,
// stacked as the plot stacks, and the bottoms it starts from.
func stacks(p chartPlot, n int) (tops, bottoms [][]float64) {
	tops, bottoms = make([][]float64, len(p.series)), make([][]float64, len(p.series))
	run := make([]float64, n)
	totals := make([]float64, n)
	if p.grouping == "percentStacked" {
		for _, s := range p.series {
			for i := range min(n, len(s.vals)) {
				if !math.IsNaN(s.vals[i]) {
					totals[i] += math.Abs(s.vals[i])
				}
			}
		}
	}
	for k, s := range p.series {
		tops[k], bottoms[k] = make([]float64, n), make([]float64, n)
		for i := range n {
			v := math.NaN()
			if i < len(s.vals) {
				v = s.vals[i]
			}
			if totals[i] > 0 {
				v /= totals[i]
			}
			if p.grouping == "stacked" || p.grouping == "percentStacked" {
				bottoms[k][i] = run[i]
				if !math.IsNaN(v) {
					run[i] += v
				}
				tops[k][i] = run[i]
				continue
			}
			tops[k][i] = v
		}
	}
	return tops, bottoms
}

// categoryTrends draws the trendlines of a category plot's series,
// category i's x being i+1 as Excel counts it.
func (d *chartDraw) categoryTrends(a *chartAxes, p chartPlot) {
	for _, s := range p.series {
		if len(s.trends) == 0 {
			continue
		}
		xs := make([]float64, len(s.vals))
		for i := range xs {
			xs[i] = float64(i + 1)
		}
		d.trends(s, xs, func(x, y float64) (float64, float64, bool) {
			if a.n <= 0 || y < a.lo || y > a.hi {
				return 0, 0, false
			}
			_, size := a.band(0)
			pos := a.point(0) + float64((x-1)*size)
			if a.onEdges && a.n > 1 {
				pos = a.x + float64((x-1)*a.w)/float64(a.n-1)
			}
			if a.horiz {
				at, sz := a.band(0)
				return a.valuePos(y), at + float64(sz/2) - float64((x-1)*sz), true
			}
			return pos, a.valuePos(y), true
		})
	}
}

// lines draws a line plot's series, a point in each category, with
// its markers; a point with no value breaks the line, unless the chart
// spans blanks.
func (d *chartDraw) lines(a *chartAxes, p chartPlot) {
	tops, _ := stacks(p, a.n)
	for k, s := range p.series {
		var runs [][]string
		var run []string
		for i, v := range tops[k] {
			if math.IsNaN(v) {
				if !d.c.span && len(run) > 0 {
					runs, run = append(runs, run), nil
				}
				continue
			}
			run = append(run, f2(a.point(i))+","+f2(a.valuePos(v)))
		}
		if len(run) > 0 {
			runs = append(runs, run)
		}
		for i, v := range tops[k] {
			if !math.IsNaN(v) {
				d.valueErrors(a, s, i, v, a.point(i))
			}
		}
		for _, pts := range runs {
			d.b.WriteString(`<polyline points="` + strings.Join(pts, " ") + `" fill="none" stroke="` + s.color + `" stroke-width="2.25"/>`)
			if !s.marker {
				continue
			}
			for _, pt := range pts {
				x, y, _ := strings.Cut(pt, ",")
				d.b.WriteString(`<circle cx="` + x + `" cy="` + y + `" r="3" fill="` + s.color + `"/>`)
			}
		}
	}
}

// areas draws an area plot's series, each down to the series under it
// or to the axis.
func (d *chartDraw) areas(a *chartAxes, p chartPlot) {
	tops, bottoms := stacks(p, a.n)
	for k, s := range p.series {
		var up, down []string
		for i := range a.n {
			v := tops[k][i]
			if math.IsNaN(v) {
				v = bottoms[k][i]
			}
			x := a.point(i)
			up = append(up, f2(x)+","+f2(a.valuePos(v)))
			down = append([]string{f2(x) + "," + f2(a.valuePos(bottoms[k][i]))}, down...)
		}
		d.b.WriteString(`<polygon points="` + strings.Join(append(up, down...), " ") + `" fill="` + s.color + `"`)
		if s.alpha < 1 {
			d.b.WriteString(` fill-opacity="` + f2(s.alpha) + `"`)
		}
		d.b.WriteString("/>")
	}
}

// xy draws the scatter and bubble plots over two value axes, the x axis
// widened to show how far trendlines reach: each
// point at its x and y, joined unless its series has no line, a bubble
// a circle whose area stands for its size, the axes reaching past the
// bubbles' centres for the bubbles to show whole.
func (d *chartDraw) xy() {
	xlo, xhi, ylo, yhi := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	maxSize := 0.0
	for _, p := range d.c.plots {
		if p.kind != "scatter" && p.kind != "bubble" {
			continue
		}
		for _, s := range p.series {
			for i, y := range s.vals {
				if i >= len(s.xs) || math.IsNaN(y) || math.IsNaN(s.xs[i]) {
					continue
				}
				xlo, xhi = math.Min(xlo, s.xs[i]), math.Max(xhi, s.xs[i])
				ylo, yhi = math.Min(ylo, y), math.Max(yhi, y)
				for _, e := range s.errors {
					vals, v := s.vals, y
					if e.dir == "x" {
						vals, v = s.xs, s.xs[i]
					}
					elo, ehi, _ := e.span(vals, i, v)
					switch {
					case math.IsNaN(elo):
					case e.dir == "x":
						xlo, xhi = math.Min(xlo, elo), math.Max(xhi, ehi)
					default:
						ylo, yhi = math.Min(ylo, elo), math.Max(yhi, ehi)
					}
				}
				if i < len(s.sizes) && !math.IsNaN(s.sizes[i]) {
					maxSize = math.Max(maxSize, math.Abs(s.sizes[i]))
				}
			}
		}
	}
	if math.IsInf(xlo, 0) {
		return
	}
	for _, p := range d.c.plots {
		if p.kind != "scatter" {
			continue
		}
		for _, s := range p.series {
			for _, t := range s.trends {
				xlo, xhi = xlo-t.backward, xhi+t.forward
			}
		}
	}
	if maxSize > 0 {
		xhi += float64((xhi - math.Min(xlo, 0)) * 0.15)
		yhi += float64((yhi - math.Min(ylo, 0)) * 0.15)
	}
	xt, yt := niceTicks(math.Min(xlo, 0), xhi), niceTicks(math.Min(ylo, 0), yhi)
	if d.c.axis.min != nil || d.c.axis.max != nil {
		lo, hi := yt[0], yt[len(yt)-1]
		if d.c.axis.min != nil {
			lo = *d.c.axis.min
		}
		if d.c.axis.max != nil {
			hi = *d.c.axis.max
		}
		yt = niceTicks(lo, hi)
	}
	labelW := 0.0
	for _, t := range yt {
		labelW = math.Max(labelW, textWidth(d.number(t, "")))
	}
	titles := axisTitles{left: d.c.axis.title, bottom: d.c.catTitle}
	box := d.plotBox()
	in := titles.inset(box)
	x0, y0 := in.x+labelW+6, in.y
	w, h := in.w-labelW-6, in.h-float64(chartFontPx+6)
	if w <= 0 || h <= 0 {
		return
	}
	d.axisTitles(titles, box, chartBox{x0, y0, w, h})
	px := func(v float64) float64 { return x0 + float64((v-xt[0])/(xt[len(xt)-1]-xt[0])*w) }
	py := func(v float64) float64 { return y0 + h - float64((v-yt[0])/(yt[len(yt)-1]-yt[0])*h) }
	for _, t := range yt {
		if d.c.axis.gridlines {
			d.b.WriteString(`<line x1="` + f2(x0) + `" y1="` + f2(py(t)) + `" x2="` + f2(x0+w) + `" y2="` + f2(py(t)) + `" stroke="#d9d9d9"/>`)
		}
		d.text(x0-6, py(t)+4, d.number(t, ""), "end", chartFontPx, "#595959")
	}
	for _, t := range xt {
		d.text(px(t), y0+h+chartFontPx+2, generalNumber(t), "middle", chartFontPx, "#595959")
	}
	d.b.WriteString(`<line x1="` + f2(x0) + `" y1="` + f2(y0+h) + `" x2="` + f2(x0+w) + `" y2="` + f2(y0+h) + `" stroke="#bfbfbf"/>`)
	maxR := float64(math.Min(w, h) / 8)
	for _, p := range d.c.plots {
		for _, s := range p.series {
			var pts []string
			for i, y := range s.vals {
				if i >= len(s.xs) || math.IsNaN(y) || math.IsNaN(s.xs[i]) {
					continue
				}
				x, yy := px(s.xs[i]), py(y)
				switch p.kind {
				case "bubble":
					if i < len(s.sizes) && maxSize > 0 && s.sizes[i] > 0 {
						r := float64(maxR * math.Sqrt(s.sizes[i]/maxSize))
						d.b.WriteString(`<circle cx="` + f2(x) + `" cy="` + f2(yy) + `" r="` + f2(r) + `" fill="` + d.pointColor(s, i, p.vary) + `" fill-opacity="0.75"/>`)
					}
				case "scatter":
					pts = append(pts, f2(x)+","+f2(yy))
					d.pointErrors(s, i, s.xs[i], y, px, py)
				}
			}
			if p.kind == "scatter" {
				d.trends(s, s.xs, func(x, y float64) (float64, float64, bool) {
					if x < xt[0] || x > xt[len(xt)-1] || y < yt[0] || y > yt[len(yt)-1] {
						return 0, 0, false
					}
					return px(x), py(y), true
				})
			}
			if p.kind != "scatter" || len(pts) == 0 {
				continue
			}
			if !s.noLine {
				d.b.WriteString(`<polyline points="` + strings.Join(pts, " ") + `" fill="none" stroke="` + s.color + `" stroke-width="2.25"/>`)
			}
			if s.marker || s.noLine {
				for _, pt := range pts {
					x, y, _ := strings.Cut(pt, ",")
					d.b.WriteString(`<circle cx="` + x + `" cy="` + y + `" r="3.5" fill="` + s.color + `"/>`)
				}
			}
		}
	}
}

// radar draws a radar plot: a spoke for each category round from the
// top, its value rings, and each series' polygon, filled for a filled
// radar.
func (d *chartDraw) radar(p chartPlot) {
	n := 0
	var cats []string
	hi := math.Inf(-1)
	for _, s := range p.series {
		if len(s.vals) > n {
			n, cats = len(s.vals), s.cats
		}
		for _, v := range s.vals {
			if !math.IsNaN(v) {
				hi = math.Max(hi, v)
			}
		}
	}
	if n < 3 || math.IsInf(hi, 0) {
		return
	}
	ticks := niceTicks(0, hi)
	top := ticks[len(ticks)-1]
	titles := axisTitles{left: d.c.axis.title}
	box := d.plotBox()
	in := titles.inset(box)
	cx, cy := in.x+float64(in.w/2), in.y+float64(in.h/2)
	r := float64(math.Min(in.w, in.h)/2) - chartFontPx - 10
	if r <= 0 {
		return
	}
	d.axisTitles(titles, box, in)
	at := func(i int, v float64) (float64, float64) {
		a := float64(float64(float64(i)*2)*math.Pi) / float64(n)
		return cx + float64(float64(r*v)/top*gomath.Sin(a)), cy - float64(float64(r*v)/top*gomath.Cos(a))
	}
	for _, t := range ticks[1:] {
		var ring []string
		for i := range n {
			x, y := at(i, t)
			ring = append(ring, f2(x)+","+f2(y))
		}
		d.b.WriteString(`<polygon points="` + strings.Join(ring, " ") + `" fill="none" stroke="#d9d9d9"/>`)
		x, y := at(0, t)
		d.text(x-4, y+4, d.number(t, ""), "end", chartFontPx, "#595959")
	}
	for i := range n {
		x, y := at(i, top)
		d.b.WriteString(`<line x1="` + f2(cx) + `" y1="` + f2(cy) + `" x2="` + f2(x) + `" y2="` + f2(y) + `" stroke="#d9d9d9"/>`)
		if i < len(cats) {
			lx, ly := at(i, float64(top*1.15))
			d.text(lx, ly+4, cats[i], "middle", chartFontPx, "#595959")
		}
	}
	filled := p.grouping == "filled" || p.radarStyle == "filled"
	for _, s := range p.series {
		var pts []string
		for i, v := range s.vals {
			if math.IsNaN(v) {
				v = 0
			}
			x, y := at(i, v)
			pts = append(pts, f2(x)+","+f2(y))
		}
		if filled {
			d.b.WriteString(`<polygon points="` + strings.Join(pts, " ") + `" fill="` + s.color + `" fill-opacity="0.6" stroke="` + s.color + `"/>`)
			continue
		}
		d.b.WriteString(`<polygon points="` + strings.Join(pts, " ") + `" fill="none" stroke="` + s.color + `" stroke-width="2.25"/>`)
		if s.marker && p.radarStyle == "marker" {
			for _, pt := range pts {
				x, y, _ := strings.Cut(pt, ",")
				d.b.WriteString(`<circle cx="` + x + `" cy="` + y + `" r="3" fill="` + s.color + `"/>`)
			}
		}
	}
}

// stock draws a stock plot: for each category a line from its low to
// its high, and, with an opening series, a bar from open to close,
// hollow where the price rose and dark where it fell, else a tick at
// the close.
func (d *chartDraw) stock(a *chartAxes, p chartPlot) {
	if len(p.series) < 3 {
		return
	}
	open, hi, lo, cl := -1, 0, 1, 2
	if len(p.series) >= 4 {
		open, hi, lo, cl = 0, 1, 2, 3
	}
	at := func(k, i int) float64 {
		if k < 0 || i >= len(p.series[k].vals) {
			return math.NaN()
		}
		return p.series[k].vals[i]
	}
	up, down := "#ffffff", "#404040"
	if b := p.n.child("upDownBars"); b != nil {
		if c, _ := d.c.theme.drawingColor(b.child("upBars").child("spPr").child("solidFill")); c != "" {
			up = c
		}
		if c, _ := d.c.theme.drawingColor(b.child("downBars").child("spPr").child("solidFill")); c != "" {
			down = c
		}
	}
	for i := range a.n {
		x := a.point(i)
		_, size := a.band(i)
		if h, l := at(hi, i), at(lo, i); !math.IsNaN(h) && !math.IsNaN(l) {
			d.b.WriteString(`<line x1="` + f2(x) + `" y1="` + f2(a.valuePos(h)) + `" x2="` + f2(x) + `" y2="` + f2(a.valuePos(l)) + `" stroke="#404040"/>`)
		}
		o, c := at(open, i), at(cl, i)
		if math.IsNaN(c) {
			continue
		}
		if math.IsNaN(o) {
			d.b.WriteString(`<line x1="` + f2(x) + `" y1="` + f2(a.valuePos(c)) + `" x2="` + f2(x+float64(size/6)) + `" y2="` + f2(a.valuePos(c)) + `" stroke="#404040" stroke-width="2"/>`)
			continue
		}
		fill := up
		if c < o {
			fill = down
		}
		top, bot := a.valuePos(math.Max(o, c)), a.valuePos(math.Min(o, c))
		d.b.WriteString(`<rect x="` + f2(x-float64(size/5)) + `" y="` + f2(top) + `" width="` + f2(float64(float64(2*size)/5)) + `" height="` + f2(math.Max(bot-top, 1)) + `" fill="` + fill + `" stroke="#404040"/>`)
	}
}

// ofPie draws a bar of pie or pie of pie: the main pie with the points
// split off gathered into one slice, and those points again as a second
// pie or a stacked bar to its right, joined to the slice.
func (d *chartDraw) ofPie(p chartPlot) {
	if len(p.series) == 0 {
		return
	}
	s := p.series[0]
	split := splitPoints(p.n, s.vals)
	var mainTotal, restTotal float64
	for i, v := range s.vals {
		if !(v > 0) {
			continue
		}
		if split[i] {
			restTotal += v
		} else {
			mainTotal += v
		}
	}
	total := mainTotal + restTotal
	if total <= 0 {
		return
	}
	size := 0.75
	if v, ok := chartNumber(p.n.child("secondPieSize").at("val")); ok && v >= 5 && v <= 200 {
		size = v / 100
	}
	r := math.Min(d.pw/(float64(2*(1+size))+0.6), float64(d.ph/2)) - 4
	cx, cy := d.x+r+4, d.y+float64(d.ph/2)
	restAng := float64(float64(restTotal/total*2) * math.Pi)
	at := math.Pi/2 + float64(restAng/2)
	for i, v := range s.vals {
		if !(v > 0) || split[i] {
			continue
		}
		sweep := float64(float64(v/total*2) * math.Pi)
		d.slice(cx, cy, r, 0, at, at+sweep, d.pointColor(s, i, true))
		at += sweep
	}
	if restTotal <= 0 {
		return
	}
	d.slice(cx, cy, r, 0, math.Pi/2-float64(restAng/2), math.Pi/2+float64(restAng/2), "#d9d9d9")
	r2 := math.Min(float64(r*size), float64(d.ph/2)-4)
	x2 := d.x + d.pw - r2 - 8
	if p.n.child("ofPieType").at("val") == "bar" {
		bw, bh := float64(r2*0.6), float64(2*r2)
		top := cy - float64(bh/2)
		d.b.WriteString(`<line x1="` + f2(cx+float64(r*gomath.Sin(math.Pi/2-float64(restAng/2)))) + `" y1="` + f2(cy-float64(r*gomath.Cos(math.Pi/2-float64(restAng/2)))) + `" x2="` + f2(x2-float64(bw/2)) + `" y2="` + f2(top) + `" stroke="#a6a6a6"/>`)
		d.b.WriteString(`<line x1="` + f2(cx+float64(r*gomath.Sin(math.Pi/2+float64(restAng/2)))) + `" y1="` + f2(cy-float64(r*gomath.Cos(math.Pi/2+float64(restAng/2)))) + `" x2="` + f2(x2-float64(bw/2)) + `" y2="` + f2(top+bh) + `" stroke="#a6a6a6"/>`)
		y := top
		for i, v := range s.vals {
			if !(v > 0) || !split[i] {
				continue
			}
			h := float64(v / restTotal * bh)
			d.rect(x2-float64(bw/2), y, bw, h, d.pointColor(s, i, true), 1)
			y += h
		}
		return
	}
	d.b.WriteString(`<line x1="` + f2(cx+float64(r*gomath.Sin(math.Pi/2-float64(restAng/2)))) + `" y1="` + f2(cy-float64(r*gomath.Cos(math.Pi/2-float64(restAng/2)))) + `" x2="` + f2(x2) + `" y2="` + f2(cy-r2) + `" stroke="#a6a6a6"/>`)
	d.b.WriteString(`<line x1="` + f2(cx+float64(r*gomath.Sin(math.Pi/2+float64(restAng/2)))) + `" y1="` + f2(cy-float64(r*gomath.Cos(math.Pi/2+float64(restAng/2)))) + `" x2="` + f2(x2) + `" y2="` + f2(cy+r2) + `" stroke="#a6a6a6"/>`)
	a2 := -math.Pi / 2
	for i, v := range s.vals {
		if !(v > 0) || !split[i] {
			continue
		}
		sweep := float64(float64(v/restTotal*2) * math.Pi)
		d.slice(x2, cy, r2, 0, a2, a2+sweep, d.pointColor(s, i, true))
		a2 += sweep
	}
}

// splitPoints are the points a bar of pie or pie of pie splits off its
// main pie: its last splitPos points (the default, two where splitPos
// is no number within chartMaxValue or below 0), those of a value or a
// percentage under splitPos (none where it is no such number), or
// those it names.
func splitPoints(n *xnode, vals []float64) map[int]bool {
	out := map[int]bool{}
	pos, ok := chartNumber(n.child("splitPos").at("val"))
	total := 0.0
	for _, v := range vals {
		if v > 0 {
			total += v
		}
	}
	switch n.child("splitType").at("val") {
	case "val":
		for i, v := range vals {
			out[i] = ok && v < pos
		}
	case "percent":
		for i, v := range vals {
			out[i] = ok && total > 0 && float64(v/total*100) < pos
		}
	case "cust":
		for _, pt := range n.child("custSplit").all("secondPiePt") {
			if i, err := strconv.Atoi(pt.at("val")); err == nil && i >= 0 && i < len(vals) {
				out[i] = true
			}
		}
	default:
		k := 2
		if ok && pos >= 0 {
			k = int(math.Min(pos, float64(len(vals))))
		}
		for i := max(0, len(vals)-k); i < len(vals); i++ {
			out[i] = true
		}
	}
	return out
}

// surface draws a surface chart from above, as Excel's contour does:
// a cell for each category and series, coloured by the band of the
// value axis its value falls in (bandColor).
func (d *chartDraw) surface(p chartPlot) {
	ticks, ok := surfaceTicks(p, d.c.axis)
	if !ok {
		return
	}
	cols := 0
	for _, s := range p.series {
		cols = max(cols, len(s.vals))
	}
	titles := axisTitles{left: d.c.serTitle, bottom: d.c.catTitle}
	box := d.plotBox()
	in := titles.inset(box)
	if in.w <= 0 || in.h <= 0 {
		return
	}
	d.axisTitles(titles, box, in)
	w, h := in.w/float64(cols), in.h/float64(len(p.series))
	for r, s := range p.series {
		for c, v := range s.vals {
			if math.IsNaN(v) {
				continue
			}
			band := 0
			for k := 1; k < len(ticks)-1; k++ {
				if v >= ticks[k] {
					band = k
				}
			}
			d.rect(in.x+float64(float64(c)*w), in.y+in.h-float64(float64(r+1)*h), w, h, d.bandColor(p, band), 1)
		}
	}
}

// bandColor is the colour of band k of a surface plot: that of its first
// series' point k where the point sets one, else the theme's accent.
func (d *chartDraw) bandColor(p chartPlot, k int) string {
	return d.pointColor(p.series[0], k, true)
}

// surfaceTicks are the bands of a surface plot's values, as its value
// axis a sets them: from its minimum (else the values' least, down to a
// whole major unit) to its maximum (else their most) in steps of its
// major unit, where that makes at most chartMaxTicks bands; else round
// ones (niceTicks). Values outside them fall in the first or last band.
// False for a plot with no values.
func surfaceTicks(p chartPlot, a chartAxis) ([]float64, bool) {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, s := range p.series {
		for _, v := range s.vals {
			if !math.IsNaN(v) {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
	}
	if math.IsInf(lo, 0) {
		return nil, false
	}
	if a.min != nil {
		lo = *a.min
	}
	if a.max != nil {
		hi = *a.max
	}
	if a.major > 0 && a.min == nil {
		lo = float64(math.Floor(lo/a.major) * a.major)
	}
	if a.major <= 0 || !(hi > lo) || (hi-lo)/a.major > chartMaxTicks {
		return niceTicks(lo, hi), true
	}
	out := []float64{lo}
	for k := 1; out[len(out)-1] < hi; k++ {
		out = append(out, lo+float64(float64(k)*a.major))
	}
	return out, true
}
