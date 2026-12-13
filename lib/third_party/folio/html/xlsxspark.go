package html

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// The limits a sheet's sparklines are read within: how many it draws,
// and how many points each reads.
const (
	xlsxMaxSparklines  = 1 << 14
	xlsxMaxSparkPoints = 1 << 10
)

// xlsxMark is what a sheet marks a cell with beside its value: a note's
// marker, a drop-down button (a list's or a filter's) and a sparkline.
type xlsxMark struct {
	note, dropDown bool
	spark          *xlsxSparkline
}

// none reports a cell with no mark.
func (m xlsxMark) none() bool { return !m.note && !m.dropDown && m.spark == nil }

// sheetMarks are the marks on the cells of the sheet at root, whose
// rows hold vals and which holds tables: its notes', its lists' and its
// filters' and its sparklines.
func (c *xlsx) sheetMarks(root *xnode, notes []xlsxNote, vals map[[2]int]xlsxValue, tables []styledTable) map[[2]int]xlsxMark {
	marks := make(map[[2]int]xlsxMark, len(notes))
	for _, n := range notes {
		m := marks[[2]int{n.x, n.y}]
		m.note = true
		marks[[2]int{n.x, n.y}] = m
	}
	for _, at := range append(listCells(root, vals), filterCells(root, tables)...) {
		m := marks[at]
		m.dropDown = true
		marks[at] = m
	}
	for at, s := range c.sparklines(root, vals) {
		m := marks[at]
		m.spark = s
		marks[at] = m
	}
	return marks
}

// xlsxSparkGroup is a group of sparklines, as they are drawn alike: as
// lines, columns or win/loss columns ("stacked"), how they show cells
// with no value (gap, zero, span), the width of a line in points, which
// points they mark, whether they draw their axis and run right to left,
// and their colours.
type xlsxSparkGroup struct {
	kind, empty                                string
	weight                                     float64
	markers, high, low, first, last, negative  bool
	axis, rightToLeft                          bool
	series, negColor, axisColor, markerColor   string
	firstColor, lastColor, highColor, lowColor string
}

// xlsxSparkline is a sparkline: its group, its values (NaN for a cell
// with none), and the values its cell's height runs from and to, none
// where lo is not at most hi.
type xlsxSparkline struct {
	g      *xlsxSparkGroup
	vals   []float64
	lo, hi float64
}

// sparklines are the sparklines of the sheet at root, whose rows hold
// vals, by their cells: each group's (x14:sparklineGroup) read from the
// sheet's extensions, each sparkline over its own range on this sheet
// or another, its axis running over its own values, over its group's
// or between the values the group fixes, as the group says.
func (c *xlsx) sparklines(root *xnode, vals map[[2]int]xlsxValue) map[[2]int]*xlsxSparkline {
	out := map[[2]int]*xlsxSparkline{}
	for _, ext := range root.child("extLst").all("ext") {
		for _, gn := range ext.child("sparklineGroups").all("sparklineGroup") {
			g := c.sparkGroup(gn)
			var group []*xlsxSparkline
			for _, sn := range gn.child("sparklines").all("sparkline") {
				if len(out) >= xlsxMaxSparklines {
					return out
				}
				a, ok := areaOf(strings.TrimSpace(sn.child("sqref").content()))
				if !ok {
					continue
				}
				s := &xlsxSparkline{g: g, vals: c.sparkValues(strings.TrimSpace(sn.child("f").content()), vals, g.empty)}
				if g.rightToLeft {
					slices.Reverse(s.vals)
				}
				s.lo, s.hi = valueRange(s.vals)
				out[[2]int{a.x0, a.y0}] = s
				group = append(group, s)
			}
			sparkAxes(gn, group)
		}
	}
	return out
}

