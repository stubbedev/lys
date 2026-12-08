package confined

import "sort"

// spline is the DNG SDK's tone curve spline through points: C2
// continuous, its second derivative zero at its ends, each segment a
// cubic of its ends' values and slopes; flat past its ends.
type spline struct {
	x, y, s []float64
}

// newSpline solves the spline through points (x, y), x rising.
func newSpline(x, y []float64) spline {
	n := len(x)
	s := make([]float64, n)
	a := x[1] - x[0]
	b := (y[1] - y[0]) / a
	s[0] = b
	for j := 2; j < n; j++ {
		c := x[j] - x[j-1]
		d := (y[j] - y[j-1]) / c
		s[j-1] = (float64(b*c) + float64(d*a)) / (a + c)
		a, b = c, d
	}
	s[n-1] = float64(2*b) - s[n-2]
	s[0] = float64(2*s[0]) - s[1]
	if n > 2 {
		e, f, g := make([]float64, n), make([]float64, n), make([]float64, n)
		f[0], e[n-1] = 0.5, 0.5
		g[0] = float64(0.75 * (s[0] + s[1]))
		g[n-1] = float64(0.75 * (s[n-2] + s[n-1]))
		for j := 1; j < n-1; j++ {
			a := float64((x[j+1] - x[j-1]) * 2)
			e[j] = (x[j+1] - x[j]) / a
			f[j] = (x[j] - x[j-1]) / a
			g[j] = float64(1.5 * s[j])
		}
		for j := 1; j < n; j++ {
			a := 1 - float64(f[j-1]*e[j])
			if j != n-1 {
				f[j] /= a
			}
			g[j] = (g[j] - float64(g[j-1]*e[j])) / a
		}
		for j := n - 2; j >= 0; j-- {
			g[j] -= float64(f[j] * g[j+1])
		}
		copy(s, g)
	}
	return spline{x: x, y: y, s: s}
}

// at is the spline at v.
func (sp spline) at(v float64) float64 {
	n := len(sp.x)
	if v <= sp.x[0] {
		return sp.y[0]
	}
	if v >= sp.x[n-1] {
		return sp.y[n-1]
	}
	j := sort.SearchFloat64s(sp.x, v)
	if sp.x[j] == v {
		return sp.y[j]
	}
	x0, y0, s0, x1, y1, s1 := sp.x[j-1], sp.y[j-1], sp.s[j-1], sp.x[j], sp.y[j], sp.s[j]
	a := x1 - x0
	b := (v - x0) / a
	c := (x1 - v) / a
	return float64(float64(float64(y0*(2-c+b))+float64(float64(s0*a)*b))*float64(c*c)) +
		float64(float64(float64(y1*(2-b+c))-float64(float64(s1*a)*c))*float64(b*b))
}
