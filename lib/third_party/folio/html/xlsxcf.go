package html

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// xlsxMaxRuleCells bounds the cells a sheet's conditional formats are
// worked out for.
const xlsxMaxRuleCells = 1 << 20

// xlsxValue is what a cell holds, as conditional formats compare it: a
// number, or a text (a logical value or an error as Excel writes it).
type xlsxValue struct {
	num   float64
	isNum bool
	text  string
	err   bool
}

// xlsxCF is what a sheet's conditional formats make of one cell: the
// fill and font its rules give it, a data bar's length (0 to 1) and
// colour, and an icon's picture.
type xlsxCF struct {
	fill, font string
	bar        float64
	barColor   string
	icon       string
}

// xlsxDXF is a differential format, a rule's or a table style's: its
// font's CSS, its fill's colour and its borders by side, each a CSS
// border's value, "" for none.
type xlsxDXF struct {
	font, fill string
	border     [xlsxSides]string
}

// xlsxSide is a side of a cell's border a differential format sets: one
// of its four, or, over a range, the lines between its rows
// (horizontal) and its columns (vertical).
type xlsxSide int

const (
	sideLeft xlsxSide = iota
	sideRight
	sideTop
	sideBottom
	sideHorizontal
	sideVertical
	xlsxSides
)

// xlsxSideNames are the sides' elements in a border.
var xlsxSideNames = [xlsxSides]string{"left", "right", "top", "bottom", "horizontal", "vertical"}

// readDXFs reads the differential formats of the style table at root.
func (c *xlsx) readDXFs(root *xnode) {
	for _, d := range root.child("dxfs").all("dxf") {
		c.dxfs = append(c.dxfs, c.dxf(d))
	}
}

// dxf reads a differential format.
func (c *xlsx) dxf(d *xnode) xlsxDXF {
	var f xlsxDXF
	if n := d.child("font"); n != nil {
		f.font = c.fontCSS(n)
	}
	if p := d.child("fill").child("patternFill"); p != nil {
		if col := c.color(p.child("bgColor")); col != "" {
			f.fill = col
		} else {
			f.fill = c.color(p.child("fgColor"))
		}
	}
	for side, name := range xlsxSideNames {
		n := d.child("border").child(name)
		style, ok := xlsxBorderStyles[n.at("style")]
		if !ok {
			continue
		}
		col := c.color(n.child("color"))
		if col == "" {
			col = "#000000"
		}
		f.border[side] = style + " " + col
	}
	return f
}

// sheetValues are what the cells of a sheet's rows hold, by column and
// row.
func (c *xlsx) sheetValues(rows []xlsxRow) map[[2]int]xlsxValue {
	vals := map[[2]int]xlsxValue{}
	for _, r := range rows {
		for i, cell := range r.cells {
			x := r.cols[i]
			if len(vals) < xlsxMaxRuleCells {
				vals[[2]int{x, r.at}] = c.cellValue(cell)
			}
		}
	}
	return vals
}

// cellValue is what cell holds.
func (c *xlsx) cellValue(cell *xnode) xlsxValue {
	raw := ""
	if v := cell.child("v"); v != nil {
		raw = strings.TrimSpace(v.text)
	}
	switch cell.at("t") {
	case "s":
		if i, err := strconv.Atoi(raw); err == nil && i >= 0 && i < len(c.shared) {
			return xlsxValue{text: unescapeMarkup(stripTags(c.shared[i]))}
		}
		return xlsxValue{}
	case "inlineStr":
		return xlsxValue{text: unescapeMarkup(stripTags(c.runsHTML(cell.child("is"))))}
	case "str":
		return xlsxValue{text: cell.child("v").content()}
	case "b":
		if raw == "1" || strings.EqualFold(raw, "true") {
			return xlsxValue{text: "TRUE"}
		}
		return xlsxValue{text: "FALSE"}
	case "e":
		return xlsxValue{text: raw, err: true}
	}
	if n, err := strconv.ParseFloat(raw, 64); err == nil {
		return xlsxValue{num: n, isNum: true}
	}
	return xlsxValue{text: raw}
}

