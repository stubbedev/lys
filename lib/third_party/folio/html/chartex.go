package html

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The chart types Office 2016 added (cx:chartSpace) keep their data in
// the part, apart from their series: waterfall, histogram and Pareto,
// box and whisker, funnel, treemap and sunburst. They draw through the
// same drawing as the DrawingML charts.

// chartexData is one data set of a chartex part: its categories, each
// a level of a hierarchy, the innermost (the leaves) first, its values,
// and, for a region map, its points' geographical entities.
type chartexData struct {
	cats   [][]string
	vals   []float64
	format string
	ids    []string
}

// chartexSeries is one series of a chartex plot: its layout, its name,
// its data, its colour, and the layout's properties.
type chartexSeries struct {
	layout string
	name   string
	data   chartexData
	color  string
	pr     *xnode
	hidden bool
}

// readChartexData reads a chartex part's data sets by their ids.
func readChartexData(root *xnode) map[string]chartexData {
	out := map[string]chartexData{}
	for _, d := range root.child("chartData").all("data") {
		var cd chartexData
		for _, dim := range d.kids {
			lvls := dim.all("lvl")
			switch dim.name {
			case "strDim", "numDim":
				switch dim.at("type") {
				case "val", "size", "colorVal":
					if len(lvls) > 0 {
						cd.vals = chartexNumbers(lvls[0])
						cd.format = lvls[0].at("formatCode")
					}
					continue
				case "entityId":
					if len(lvls) > 0 {
						cd.ids = chartexTexts(lvls[0])
					}
					continue
				}
				for _, l := range lvls {
					cd.cats = append(cd.cats, chartexTexts(l))
				}
			}
		}
		out[d.at("id")] = cd
	}
	return out
}

// chartexTexts are a level's points by index.
func chartexTexts(lvl *xnode) []string {
	n, _ := strconv.Atoi(lvl.at("ptCount"))
	out := make([]string, max(0, min(n, chartMaxPoints)))
	for _, pt := range lvl.all("pt") {
		i, err := strconv.Atoi(pt.at("idx"))
		if err != nil || i < 0 || i >= chartMaxPoints {
			continue
		}
		for i >= len(out) {
			out = append(out, "")
		}
		out[i] = pt.text
	}
	return out
}

// chartexNumbers are a level's points as numbers, NaN where it has none.
func chartexNumbers(lvl *xnode) []float64 {
	texts := chartexTexts(lvl)
	out := make([]float64, len(texts))
	for i, t := range texts {
		out[i] = chartValue(t)
	}
	return out
}

// chartexSVG draws the chartex part root, coloured by theme, w by h
// pixels.
func chartexSVG(root *xnode, theme ooxmlTheme, w, h int) (string, bool) {
	ch := root.child("chart")
	c := chart{theme: theme, epoch: time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC), title: chartexTitle(ch.child("title"))}
	if l := ch.child("legend"); l != nil {
		c.legend = l.at("pos")
		if c.legend == "" {
			c.legend = "t"
		}
	}
	c.readChartexAxes(ch.child("plotArea"))
	data := readChartexData(root)
	var series []chartexSeries
	for i, s := range ch.child("plotArea").child("plotAreaRegion").all("series") {
		if i >= chartMaxSeries {
			break
		}
		cs := chartexSeries{layout: s.at("layoutId"), name: s.child("tx").child("txData").child("v").content(), pr: s.child("layoutPr"),
			data: data[s.child("dataId").at("val")], hidden: s.at("hidden") == "1"}
		cs.color, _ = theme.drawingColor(s.child("spPr").child("solidFill"))
		if cs.color == "" {
			cs.color = theme.accent(i)
		}
		series = append(series, cs)
	}
	d := &chartDraw{c: c, w: float64(w), h: float64(h)}
	d.b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + strconv.Itoa(w) + `" height="` + strconv.Itoa(h) +
		`" viewBox="0 0 ` + strconv.Itoa(w) + " " + strconv.Itoa(h) + `" font-family="Calibri, sans-serif" font-size="` + strconv.Itoa(chartFontPx) + `">`)
	d.b.WriteString(`<rect width="` + strconv.Itoa(w) + `" height="` + strconv.Itoa(h) + `" fill="#ffffff" stroke="#d9d9d9"/>`)
	if !d.chartex(series) {
		return "", false
	}
	d.b.WriteString("</svg>")
	return d.b.String(), true
}

