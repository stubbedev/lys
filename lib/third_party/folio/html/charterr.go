package html

import "math"

// chartErrors are a series' error bars in one direction: which way they
// run (x or y), which sides they reach (both, plus, minus), how long
// they are (a fixed value, a percentage of the value, standard
// deviations about the series' mean, standard errors, or custom
// amounts per point), whether they end without caps, and their colour.
type chartErrors struct {
	dir, sides, kind string
	val              float64
	noCap            bool
	plus, minus      []float64
	color            string
}

// readErrors reads a series' error bars, y the direction of those that
// do not say.
func (c chart) readErrors(s *xnode) []chartErrors {
	var out []chartErrors
	for _, e := range s.all("errBars") {
		er := chartErrors{dir: e.child("errDir").at("val"), sides: e.child("errBarType").at("val"), kind: e.child("errValType").at("val"), color: "#404040"}
		if er.dir == "" {
			er.dir = "y"
		}
		if er.sides == "" {
			er.sides = "both"
		}
		if v, ok := chartNumber(e.child("val").at("val")); ok {
			er.val = v
		}
		er.noCap = on(e.child("noEndCap"))
		er.plus = cachedNumbers(e.child("plus").child("numRef").child("numCache"))
		if er.plus == nil {
			er.plus = cachedNumbers(e.child("plus").child("numLit"))
		}
		er.minus = cachedNumbers(e.child("minus").child("numRef").child("numCache"))
		if er.minus == nil {
			er.minus = cachedNumbers(e.child("minus").child("numLit"))
		}
		if col, _ := c.theme.drawingColor(e.child("spPr").child("ln").child("solidFill")); col != "" {
			er.color = col
		}
		out = append(out, er)
	}
	return out
}

// span is how far error bars reach below and above value v, point i of
// vals: NaN where they say nothing of the point, or reach past
// chartMaxValue. Standard deviation bars stand about the series' mean
// rather than the point, and center says where.
func (e chartErrors) span(vals []float64, i int, v float64) (lo, hi, center float64) {
	center = v
	var down, up float64
	switch e.kind {
	case "percentage":
		down = float64(math.Abs(float64(v*e.val)) / 100)
		up = down
	case "stdDev", "stdErr":
		mean, sd, n := meanDev(vals)
		if n < 2 {
			return math.NaN(), math.NaN(), v
		}
		if e.kind == "stdDev" {
			center = mean
			down = float64(e.val * sd)
		} else {
			down = sd / math.Sqrt(float64(n))
		}
		up = down
	case "cust":
		up, down = at(e.plus, i), at(e.minus, i)
	default:
		down, up = e.val, e.val
	}
	switch e.sides {
	case "plus":
		down = 0
	case "minus":
		up = 0
	}
	if math.IsNaN(up) {
		up = 0
	}
	if math.IsNaN(down) {
		down = 0
	}
	lo, hi = center-math.Abs(down), center+math.Abs(up)
	if !(math.Abs(lo) <= chartMaxValue && math.Abs(hi) <= chartMaxValue) {
		return math.NaN(), math.NaN(), v
	}
	return lo, hi, center
}

// at is vals[i], 0 past its end or where it has none.
func at(vals []float64, i int) float64 {
	if i < 0 || i >= len(vals) || math.IsNaN(vals[i]) {
		return 0
	}
	return vals[i]
}

// meanDev is the mean and sample standard deviation of the values of
// vals, and how many there are.
func meanDev(vals []float64) (mean, sd float64, n int) {
	sum := 0.0
	for _, v := range vals {
		if !math.IsNaN(v) {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0, 0, 0
	}
	mean = sum / float64(n)
	for _, v := range vals {
		if !math.IsNaN(v) {
			sd += float64((v - mean) * (v - mean))
		}
	}
	if n > 1 {
		sd = math.Sqrt(sd / float64(n-1))
	}
	return mean, sd, n
}

// errorBar draws one error bar from (x0, y0) to (x1, y1), capped at
// both ends across its run unless it has no caps.
func (d *chartDraw) errorBar(e chartErrors, x0, y0, x1, y1 float64) {
	d.b.WriteString(`<line x1="` + f2(x0) + `" y1="` + f2(y0) + `" x2="` + f2(x1) + `" y2="` + f2(y1) + `" stroke="` + e.color + `"/>`)
	if e.noCap {
		return
	}
	const capPx = 4
	vertical := x0 == x1
	for _, p := range [][2]float64{{x0, y0}, {x1, y1}} {
		if vertical {
			d.b.WriteString(`<line x1="` + f2(p[0]-capPx) + `" y1="` + f2(p[1]) + `" x2="` + f2(p[0]+capPx) + `" y2="` + f2(p[1]) + `" stroke="` + e.color + `"/>`)
		} else {
			d.b.WriteString(`<line x1="` + f2(p[0]) + `" y1="` + f2(p[1]-capPx) + `" x2="` + f2(p[0]) + `" y2="` + f2(p[1]+capPx) + `" stroke="` + e.color + `"/>`)
		}
	}
}

// valueErrors draws a category series' value error bars for point i
// of value v, at pos across the category axis.
func (d *chartDraw) valueErrors(a *chartAxes, s chartSeries, i int, v, pos float64) {
	for _, e := range s.errors {
		if e.dir != "y" {
			continue
		}
		lo, hi, _ := e.span(s.vals, i, v)
		if math.IsNaN(lo) {
			continue
		}
		if a.horiz {
			d.errorBar(e, a.valuePos(lo), pos, a.valuePos(hi), pos)
			continue
		}
		d.errorBar(e, pos, a.valuePos(lo), pos, a.valuePos(hi))
	}
}

// pointErrors draws a scatter series' error bars for point i at x, y
// both ways, px and py mapping values to where they show.
func (d *chartDraw) pointErrors(s chartSeries, i int, x, y float64, px, py func(float64) float64) {
	for _, e := range s.errors {
		if e.dir == "x" {
			lo, hi, _ := e.span(s.xs, i, x)
			if !math.IsNaN(lo) {
				d.errorBar(e, px(lo), py(y), px(hi), py(y))
			}
			continue
		}
		lo, hi, _ := e.span(s.vals, i, y)
		if !math.IsNaN(lo) {
			d.errorBar(e, px(x), py(lo), px(x), py(hi))
		}
	}
}