// xlsxRule is one conditional formatting rule and the cells it covers.
type xlsxRule struct {
	n        *xnode
	priority int
	cells    [][2]int
}

// conditionalFormats works out what a sheet's conditional formatting
// makes of each cell it covers, its rules in priority order: a rule
// takes a property no rule before it set, and stopIfTrue ends a cell's
// rules where it holds.
func (c *xlsx) conditionalFormats(root *xnode, vals map[[2]int]xlsxValue) map[[2]int]xlsxCF {
	var rules []xlsxRule
	budget := xlsxMaxRuleCells
	for _, cf := range root.all("conditionalFormatting") {
		cells := sqrefCells(cf.at("sqref"), vals, &budget)
		for _, r := range cf.all("cfRule") {
			p, _ := strconv.Atoi(r.at("priority"))
			rules = append(rules, xlsxRule{n: r, priority: p, cells: cells})
		}
	}
	slices.SortStableFunc(rules, func(a, b xlsxRule) int { return a.priority - b.priority })
	out := map[[2]int]xlsxCF{}
	stopped := map[[2]int]bool{}
	for _, r := range rules {
		c.applyRule(r, vals, out, stopped)
	}
	return out
}

// sqrefCells are the cells the ranges of sqref cover, apart by spaces:
// in a range of at most 64 columns and 1024 rows every cell, in a
// larger one those that hold a value, in rows then columns, budget
// cells at most, which it spends.
func sqrefCells(sqref string, vals map[[2]int]xlsxValue, budget *int) [][2]int {
	var cells [][2]int
	add := func(at [2]int) {
		if *budget > 0 {
			cells = append(cells, at)
			*budget--
		}
	}
	for _, ref := range strings.Fields(sqref) {
		a, ok := areaOf(ref)
		if !ok {
			continue
		}
		if a.x1-a.x0 < 64 && a.y1-a.y0 < 1024 {
			for y := a.y0; y <= a.y1; y++ {
				for x := a.x0; x <= a.x1; x++ {
					add([2]int{x, y})
				}
			}
			continue
		}
		var held [][2]int
		for at := range vals {
			if at[0] >= a.x0 && at[0] <= a.x1 && at[1] >= a.y0 && at[1] <= a.y1 {
				held = append(held, at)
			}
		}
		slices.SortFunc(held, func(p, q [2]int) int { return cmp.Or(p[1]-q[1], p[0]-q[0]) })
		for _, at := range held {
			add(at)
		}
	}
	return cells
}

// numbers are the numbers among cells.
func numbers(cells [][2]int, vals map[[2]int]xlsxValue) []float64 {
	var out []float64
	for _, at := range cells {
		if v := vals[at]; v.isNum {
			out = append(out, v.num)
		}
	}
	return out
}

// applyRule sets what rule r makes of each cell it holds for, where a
// rule before it set nothing of the same.
func (c *xlsx) applyRule(r xlsxRule, vals map[[2]int]xlsxValue, out map[[2]int]xlsxCF, stopped map[[2]int]bool) {
	n := r.n
	switch n.at("type") {
	case "colorScale":
		c.colorScale(n.child("colorScale"), r.cells, vals, out, stopped)
		return
	case "dataBar":
		c.dataBar(n.child("dataBar"), r.cells, vals, out, stopped)
		return
	case "iconSet":
		c.iconSet(n.child("iconSet"), r.cells, vals, out, stopped)
		return
	}
	holds := c.ruleTest(n, r.cells, vals)
	if holds == nil {
		return
	}
	var dxf xlsxDXF
	if i, err := strconv.Atoi(n.at("dxfId")); err == nil && i >= 0 && i < len(c.dxfs) {
		dxf = c.dxfs[i]
	}
	stop := n.at("stopIfTrue") == "1" || n.at("stopIfTrue") == "true"
	for _, at := range r.cells {
		if stopped[at] || !holds(vals[at]) {
			continue
		}
		cf := out[at]
		if cf.fill == "" {
			cf.fill = dxf.fill
		}
		if cf.font == "" {
			cf.font = dxf.font
		}
		out[at] = cf
		if stop {
			stopped[at] = true
		}
	}
}