// readChartexAxes reads the titles of a chartex plot area's axes: its
// category axis's, and its value axes', the second (a Pareto line's
// percentages) on the far side.
func (c *chart) readChartexAxes(area *xnode) {
	values := 0
	for _, a := range area.all("axis") {
		title := chartexTitle(a.child("title"))
		switch {
		case a.child("catScaling") != nil && c.catTitle == "":
			c.catTitle = title
		case a.child("valScaling") != nil && values == 0:
			c.axis.title = title
			values++
		case a.child("valScaling") != nil && values == 1:
			c.secondary = &chartAxis{title: title}
			values++
		}
	}
}

// chartexTitle is a chartex title's text.
func chartexTitle(t *xnode) string {
	if t == nil {
		return ""
	}
	if v := t.child("tx").child("txData").child("v").content(); v != "" {
		return v
	}
	return richText(t.child("tx").child("rich"))
}

// chartex draws a chartex plot's series by their layout, the frame
// taken from what the title and legend leave; false for a region map
// that carries no geography to draw.
func (d *chartDraw) chartex(series []chartexSeries) bool {
	const pad = 8
	d.x, d.y, d.pw, d.ph = pad, pad, d.w-2*pad, d.h-2*pad
	d.title()
	var main *chartexSeries
	pareto := false
	for i := range series {
		switch {
		case series[i].layout == "paretoLine":
			pareto = true
		case !series[i].hidden && main == nil:
			main = &series[i]
		}
	}
	if main == nil {
		return true
	}
	switch main.layout {
	case "regionMap":
		return d.regionMap(*main)
	case "waterfall":
		d.legendEntries = []legendEntry{{"Increase", d.c.theme.accent(0)}, {"Decrease", d.c.theme.accent(1)}, {"Total", d.c.theme.accent(2)}}
		d.legendRoom()
		d.waterfall(*main)
	case "clusteredColumn":
		if d.c.legend != "" {
			d.legendEntries = []legendEntry{{main.name, main.color}}
		}
		d.legendRoom()
		d.histogram(*main, pareto)
	case "funnel":
		d.funnel(*main)
	case "boxWhisker":
		var boxes []chartexSeries
		for _, s := range series {
			if s.layout == "boxWhisker" && !s.hidden {
				boxes = append(boxes, s)
				if d.c.legend != "" {
					d.legendEntries = append(d.legendEntries, legendEntry{s.name, s.color})
				}
			}
		}
		d.legendRoom()
		d.boxWhisker(boxes)
	case "treemap":
		d.treemap(*main)
	case "sunburst":
		d.sunburst(*main)
	}
	d.legend()
	return true
}

// columnFrame is a frame of category bands under a value axis from lo
// to hi, its gridlines, labels and axis titles drawn, its far side kept
// for a second axis's labels of width far.
func (d *chartDraw) columnFrame(cats []string, lo, hi, far float64, format string) (*chartAxes, bool) {
	ticks := niceTicks(math.Min(lo, 0), math.Max(hi, 0))
	axis := chartAxis{gridlines: true, format: format}
	labelW := 0.0
	for _, t := range ticks {
		labelW = math.Max(labelW, textWidth(d.axisNumber(t, axis)))
	}
	titles := axisTitles{left: d.c.axis.title, bottom: d.c.catTitle}
	if far > 0 && d.c.secondary != nil {
		titles.right = d.c.secondary.title
	}
	box := d.plotBox()
	in := titles.inset(box)
	a := &chartAxes{x: in.x + labelW + 6, y: in.y, w: in.w - labelW - 6 - far, h: in.h - chartFontPx - 6, n: len(cats), lo: ticks[0], hi: ticks[len(ticks)-1]}
	if a.w <= 0 || a.h <= 0 || a.n == 0 {
		return nil, false
	}
	d.axisTitles(titles, box, chartBox{a.x, a.y, a.w, a.h})
	d.grid(a, ticks, cats, axis)
	return a, true
}