// sparkGroup reads a sparkline group's kind, its empty cells, its line,
// its marked points and its colours, ECMA-376's [MS-XLSX] defaults
// where it says none.
func (c *xlsx) sparkGroup(n *xnode) *xlsxSparkGroup {
	flag := func(name string) bool { return attrOn(n.at(name)) }
	g := &xlsxSparkGroup{kind: n.at("type"), empty: n.at("displayEmptyCellsAs"), weight: 0.75,
		markers: flag("markers"), high: flag("high"), low: flag("low"), first: flag("first"), last: flag("last"),
		negative: flag("negative"), axis: flag("displayXAxis"), rightToLeft: flag("rightToLeft")}
	if g.kind != "column" && g.kind != "stacked" {
		g.kind = "line"
	}
	if g.empty != "gap" && g.empty != "span" {
		g.empty = "zero"
	}
	if w, ok := chartNumber(n.at("lineWeight")); ok && w > 0 && w <= 72 {
		g.weight = w
	}
	color := func(name, fallback string) string {
		if col := c.color(n.child(name)); col != "" {
			return col
		}
		return fallback
	}
	g.series = color("colorSeries", "#376092")
	g.negColor = color("colorNegative", "#d00000")
	g.axisColor = color("colorAxis", "#000000")
	g.markerColor = color("colorMarkers", g.series)
	g.firstColor = color("colorFirst", g.series)
	g.lastColor = color("colorLast", g.series)
	g.highColor = color("colorHigh", g.series)
	g.lowColor = color("colorLow", g.series)
	return g
}

// sparkAxes sets the range each sparkline of a group runs over, as the
// group's minAxisType and maxAxisType say: its own values' (individual,
// the default), its group's (group), or the value the group fixes
// (custom, manualMin and manualMax).
func sparkAxes(n *xnode, group []*xlsxSparkline) {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, s := range group {
		lo, hi = math.Min(lo, s.lo), math.Max(hi, s.hi)
	}
	for _, s := range group {
		switch n.at("minAxisType") {
		case "group":
			s.lo = lo
		case "custom":
			if v, ok := chartNumber(n.at("manualMin")); ok {
				s.lo = v
			}
		}
		switch n.at("maxAxisType") {
		case "group":
			s.hi = hi
		case "custom":
			if v, ok := chartNumber(n.at("manualMax")); ok {
				s.hi = v
			}
		}
	}
}