// ruleTest is whether a rule of the kinds that style a cell holds for a
// value; nil for a rule it cannot tell (a formula, a time period).
func (c *xlsx) ruleTest(n *xnode, cells [][2]int, vals map[[2]int]xlsxValue) func(xlsxValue) bool {
	formulas := n.all("formula")
	operand := func(i int) (xlsxValue, bool) {
		if i >= len(formulas) {
			return xlsxValue{}, false
		}
		return formulaValue(strings.TrimSpace(formulas[i].text), vals)
	}
	text := strings.ToLower(n.at("text"))
	switch n.at("type") {
	case "cellIs":
		a, ok := operand(0)
		if !ok {
			return nil
		}
		b, _ := operand(1)
		op := n.at("operator")
		return func(v xlsxValue) bool { return compareOp(op, v, a, b) }
	case "containsText":
		return func(v xlsxValue) bool { return strings.Contains(strings.ToLower(valueText(v)), text) }
	case "notContainsText":
		return func(v xlsxValue) bool { return !strings.Contains(strings.ToLower(valueText(v)), text) }
	case "beginsWith":
		return func(v xlsxValue) bool { return strings.HasPrefix(strings.ToLower(valueText(v)), text) }
	case "endsWith":
		return func(v xlsxValue) bool { return strings.HasSuffix(strings.ToLower(valueText(v)), text) }
	case "containsBlanks":
		return func(v xlsxValue) bool { return !v.isNum && strings.TrimSpace(v.text) == "" }
	case "notContainsBlanks":
		return func(v xlsxValue) bool { return v.isNum || strings.TrimSpace(v.text) != "" }
	case "containsErrors":
		return func(v xlsxValue) bool { return v.err }
	case "notContainsErrors":
		return func(v xlsxValue) bool { return !v.err }
	case "top10":
		return topTest(n, numbers(cells, vals))
	case "aboveAverage":
		return averageTest(n, numbers(cells, vals))
	case "duplicateValues", "uniqueValues":
		seen := map[string]int{}
		for _, at := range cells {
			if v, ok := vals[at]; ok && (v.isNum || v.text != "") {
				seen[strings.ToLower(valueText(v))]++
			}
		}
		dup := n.at("type") == "duplicateValues"
		return func(v xlsxValue) bool {
			k := seen[strings.ToLower(valueText(v))]
			return (v.isNum || v.text != "") && (k > 1) == dup
		}
	}
	return nil
}

// valueText is a value as text: a number as General writes it.
func valueText(v xlsxValue) string {
	if v.isNum {
		return generalNumber(v.num)
	}
	return v.text
}

// formulaValue is the value a rule's formula stands for, when it is a
// number, a quoted text or a reference to a cell; false for any other.
func formulaValue(f string, vals map[[2]int]xlsxValue) (xlsxValue, bool) {
	if n, err := strconv.ParseFloat(f, 64); err == nil {
		return xlsxValue{num: n, isNum: true}, true
	}
	if t, ok := xlsxStringArg(f + ")"); ok {
		return xlsxValue{text: t}, true
	}
	if x, y := cellRef(strings.ReplaceAll(f, "$", "")); x >= 0 {
		return vals[[2]int{x, y}], true
	}
	return xlsxValue{}, false
}