// waterfall draws a waterfall: each point a bar floating from the
// running total before it, rising or falling, and the subtotals the
// layout names as bars from zero to the running total.
func (d *chartDraw) waterfall(s chartexSeries) {
	vals := s.data.vals
	cats := innermost(s.data.cats, len(vals))
	totals := map[int]bool{}
	for _, i := range s.pr.child("subtotals").all("idx") {
		if k, err := strconv.Atoi(i.at("val")); err == nil {
			totals[k] = true
		}
	}
	run, lo, hi := 0.0, 0.0, 0.0
	for i, v := range vals {
		if math.IsNaN(v) {
			continue
		}
		if totals[i] {
			run = v
		} else {
			run += v
		}
		lo, hi = math.Min(lo, run), math.Max(hi, run)
	}
	a, ok := d.columnFrame(cats, lo, hi, 0, s.data.format)
	if !ok {
		return
	}
	run = 0
	for i, v := range vals {
		if math.IsNaN(v) {
			continue
		}
		at, size := a.band(i)
		from, to, col := run, run+v, d.c.theme.accent(0)
		switch {
		case totals[i]:
			from, to, col = 0, v, d.c.theme.accent(2)
		case v < 0:
			col = d.c.theme.accent(1)
		}
		run = to
		y0, y1 := a.valuePos(from), a.valuePos(to)
		d.rect(at+float64(size*0.15), math.Min(y0, y1), float64(size*0.7), math.Max(math.Abs(y1-y0), 1), col, 1)
		d.text(at+float64(size/2), math.Min(y0, y1)-3, d.number(v, s.data.format), "middle", chartFontPx, "#404040")
		if i+1 < len(vals) {
			next, _ := a.band(i + 1)
			d.b.WriteString(`<line x1="` + f2(at+float64(size*0.85)) + `" y1="` + f2(a.valuePos(run)) + `" x2="` + f2(next+float64(size*0.15)) + `" y2="` + f2(a.valuePos(run)) + `" stroke="#a6a6a6"/>`)
		}
	}
}

// innermost is the innermost level of a data set's categories, n of
// them, numbered from 1 where it has none.
func innermost(levels [][]string, n int) []string {
	if len(levels) > 0 {
		return levels[0]
	}
	out := make([]string, n)
	for i := range out {
		out[i] = strconv.Itoa(i + 1)
	}
	return out
}

// histogram draws a histogram: its values counted into bins as the
// layout's binning says (a bin size, a count, or the automatic width of
// Scott's rule, with underflow and overflow bins), or, for categorical
// data, a column per category; with Pareto, sorted largest first under
// a line of the cumulative percentage on a second axis.
func (d *chartDraw) histogram(s chartexSeries, pareto bool) {
	cats, counts := histogramBins(s)
	if pareto {
		idx := make([]int, len(counts))
		for i := range idx {
			idx[i] = i
		}
		slices.SortStableFunc(idx, func(a, b int) int {
			switch {
			case counts[a] > counts[b]:
				return -1
			case counts[a] < counts[b]:
				return 1
			}
			return 0
		})
		sc, sv := make([]string, len(idx)), make([]float64, len(idx))
		for k, i := range idx {
			sc[k], sv[k] = cats[i], counts[i]
		}
		cats, counts = sc, sv
	}
	hi, total := 0.0, 0.0
	for _, v := range counts {
		hi = math.Max(hi, v)
		total += v
	}
	far := 0.0
	if pareto {
		far = textWidth("100%") + 6
	}
	a, ok := d.columnFrame(cats, 0, hi, far, "")
	if !ok {
		return
	}
	for i, v := range counts {
		at, size := a.band(i)
		d.rect(at+float64(size*0.02), a.valuePos(v), float64(size*0.96), a.valuePos(0)-a.valuePos(v), s.color, 1)
	}
	if !pareto || total <= 0 {
		return
	}
	cum := 0.0
	var pts []string
	for i, v := range counts {
		cum += v
		y := a.y + a.h - float64(cum/total*a.h)
		pts = append(pts, f2(a.point(i))+","+f2(y))
	}
	d.b.WriteString(`<polyline points="` + strings.Join(pts, " ") + `" fill="none" stroke="` + d.c.theme.accent(1) + `" stroke-width="2.25"/>`)
	for p := 0; p <= 100; p += 20 {
		d.text(a.x+a.w+6, a.y+a.h-float64(float64(float64(p)/100)*a.h)+4, strconv.Itoa(p)+"%", "start", chartFontPx, "#595959")
	}
}