// valueRange is the least and most of vals, NaN where it has none.
func valueRange(vals []float64) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, v := range vals {
		if !math.IsNaN(v) {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if math.IsInf(lo, 0) {
		return math.NaN(), math.NaN()
	}
	return lo, hi
}

// sparkValues are the values of the cells a sparkline's range names, on
// the sheet whose cells hold vals or on the sheet it names, a cell with
// none NaN, or 0 where its group shows such cells as zero, at most
// xlsxMaxSparkPoints of them; nil for a range it cannot read.
func (c *xlsx) sparkValues(ref string, vals map[[2]int]xlsxValue, empty string) []float64 {
	if r, ok := c.names[strings.ToLower(ref)]; ok {
		ref = r
	}
	sheet, cells, qualified := xlsxCutSheet(ref)
	if qualified {
		part, ok := c.parts[strings.ToLower(sheet)]
		if !ok {
			return nil
		}
		vals = c.partValues(part)
	}
	a, ok := areaOf(cells)
	if !ok {
		return nil
	}
	var out []float64
	for y := a.y0; y <= a.y1; y++ {
		for x := a.x0; x <= a.x1; x++ {
			if len(out) >= xlsxMaxSparkPoints {
				return out
			}
			v, ok := vals[[2]int{x, y}]
			switch {
			case ok && v.isNum:
				out = append(out, clampValue(v.num))
			case empty == "zero":
				out = append(out, 0)
			default:
				out = append(out, math.NaN())
			}
		}
	}
	return out
}

// partValues are what the cells of the sheet at part hold, read once.
func (c *xlsx) partValues(part string) map[[2]int]xlsxValue {
	if v, ok := c.values[part]; ok {
		return v
	}
	v := map[[2]int]xlsxValue{}
	if root, err := c.o.part(part); err == nil {
		rows, _ := rowsOf(root)
		v = c.sheetValues(rows)
	}
	c.values[part] = v
	return v
}

// draw draws the sparkline over a w by h pixel cell, inset from its
// edges: a line through its points, or a column for each from 0, or
// from the bottom or top where its values run above or below 0 (the
// least of them a pixel high, as Excel draws it), or win/loss columns
// up for a gain and down for a loss, with its axis and the points it
// marks.
func (s *xlsxSparkline) draw(b *strings.Builder, w, h int) {
	n := len(s.vals)
	if n == 0 || !(s.lo <= s.hi) || w < 6 || h < 6 {
		return
	}
	const pad = 2
	left, width := float64(pad), float64(w-2*pad)
	top, height := float64(pad), float64(h-2*pad)
	lo, hi := s.lo, s.hi
	if s.g.kind == "stacked" {
		lo, hi = -1, 1
	}
	y := func(v float64) float64 {
		if hi <= lo {
			return top + float64(height/2)
		}
		v = math.Max(lo, math.Min(hi, v))
		return top + float64(height*(hi-v)/(hi-lo))
	}
	least, most := valueRange(s.vals)
	colorOf := func(i int, v float64) string {
		col := s.g.series
		switch {
		case s.g.low && v == least:
			col = s.g.lowColor
		case s.g.high && v == most:
			col = s.g.highColor
		case s.g.last && i == n-1:
			col = s.g.lastColor
		case s.g.first && i == 0:
			col = s.g.firstColor
		case s.g.negative && v < 0:
			col = s.g.negColor
		}
		return col
	}
	if s.g.kind == "line" {
		x := func(i int) float64 {
			if n == 1 {
				return left + float64(width/2)
			}
			return left + float64(width*float64(i)/float64(n-1))
		}
		var pts []string
		flush := func() {
			if len(pts) > 1 {
				b.WriteString(`<polyline points="` + strings.Join(pts, " ") + `" fill="none" stroke="` + s.g.series + `" stroke-width="` + f2(float64(s.g.weight*4)/3) + `" stroke-linejoin="round"/>`)
			}
			pts = pts[:0]
		}
		for i, v := range s.vals {
			if math.IsNaN(v) {
				if s.g.empty == "gap" {
					flush()
				}
				continue
			}
			pts = append(pts, f2(x(i))+","+f2(y(v)))
		}
		flush()
		s.axisLine(b, w, y, lo, hi)
		r := math.Max(1.5, float64(s.g.weight*4)/3)
		for i, v := range s.vals {
			if math.IsNaN(v) {
				continue
			}
			col := colorOf(i, v)
			if col == s.g.series && !s.g.markers {
				continue
			}
			if col == s.g.series {
				col = s.g.markerColor
			}
			b.WriteString(`<circle cx="` + f2(x(i)) + `" cy="` + f2(y(v)) + `" r="` + f2(r) + `" fill="` + col + `"/>`)
		}
		return
	}
	slot := width / float64(n)
	bw := math.Max(1, float64(slot*0.75))
	base := y(0)
	for i, v := range s.vals {
		if math.IsNaN(v) {
			continue
		}
		if s.g.kind == "stacked" {
			switch {
			case v > 0:
				v = 1
			case v < 0:
				v = -1
			default:
				continue
			}
		}
		y0, y1 := math.Min(base, y(v)), math.Max(base, y(v))
		if y1-y0 < 1 {
			y0 = y1 - 1
		}
		col := colorOf(i, s.vals[i])
		b.WriteString(`<rect x="` + f2(left+float64(slot*float64(i))+float64((slot-bw)/2)) + `" y="` + f2(y0) + `" width="` + f2(bw) + `" height="` + f2(y1-y0) + `" fill="` + col + `"/>`)
	}
	s.axisLine(b, w, y, lo, hi)
}

// axisLine draws the sparkline's horizontal axis, at 0, where its group
// shows it and 0 lies within the values the cell runs over.
func (s *xlsxSparkline) axisLine(b *strings.Builder, w int, y func(float64) float64, lo, hi float64) {
	if !s.g.axis || lo > 0 || hi < 0 {
		return
	}
	at := f2(y(0))
	b.WriteString(`<line x1="0" y1="` + at + `" x2="` + strconv.Itoa(w) + `" y2="` + at + `" stroke="` + s.g.axisColor + `" stroke-width="0.75"/>`)
}