// compareOp is whether v stands in relation op to a (and b, for between
// and notBetween), numbers by value and texts without regard to case.
func compareOp(op string, v, a, b xlsxValue) bool {
	cmp := func(x, y xlsxValue) (int, bool) {
		switch {
		case x.isNum && y.isNum:
			switch {
			case x.num < y.num:
				return -1, true
			case x.num > y.num:
				return 1, true
			}
			return 0, true
		case !x.isNum && !y.isNum:
			return strings.Compare(strings.ToLower(x.text), strings.ToLower(y.text)), true
		}
		return 0, false
	}
	ca, okA := cmp(v, a)
	switch op {
	case "between", "notBetween":
		cb, okB := cmp(v, b)
		lo, hi := ca, cb
		if c2, ok := cmp(a, b); ok && c2 > 0 {
			lo, hi = cb, ca
		}
		in := okA && okB && lo >= 0 && hi <= 0
		return in == (op == "between")
	case "notEqual":
		return !okA || ca != 0
	}
	if !okA {
		return false
	}
	switch op {
	case "lessThan":
		return ca < 0
	case "lessThanOrEqual":
		return ca <= 0
	case "equal":
		return ca == 0
	case "greaterThanOrEqual":
		return ca >= 0
	case "greaterThan":
		return ca > 0
	}
	return false
}

// topTest is whether a value is among the top (or bottom) rank values,
// or rank percent of them, of nums.
func topTest(n *xnode, nums []float64) func(xlsxValue) bool {
	if len(nums) == 0 {
		return func(xlsxValue) bool { return false }
	}
	rank, err := strconv.Atoi(n.at("rank"))
	if err != nil || rank < 1 {
		rank = 10
	}
	sorted := slices.Sorted(slices.Values(nums))
	bottom := n.at("bottom") == "1" || n.at("bottom") == "true"
	if !bottom {
		slices.Reverse(sorted)
	}
	if n.at("percent") == "1" || n.at("percent") == "true" {
		rank = max(1, int(float64(float64(len(sorted)*min(rank, 100))/100)))
	}
	edge := sorted[min(rank, len(sorted))-1]
	return func(v xlsxValue) bool {
		if !v.isNum {
			return false
		}
		if bottom {
			return v.num <= edge
		}
		return v.num >= edge
	}
}

// averageTest is whether a value lies above (or below) the average of
// nums, or as many standard deviations from it as the rule says.
func averageTest(n *xnode, nums []float64) func(xlsxValue) bool {
	if len(nums) == 0 {
		return func(xlsxValue) bool { return false }
	}
	sum := 0.0
	for _, v := range nums {
		sum += v
	}
	mean := sum / float64(len(nums))
	above := n.at("aboveAverage") != "0" && n.at("aboveAverage") != "false"
	equal := n.at("equalAverage") == "1" || n.at("equalAverage") == "true"
	edge := mean
	if sd, err := strconv.Atoi(n.at("stdDev")); err == nil && sd > 0 {
		dev := 0.0
		for _, v := range nums {
			dev += float64((v - mean) * (v - mean))
		}
		dev = math.Sqrt(dev / float64(len(nums)))
		if above {
			edge += float64(float64(sd) * dev)
		} else {
			edge -= float64(float64(sd) * dev)
		}
	}
	return func(v xlsxValue) bool {
		switch {
		case !v.isNum:
			return false
		case v.num == edge:
			return equal
		case above:
			return v.num > edge
		}
		return v.num < edge
	}
}

// thresholds are the values a scale's, bar's or icon set's cfvo
// elements stand for over nums.
func thresholds(cfvos []*xnode, nums []float64, vals map[[2]int]xlsxValue) []float64 {
	sorted := slices.Sorted(slices.Values(nums))
	lo, hi := sorted[0], sorted[len(sorted)-1]
	out := make([]float64, len(cfvos))
	for i, v := range cfvos {
		f, ok := formulaValue(v.at("val"), vals)
		val := f.num
		switch v.at("type") {
		case "min", "autoMin":
			val = lo
		case "max", "autoMax":
			val = hi
		case "percent":
			val = lo + float64(float64((hi-lo)*val)/100)
		case "percentile":
			val = percentile(sorted, float64(val/100))
		default:
			if !ok || !f.isNum {
				val = lo + float64(float64(hi-lo)*float64(i))/float64(max(len(cfvos)-1, 1))
			}
		}
		out[i] = val
	}
	return out
}