// histogramMaxBins bounds the bins a histogram counts its values into
// between its underflow and overflow bins.
const histogramMaxBins = 256

// histogramBins are a histogram's bins and how many values fall in
// each, or a categorical one's categories and their values. An
// underflow or overflow that is no number within chartMaxValue ("auto"
// among them) makes no bin, nor do both where the overflow is not above
// the underflow; a bin size that is no such number counts as none; and
// bins are widened to keep within histogramMaxBins.
func histogramBins(s chartexSeries) ([]string, []float64) {
	bin := s.pr.child("binning")
	if len(s.data.cats) > 0 && bin == nil {
		cats := s.data.cats[0]
		vals := make([]float64, len(cats))
		for i := range vals {
			vals[i] = at(s.data.vals, i)
		}
		return cats, vals
	}
	var vals []float64
	for _, v := range s.data.vals {
		if !math.IsNaN(v) {
			vals = append(vals, v)
		}
	}
	if len(vals) == 0 {
		return nil, nil
	}
	slices.Sort(vals)
	lo, hi := vals[0], vals[len(vals)-1]
	under, underOK := chartNumber(bin.child("underflow").content())
	over, overOK := chartNumber(bin.child("overflow").content())
	if underOK && overOK && over <= under {
		underOK, overOK = false, false
	}
	start, end := lo, hi
	if underOK {
		start = math.Max(lo, under)
	}
	if overOK {
		end = math.Min(hi, over)
	}
	end = math.Max(start, end)
	width := 0.0
	if v, ok := chartNumber(bin.child("binSize").at("val")); ok && v > 0 {
		width = v
	} else if n, err := strconv.Atoi(bin.child("binCount").at("val")); err == nil && n > 0 {
		width = (end - start) / float64(min(n, histogramMaxBins))
	} else {
		_, sd, n := meanDev(vals)
		width = float64(3.5*sd) / gomath.Cbrt(float64(n))
	}
	if !(width > 0) || math.IsInf(width, 0) {
		width = 1
	}
	width = math.Max(width, (end-start)/histogramMaxBins)
	n := max(1, min(histogramMaxBins, int(math.Ceil((end-start)/width))))
	rightClosed := bin.at("intervalClosed") != "l"
	var cats []string
	counts := make([]float64, n)
	extra := 0
	if underOK {
		extra = 1
	}
	counts = append(make([]float64, extra), counts...)
	if overOK {
		counts = append(counts, 0)
	}
	for _, v := range vals {
		switch {
		case underOK && v <= under:
			counts[0]++
		case overOK && v > over:
			counts[len(counts)-1]++
		default:
			k := int(math.Floor((v - start) / width))
			if rightClosed && k > 0 && v == start+float64(float64(k)*width) {
				k--
			}
			counts[extra+max(0, min(k, n-1))]++
		}
	}
	if extra == 1 {
		cats = append(cats, "≤"+generalNumber(under))
	}
	for k := range n {
		a, b := start+float64(float64(k)*width), start+float64(float64(k+1)*width)
		open, shut := "(", "]"
		if !rightClosed {
			open, shut = "[", ")"
		}
		if k == 0 && extra == 0 {
			open = "["
		}
		cats = append(cats, open+generalNumber(round2(a))+", "+generalNumber(round2(b))+shut)
	}
	if overOK {
		cats = append(cats, ">"+generalNumber(over))
	}
	return cats, counts
}

// funnel draws a funnel: a bar for each stage, centred and as wide as
// its value, its value on it and its stage beside it.
func (d *chartDraw) funnel(s chartexSeries) {
	vals := s.data.vals
	cats := innermost(s.data.cats, len(vals))
	hi := 0.0
	for _, v := range vals {
		if !math.IsNaN(v) {
			hi = math.Max(hi, v)
		}
	}
	if hi <= 0 || len(vals) == 0 {
		return
	}
	labelW := 0.0
	for _, c := range cats {
		labelW = math.Max(labelW, textWidth(c))
	}
	titles := axisTitles{left: d.c.catTitle}
	box := d.plotBox()
	in := titles.inset(box)
	x0, w := in.x+labelW+8, in.w-labelW-8
	if w <= 0 {
		return
	}
	d.axisTitles(titles, box, in)
	row := in.h / float64(len(vals))
	for i, v := range vals {
		if math.IsNaN(v) || v < 0 {
			continue
		}
		bw := float64(v / hi * w)
		y := in.y + float64(float64(i)*row)
		d.rect(x0+float64((w-bw)/2), y+float64(row*0.1), bw, float64(row*0.8), s.color, 1)
		d.text(x0+float64(w/2), y+float64(row/2)+4, d.number(v, s.data.format), "middle", chartFontPx, "#ffffff")
		if i < len(cats) {
			d.text(x0-8, y+float64(row/2)+4, cats[i], "end", chartFontPx, "#595959")
		}
	}
}

