package html

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// chartTrend is a series' trendline: its kind, a polynomial's order or
// a moving average's period, how far it reaches past the series either
// way (in x units, never below 0 nor past chartMaxValue), and its
// colour.
type chartTrend struct {
	kind              string
	order, period     int
	forward, backward float64
	color             string
}

// readTrends reads a series' trendlines, coloured by their own line or
// the series'.
func (c chart) readTrends(s *xnode, color string) []chartTrend {
	var out []chartTrend
	for _, t := range s.all("trendline") {
		tr := chartTrend{kind: t.child("trendlineType").at("val"), color: color}
		tr.order, _ = strconv.Atoi(t.child("order").at("val"))
		tr.order = max(2, min(tr.order, 6))
		tr.period, _ = strconv.Atoi(t.child("period").at("val"))
		tr.period = max(2, min(tr.period, 255))
		tr.forward, tr.backward = trendReach(t.child("forward")), trendReach(t.child("backward"))
		if col, _ := c.theme.drawingColor(t.child("spPr").child("ln").child("solidFill")); col != "" {
			tr.color = col
		}
		out = append(out, tr)
	}
	return out
}

// trendReach is how far a trendline's forward or backward element
// reaches: its value, 0 for none, for one below 0 and for one past
// chartMaxValue.
func trendReach(n *xnode) float64 {
	if v, ok := chartNumber(n.at("val")); ok && v > 0 {
		return v
	}
	return 0
}

// fit is the curve a trendline of kind fits to the points xs, ys, as
// Excel fits it: by least squares on the values (linear, polynomial),
// on their logarithms (exponential, logarithmic, power); nil where too
// few points, or points of the wrong sign, leave none.
func (t chartTrend) fit(xs, ys []float64) func(float64) float64 {
	var px, py []float64
	for i := range min(len(xs), len(ys)) {
		x, y := xs[i], ys[i]
		if math.IsNaN(x) || math.IsNaN(y) {
			continue
		}
		switch t.kind {
		case "exp":
			if y <= 0 {
				return nil
			}
			y = gomath.Log(y)
		case "log":
			if x <= 0 {
				return nil
			}
			x = gomath.Log(x)
		case "power":
			if x <= 0 || y <= 0 {
				return nil
			}
			x, y = gomath.Log(x), gomath.Log(y)
		}
		px, py = append(px, x), append(py, y)
	}
	order := 1
	if t.kind == "poly" {
		order = t.order
	}
	coef := leastSquares(px, py, order)
	if coef == nil {
		return nil
	}
	poly := func(x float64) float64 {
		y := 0.0
		for i := len(coef) - 1; i >= 0; i-- {
			y = float64(y*x) + coef[i]
		}
		return y
	}
	switch t.kind {
	case "exp":
		return func(x float64) float64 { return gomath.Exp(poly(x)) }
	case "log":
		return func(x float64) float64 { return poly(gomath.Log(x)) }
	case "power":
		return func(x float64) float64 { return gomath.Exp(poly(gomath.Log(x))) }
	}
	return poly
}

// leastSquares is the coefficients, constant first, of the polynomial
// of order that fits the points best; nil for fewer points than it has
// coefficients, or points that leave it undetermined.
func leastSquares(xs, ys []float64, order int) []float64 {
	n := order + 1
	if len(xs) < n {
		return nil
	}
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n+1)
	}
	for k, x := range xs {
		pow := make([]float64, 2*n)
		pow[0] = 1
		for j := 1; j < len(pow); j++ {
			pow[j] = float64(pow[j-1] * x)
		}
		for i := range n {
			for j := range n {
				m[i][j] += pow[i+j]
			}
			m[i][n] += float64(pow[i] * ys[k])
		}
	}
	for c := range n {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(m[r][c]) > math.Abs(m[p][c]) {
				p = r
			}
		}
		if math.Abs(m[p][c]) < 1e-12 {
			return nil
		}
		m[c], m[p] = m[p], m[c]
		for r := range n {
			if r == c {
				continue
			}
			f := m[r][c] / m[c][c]
			for j := c; j <= n; j++ {
				m[r][j] -= float64(f * m[c][j])
			}
		}
	}
	out := make([]float64, n)
	for i := range n {
		out[i] = m[i][n] / m[i][i]
	}
	return out
}

// movingAverage is each point's average with the period-1 before it,
// NaN for the first period-1 points.
func movingAverage(ys []float64, period int) []float64 {
	out := make([]float64, len(ys))
	for i := range ys {
		out[i] = math.NaN()
		if i+1 < period {
			continue
		}
		sum, n := 0.0, 0
		for _, v := range ys[i+1-period : i+1] {
			if !math.IsNaN(v) {
				sum += v
				n++
			}
		}
		if n > 0 {
			out[i] = sum / float64(n)
		}
	}
	return out
}

// trends draws a series' trendlines: x is each point's x value, at
// maps an x and a y to where they show, a dotted line in the trend's
// colour sampled across the series' x range and past it as far as the
// trend reaches.
func (d *chartDraw) trends(s chartSeries, xs []float64, at func(x, y float64) (float64, float64, bool)) {
	for _, t := range s.trends {
		var pts []string
		if t.kind == "movingAvg" {
			for i, y := range movingAverage(s.vals, t.period) {
				if i < len(xs) && !math.IsNaN(y) {
					if px, py, ok := at(xs[i], y); ok {
						pts = append(pts, f2(px)+","+f2(py))
					}
				}
			}
		} else if f := t.fit(xs, s.vals); f != nil {
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, x := range xs {
				if !math.IsNaN(x) {
					lo, hi = math.Min(lo, x), math.Max(hi, x)
				}
			}
			lo, hi = lo-t.backward, hi+t.forward
			const samples = 64
			for k := range samples + 1 {
				x := lo + float64(float64((hi-lo)*float64(k))/samples)
				if y := f(x); !math.IsNaN(y) && !math.IsInf(y, 0) {
					if px, py, ok := at(x, y); ok {
						pts = append(pts, f2(px)+","+f2(py))
					}
				}
			}
		}
		if len(pts) > 1 {
			d.b.WriteString(`<polyline points="` + strings.Join(pts, " ") + `" fill="none" stroke="` + t.color + `" stroke-width="1.5" stroke-dasharray="2 2"/>`)
		}
	}
}