// percentile is the p'th percentile of sorted, interpolating as
// PERCENTILE.INC does.
func percentile(sorted []float64, p float64) float64 {
	p = math.Max(0, math.Min(1, p))
	at := float64(p * float64(len(sorted)-1))
	i := int(math.Floor(at))
	if i+1 >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	return sorted[i] + float64((at-float64(i))*(sorted[i+1]-sorted[i]))
}

// colorScale shades each number between the scale's colours at its
// thresholds.
func (c *xlsx) colorScale(s *xnode, cells [][2]int, vals map[[2]int]xlsxValue, out map[[2]int]xlsxCF, stopped map[[2]int]bool) {
	nums := numbers(cells, vals)
	cfvos, colors := s.all("cfvo"), s.all("color")
	if len(nums) == 0 || len(cfvos) < 2 || len(colors) != len(cfvos) {
		return
	}
	at := thresholds(cfvos, nums, vals)
	hexes := make([]string, len(colors))
	for i, col := range colors {
		hexes[i] = c.color(col)
	}
	for _, cell := range cells {
		v := vals[cell]
		cf := out[cell]
		if stopped[cell] || !v.isNum || cf.fill != "" {
			continue
		}
		cf.fill = scaleColor(v.num, at, hexes)
		out[cell] = cf
	}
}

// scaleColor is the colour num takes between the colours at the
// thresholds at.
func scaleColor(num float64, at []float64, hexes []string) string {
	if num <= at[0] {
		return hexes[0]
	}
	for i := 1; i < len(at); i++ {
		if num <= at[i] {
			span := at[i] - at[i-1]
			f := 1.0
			if span > 0 {
				f = (num - at[i-1]) / span
			}
			return blend(hexes[i], hexes[i-1], f)
		}
	}
	return hexes[len(hexes)-1]
}

// dataBar gives each number a bar as long as it stands between the
// bar's thresholds, at least a tenth of the cell.
func (c *xlsx) dataBar(s *xnode, cells [][2]int, vals map[[2]int]xlsxValue, out map[[2]int]xlsxCF, stopped map[[2]int]bool) {
	nums := numbers(cells, vals)
	cfvos := s.all("cfvo")
	if len(nums) == 0 || len(cfvos) != 2 {
		return
	}
	at := thresholds(cfvos, nums, vals)
	col := c.color(s.child("color"))
	if col == "" {
		col = "#638ec6"
	}
	for _, cell := range cells {
		v := vals[cell]
		cf := out[cell]
		if stopped[cell] || !v.isNum || cf.barColor != "" {
			continue
		}
		f := 1.0
		if at[1] > at[0] {
			f = (v.num - at[0]) / (at[1] - at[0])
		}
		cf.bar, cf.barColor = math.Max(0.1, math.Min(1, f)), col
		out[cell] = cf
	}
}

// iconSet gives each number the icon of the band of thresholds it
// reaches.
func (c *xlsx) iconSet(s *xnode, cells [][2]int, vals map[[2]int]xlsxValue, out map[[2]int]xlsxCF, stopped map[[2]int]bool) {
	nums := numbers(cells, vals)
	cfvos := s.all("cfvo")
	name := s.at("iconSet")
	if name == "" {
		name = "3TrafficLights1"
	}
	icons, ok := xlsxIconSets[name]
	if len(nums) == 0 || !ok || len(cfvos) != len(icons) {
		return
	}
	at := thresholds(cfvos, nums, vals)
	reverse := s.at("reverse") == "1" || s.at("reverse") == "true"
	for _, cell := range cells {
		v := vals[cell]
		cf := out[cell]
		if stopped[cell] || !v.isNum || cf.icon != "" {
			continue
		}
		band := 0
		for i := 1; i < len(at); i++ {
			gte := cfvos[i].at("gte") != "0" && cfvos[i].at("gte") != "false"
			if v.num > at[i] || gte && v.num == at[i] {
				band = i
			}
		}
		if reverse {
			band = len(icons) - 1 - band
		}
		cf.icon = c.iconPart(name, band, icons[band])
		out[cell] = cf
	}
}

// xlsxIcon is one icon of a set: its shape and colour.
type xlsxIcon struct{ shape, color string }