// quartiles are the first quartile, median and third quartile of
// sorted values, exclusive of the median (Excel's default) or
// inclusive of it.
func quartiles(sorted []float64, inclusive bool) (q1, med, q3 float64) {
	at := func(p float64) float64 {
		n := float64(len(sorted))
		var r float64
		if inclusive {
			r = float64(p*(n-1)) + 1
		} else {
			r = float64(p * (n + 1))
		}
		r = math.Max(1, math.Min(n, r))
		i := int(math.Floor(r))
		if i >= len(sorted) {
			return sorted[len(sorted)-1]
		}
		return sorted[i-1] + float64((r-float64(i))*(sorted[i]-sorted[i-1]))
	}
	return at(0.25), at(0.5), at(0.75)
}

// boxWhisker draws box and whisker plots: for each category of each
// series a box from the first to the third quartile with its median,
// its mean marked, whiskers to the furthest values within one and a
// half box lengths, and the values past them as outliers.
func (d *chartDraw) boxWhisker(series []chartexSeries) {
	var cats []string
	groups := make([]map[string][]float64, len(series))
	lo, hi := math.Inf(1), math.Inf(-1)
	for k, s := range series {
		groups[k] = map[string][]float64{}
		names := innermost(s.data.cats, len(s.data.vals))
		for i, v := range s.data.vals {
			if math.IsNaN(v) {
				continue
			}
			name := ""
			if len(s.data.cats) > 0 && i < len(names) {
				name = names[i]
			}
			if !slices.Contains(cats, name) {
				cats = append(cats, name)
			}
			groups[k][name] = append(groups[k][name], v)
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if len(cats) == 0 {
		return
	}
	a, ok := d.columnFrame(cats, lo, hi, 0, "")
	if !ok {
		return
	}
	for c, name := range cats {
		at, size := a.band(c)
		slot := float64(size*0.8) / float64(len(series))
		for k, s := range series {
			vals := slices.Sorted(slices.Values(groups[k][name]))
			if len(vals) == 0 {
				continue
			}
			inclusive := s.pr.child("statistics").at("quartileMethod") == "inclusive"
			q1, med, q3 := quartiles(vals, inclusive)
			iqr := q3 - q1
			wlo, whi := vals[0], vals[len(vals)-1]
			for _, v := range vals {
				if v >= q1-float64(1.5*iqr) {
					wlo = v
					break
				}
			}
			for i := len(vals) - 1; i >= 0; i-- {
				if vals[i] <= q3+float64(1.5*iqr) {
					whi = vals[i]
					break
				}
			}
			x := at + float64(size*0.1) + float64(float64(k)*slot)
			cx := x + float64(slot/2)
			d.b.WriteString(`<line x1="` + f2(cx) + `" y1="` + f2(a.valuePos(wlo)) + `" x2="` + f2(cx) + `" y2="` + f2(a.valuePos(whi)) + `" stroke="#595959"/>`)
			for _, w := range []float64{wlo, whi} {
				d.b.WriteString(`<line x1="` + f2(cx-float64(slot/4)) + `" y1="` + f2(a.valuePos(w)) + `" x2="` + f2(cx+float64(slot/4)) + `" y2="` + f2(a.valuePos(w)) + `" stroke="#595959"/>`)
			}
			top, bot := a.valuePos(q3), a.valuePos(q1)
			d.b.WriteString(`<rect x="` + f2(x+float64(slot*0.1)) + `" y="` + f2(top) + `" width="` + f2(float64(slot*0.8)) + `" height="` + f2(math.Max(bot-top, 1)) + `" fill="` + s.color + `" stroke="#595959"/>`)
			d.b.WriteString(`<line x1="` + f2(x+float64(slot*0.1)) + `" y1="` + f2(a.valuePos(med)) + `" x2="` + f2(x+float64(slot*0.9)) + `" y2="` + f2(a.valuePos(med)) + `" stroke="#ffffff" stroke-width="1.5"/>`)
			mean, _, _ := meanDev(vals)
			my := a.valuePos(mean)
			d.b.WriteString(`<path d="M` + f2(cx-3) + " " + f2(my-3) + "L" + f2(cx+3) + " " + f2(my+3) + "M" + f2(cx-3) + " " + f2(my+3) + "L" + f2(cx+3) + " " + f2(my-3) + `" stroke="#ffffff" stroke-width="1.5"/>`)
			for _, v := range vals {
				if v < wlo || v > whi {
					d.b.WriteString(`<circle cx="` + f2(cx) + `" cy="` + f2(a.valuePos(v)) + `" r="2.5" fill="none" stroke="` + s.color + `"/>`)
				}
			}
		}
	}
}

// chartexNode is a node of a hierarchical data set: its name, the sum
// of the values under it, and its children in order.
type chartexNode struct {
	name string
	sum  float64
	kids []*chartexNode
}

// hierarchy is a data set's points as a tree, from its outermost level
// in, each leaf a point of positive value; levels with an empty name
// stop a branch there, as Excel lets them.
func hierarchy(data chartexData) *chartexNode {
	root := &chartexNode{}
	for i, v := range data.vals {
		if math.IsNaN(v) || v <= 0 {
			continue
		}
		n := root
		n.sum += v
		for l := len(data.cats) - 1; l >= 0; l-- {
			name := ""
			if i < len(data.cats[l]) {
				name = data.cats[l][i]
			}
			if name == "" {
				continue
			}
			var next *chartexNode
			for _, k := range n.kids {
				if k.name == name {
					next = k
					break
				}
			}
			if next == nil {
				next = &chartexNode{name: name}
				n.kids = append(n.kids, next)
			}
			next.sum += v
			n = next
		}
	}
	return root
}

// treemap draws a treemap: each top-level branch a region as large as
// its sum, coloured by the theme's accents, and its leaves tiles within
// it, laid out squarified, each named where it has room.
func (d *chartDraw) treemap(s chartexSeries) {
	root := hierarchy(s.data)
	if root.sum <= 0 {
		return
	}
	if d.c.legend != "" {
		for i, k := range root.kids {
			d.legendEntries = append(d.legendEntries, legendEntry{k.name, d.c.theme.accent(i)})
		}
	}
	d.legendRoom()
	for i, r := range squarify(root.kids, d.x, d.y, d.pw, d.ph) {
		col := d.c.theme.accent(i)
		group := root.kids[i]
		if len(group.kids) == 0 {
			d.tile(r, group.name, col)
			continue
		}
		for k, t := range squarify(leaves(group), r[0], r[1], r[2], r[3]) {
			d.tile(t, leaves(group)[k].name, col)
		}
	}
}

// leaves are the nodes under n with no children.
func leaves(n *chartexNode) []*chartexNode {
	if len(n.kids) == 0 {
		return []*chartexNode{n}
	}
	var out []*chartexNode
	for _, k := range n.kids {
		out = append(out, leaves(k)...)
	}
	return out
}

// tile draws a treemap tile r in col, named where the name fits.
func (d *chartDraw) tile(r [4]float64, name, col string) {
	d.b.WriteString(`<rect x="` + f2(r[0]) + `" y="` + f2(r[1]) + `" width="` + f2(r[2]) + `" height="` + f2(r[3]) + `" fill="` + col + `" stroke="#ffffff" stroke-width="1.5"/>`)
	if textWidth(name)+8 <= r[2] && r[3] >= chartFontPx+8 {
		d.text(r[0]+4, r[1]+chartFontPx+2, name, "start", chartFontPx, "#ffffff")
	}
}

// squarify lays nodes out over the rectangle x, y, w, h in areas as
// large as their sums, in rows as near square as they can be (Bruls,
// Huizing and van Wijk's squarified treemap), largest first.
func squarify(nodes []*chartexNode, x, y, w, h float64) [][4]float64 {
	out := make([][4]float64, len(nodes))
	order := make([]int, len(nodes))
	total := 0.0
	for i, n := range nodes {
		order[i] = i
		total += n.sum
	}
	if total <= 0 || w <= 0 || h <= 0 {
		return out
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case nodes[a].sum > nodes[b].sum:
			return -1
		case nodes[a].sum < nodes[b].sum:
			return 1
		}
		return 0
	})
	scale := float64(w*h) / total
	worst := func(row []int, side float64) float64 {
		sum, lo, hi := 0.0, math.Inf(1), 0.0
		for _, i := range row {
			a := float64(nodes[i].sum * scale)
			sum += a
			lo, hi = math.Min(lo, a), math.Max(hi, a)
		}
		s2 := float64(sum * sum)
		return math.Max(float64(float64(side*side)*hi)/s2, s2/float64(float64(side*side)*lo))
	}
	var row []int
	for k := 0; k < len(order); {
		side := math.Min(w, h)
		next := append(slices.Clone(row), order[k])
		if len(row) == 0 || worst(next, side) <= worst(row, side) {
			row = next
			k++
			if k < len(order) {
				continue
			}
		}
		sum := 0.0
		for _, i := range row {
			sum += float64(nodes[i].sum * scale)
		}
		if w >= h {
			cw := sum / h
			cy := y
			for _, i := range row {
				ch := float64(nodes[i].sum*scale) / cw
				out[i] = [4]float64{x, cy, cw, ch}
				cy += ch
			}
			x, w = x+cw, w-cw
		} else {
			rh := sum / w
			cx := x
			for _, i := range row {
				cw := float64(nodes[i].sum*scale) / rh
				out[i] = [4]float64{cx, y, cw, rh}
				cx += cw
			}
			y, h = y+rh, h-rh
		}
		row = nil
	}
	return out
}

// sunburst draws a sunburst: a ring for each level of the hierarchy,
// the outermost level innermost, each node an arc as wide as its sum,
// coloured by its top-level branch, lighter further out.
func (d *chartDraw) sunburst(s chartexSeries) {
	root := hierarchy(s.data)
	if root.sum <= 0 {
		return
	}
	d.legendRoom()
	depth := 0
	var measure func(n *chartexNode, at int)
	measure = func(n *chartexNode, at int) {
		depth = max(depth, at)
		for _, k := range n.kids {
			measure(k, at+1)
		}
	}
	measure(root, 0)
	if depth == 0 {
		return
	}
	cx, cy := d.x+float64(d.pw/2), d.y+float64(d.ph/2)
	outer := float64(math.Min(d.pw, d.ph)/2) - 4
	ring := outer / float64(depth)
	var draw func(n *chartexNode, level int, a0 float64, col string)
	draw = func(n *chartexNode, level int, a0 float64, col string) {
		at := a0
		for i, k := range n.kids {
			sweep := float64(float64(float64(k.sum/root.sum)*2) * math.Pi)
			c := col
			if level == 0 {
				c = d.c.theme.accent(i)
			} else {
				c = blend("#ffffff", col, 0.25)
			}
			inner := float64(float64(level) * ring)
			d.slice(cx, cy, inner+ring, inner, at, at+sweep, c)
			if mid := at + float64(sweep/2); float64(sweep*(inner+float64(ring/2))) > textWidth(k.name)+4 {
				r := inner + float64(ring/2)
				d.text(cx+float64(r*gomath.Sin(mid)), cy-float64(r*gomath.Cos(mid))+4, k.name, "middle", chartFontPx, "#ffffff")
			}
			draw(k, level+1, at, c)
			at += sweep
		}
	}
	draw(root, 0, 0, "")
}

// chartPart draws the chart part, DrawingML or chartex, a chart
// element (c:chart or cx:chart) of the part from names, w by h pixels
// in theme; false for one the archive does not hold, or a region map
// that carries no geography, which its replacement shows instead.
func (o *ooxml) chartPart(from string, chart *xnode, theme ooxmlTheme, w, h int) ([]byte, bool) {
	part := o.target(from, chart.rel("id"))
	if part == "" || w <= 0 || h <= 0 {
		return nil, false
	}
	root, err := o.part(part)
	if err != nil {
		return nil, false
	}
	if root.child("chartData") != nil {
		svg, ok := chartexSVG(root, theme, w, h)
		return []byte(svg), ok
	}
	return []byte(chartSVG(root, theme, w, h)), true
}