// The colours icon sets draw in.
const (
	iconRed    = "#d9483b"
	iconYellow = "#f2b632"
	iconGreen  = "#58a55c"
	iconGray   = "#8c8c8c"
	iconBlack  = "#404040"
)

// xlsxIconSets are Excel's icon sets, lowest band first.
var xlsxIconSets = map[string][]xlsxIcon{
	"3Arrows":         {{"down", iconRed}, {"right", iconYellow}, {"up", iconGreen}},
	"3ArrowsGray":     {{"down", iconGray}, {"right", iconGray}, {"up", iconGray}},
	"3Triangles":      {{"tdown", iconRed}, {"dash", iconYellow}, {"tup", iconGreen}},
	"3Flags":          {{"flag", iconRed}, {"flag", iconYellow}, {"flag", iconGreen}},
	"3TrafficLights1": {{"circle", iconRed}, {"circle", iconYellow}, {"circle", iconGreen}},
	"3TrafficLights2": {{"circle", iconRed}, {"circle", iconYellow}, {"circle", iconGreen}},
	"3Signs":          {{"diamond", iconRed}, {"tup", iconYellow}, {"circle", iconGreen}},
	"3Symbols":        {{"cross", iconRed}, {"bang", iconYellow}, {"check", iconGreen}},
	"3Symbols2":       {{"cross", iconRed}, {"bang", iconYellow}, {"check", iconGreen}},
	"3Stars":          {{"star0", iconYellow}, {"star1", iconYellow}, {"star2", iconYellow}},
	"4Arrows":         {{"down", iconRed}, {"downright", iconYellow}, {"upright", iconYellow}, {"up", iconGreen}},
	"4ArrowsGray":     {{"down", iconGray}, {"downright", iconGray}, {"upright", iconGray}, {"up", iconGray}},
	"4RedToBlack":     {{"circle", iconBlack}, {"circle", iconGray}, {"circle", "#e6a0a0"}, {"circle", iconRed}},
	"4Rating":         {{"bars1", iconBlack}, {"bars2", iconBlack}, {"bars3", iconBlack}, {"bars4", iconBlack}},
	"4TrafficLights":  {{"circle", iconBlack}, {"circle", iconRed}, {"circle", iconYellow}, {"circle", iconGreen}},
	"5Arrows":         {{"down", iconRed}, {"downright", iconYellow}, {"right", iconYellow}, {"upright", iconYellow}, {"up", iconGreen}},
	"5ArrowsGray":     {{"down", iconGray}, {"downright", iconGray}, {"right", iconGray}, {"upright", iconGray}, {"up", iconGray}},
	"5Rating":         {{"bars0", iconBlack}, {"bars1", iconBlack}, {"bars2", iconBlack}, {"bars3", iconBlack}, {"bars4", iconBlack}},
	"5Quarters":       {{"q0", iconBlack}, {"q1", iconBlack}, {"q2", iconBlack}, {"q3", iconBlack}, {"q4", iconBlack}},
	"5Boxes":          {{"boxes0", iconBlack}, {"boxes1", iconBlack}, {"boxes2", iconBlack}, {"boxes3", iconBlack}, {"boxes4", iconBlack}},
}

// iconShapes draw an icon's shape on a 16 unit square in its colour.
var iconShapes = map[string]string{
	"up":        `<path d="M8 1 15 9H10.5V15H5.5V9H1Z" fill="C"/>`,
	"down":      `<path d="M8 15 15 7H10.5V1H5.5V7H1Z" fill="C"/>`,
	"right":     `<path d="M15 8 7 1V5.5H1V10.5H7V15Z" fill="C"/>`,
	"upright":   `<path d="M14 2V12L10.5 8.5 4.5 14.5 1.5 11.5 7.5 5.5 4 2Z" fill="C"/>`,
	"downright": `<path d="M14 14V4L10.5 7.5 4.5 1.5 1.5 4.5 7.5 10.5 4 14Z" fill="C"/>`,
	"tup":       `<path d="M8 3 14 13H2Z" fill="C"/>`,
	"tdown":     `<path d="M8 13 14 3H2Z" fill="C"/>`,
	"dash":      `<rect x="3" y="6.5" width="10" height="3" fill="C"/>`,
	"flag":      `<path d="M3 1V15H4.5V9H13L10.5 5 13 1Z" fill="C"/>`,
	"circle":    `<circle cx="8" cy="8" r="6.5" fill="C"/>`,
	"diamond":   `<path d="M8 1 15 8 8 15 1 8Z" fill="C"/>`,
	"cross":     `<circle cx="8" cy="8" r="7" fill="C"/><path d="M5 5 11 11M11 5 5 11" stroke="#fff" stroke-width="2"/>`,
	"bang":      `<circle cx="8" cy="8" r="7" fill="C"/><path d="M8 3.5V9.5M8 11V12.5" stroke="#fff" stroke-width="2"/>`,
	"check":     `<circle cx="8" cy="8" r="7" fill="C"/><path d="M4.5 8.5 7 11 11.5 5.5" stroke="#fff" stroke-width="2" fill="none"/>`,
	"star0":     `<path d="M8 1 10 6H15L11 9.5 12.5 15 8 11.5 3.5 15 5 9.5 1 6H6Z" fill="none" stroke="C"/>`,
	"star1":     `<path d="M8 1 10 6H15L11 9.5 12.5 15 8 11.5 3.5 15 5 9.5 1 6H6Z" fill="none" stroke="C"/><path d="M8 1V11.5L3.5 15 5 9.5 1 6H6Z" fill="C"/>`,
	"star2":     `<path d="M8 1 10 6H15L11 9.5 12.5 15 8 11.5 3.5 15 5 9.5 1 6H6Z" fill="C"/>`,
}

func init() {
	for n := range 5 {
		var bars, boxes strings.Builder
		for i := range 4 {
			fill := "C"
			if i >= n {
				fill = "#d0d0d0"
			}
			h := 3 * (i + 1)
			bars.WriteString(`<rect x="` + strconv.Itoa(1+4*i) + `" y="` + strconv.Itoa(15-h) + `" width="3" height="` + strconv.Itoa(h) + `" fill="` + fill + `"/>`)
			boxes.WriteString(`<rect x="` + strconv.Itoa(1+7*(i%2)) + `" y="` + strconv.Itoa(1+7*(i/2)) + `" width="6" height="6" fill="` + fill + `"/>`)
		}
		iconShapes["bars"+strconv.Itoa(n)] = bars.String()
		iconShapes["boxes"+strconv.Itoa(n)] = boxes.String()
		var q string
		switch n {
		case 0:
			q = `<circle cx="8" cy="8" r="6.5" fill="none" stroke="C"/>`
		case 4:
			q = `<circle cx="8" cy="8" r="6.5" fill="C"/>`
		default:
			a := float64(float64(float64(n)*math.Pi) / 2)
			x, y := 8+float64(6.5*gomath.Sin(a)), 8-float64(6.5*gomath.Cos(a))
			large := "0"
			if n > 2 {
				large = "1"
			}
			q = `<circle cx="8" cy="8" r="6.5" fill="none" stroke="C"/><path d="M8 8V1.5A6.5 6.5 0 ` + large + ` 1 ` +
				strconv.FormatFloat(x, 'f', 2, 64) + " " + strconv.FormatFloat(y, 'f', 2, 64) + `Z" fill="C"/>`
		}
		iconShapes["q"+strconv.Itoa(n)] = q
	}
}

// iconPart is the picture of band's icon of the set name, a part of its
// own, written once.
func (c *xlsx) iconPart(name string, band int, icon xlsxIcon) string {
	part := "icon-" + name + "-" + strconv.Itoa(band) + ".svg"
	if _, done := c.pages[part]; !done {
		c.pages[part] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16">` +
			strings.ReplaceAll(iconShapes[icon.shape], `"C"`, `"`+icon.color+`"`) + "</svg>")
	}
	return part
}
