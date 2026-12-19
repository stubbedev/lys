package onerender

import (
	"math"
	"strconv"
)

// Easing functions (CSS Easing 1): cubic-bezier(), steps(), linear() and the
// keywords that name them.

type easeKind uint8

const (
	easeLinear easeKind = iota
	easeBezier
	easeSteps
	easePoints
)

// stepPos is the jump behaviour of steps().
type stepPos uint8

const (
	stepEnd stepPos = iota // jump-end, the default
	stepStart
	stepNone
	stepBoth
)

type easePoint struct{ x, y float64 }

// Easing is a parsed timing function. The zero value is linear. It is a plain
// value and safe to copy; the points of a linear() function are shared.
type Easing struct {
	kind           easeKind
	x1, y1, x2, y2 float64
	steps          int
	pos            stepPos
	pts            []easePoint
}

// The named easing functions of CSS Easing 1 section 2.
var (
	// EaseLinear is the identity.
	EaseLinear = Easing{}
	// Ease is cubic-bezier(0.25, 0.1, 0.25, 1), the default of transitions
	// and animations.
	Ease = Easing{kind: easeBezier, x1: 0.25, y1: 0.1, x2: 0.25, y2: 1}
)

func namedEasing(s string) (Easing, bool) {
	switch s {
	case "linear":
		return EaseLinear, true
	case "ease":
		return Ease, true
	case "ease-in":
		return Easing{kind: easeBezier, x1: 0.42, y1: 0, x2: 1, y2: 1}, true
	case "ease-out":
		return Easing{kind: easeBezier, x1: 0, y1: 0, x2: 0.58, y2: 1}, true
	case "ease-in-out":
		return Easing{kind: easeBezier, x1: 0.42, y1: 0, x2: 0.58, y2: 1}, true
	case "step-start":
		return Easing{kind: easeSteps, steps: 1, pos: stepStart}, true
	case "step-end":
		return Easing{kind: easeSteps, steps: 1, pos: stepEnd}, true
	}
	return Easing{}, false
}

// ParseEasing reads one <easing-function>: a keyword, cubic-bezier(),
// steps() or linear(). It reports false for anything else, including a
// cubic-bezier() whose x values leave 0..1, steps() with a non-positive count
// (or fewer than two jumps for jump-none) and a linear() with no points.
// Keywords and function names are case-insensitive.
func ParseEasing(s string) (Easing, bool) {
	s = trimSpace(s)
	if len(s) > 4096 {
		return Easing{}, false
	}
	l := asciiLower(s)
	if e, ok := namedEasing(l); ok {
		return e, true
	}
	open := -1
	for i := 0; i < len(l); i++ {
		if l[i] == '(' {
			open = i
			break
		}
	}
	if open < 0 || l[len(l)-1] != ')' {
		return Easing{}, false
	}
	name, body := l[:open], l[open+1:len(l)-1]
	args := splitTopCommas(body)
	for i := range args {
		args[i] = trimSpace(args[i])
	}
	switch name {
	case "cubic-bezier":
		if len(args) != 4 {
			return Easing{}, false
		}
		var v [4]float64
		for i, a := range args {
			f, ok := easeNumber(a)
			if !ok {
				return Easing{}, false
			}
			v[i] = f
		}
		if v[0] < 0 || v[0] > 1 || v[2] < 0 || v[2] > 1 {
			return Easing{}, false
		}
		return Easing{kind: easeBezier, x1: v[0], y1: v[1], x2: v[2], y2: v[3]}, true
	case "steps":
		if len(args) < 1 || len(args) > 2 {
			return Easing{}, false
		}
		n, err := strconv.Atoi(args[0])
		if err != nil || n < 1 {
			return Easing{}, false
		}
		pos := stepEnd
		if len(args) == 2 {
			switch args[1] {
			case "jump-end", "end":
				pos = stepEnd
			case "jump-start", "start":
				pos = stepStart
			case "jump-none":
				pos = stepNone
			case "jump-both":
				pos = stepBoth
			default:
				return Easing{}, false
			}
		}
		if pos == stepNone && n < 2 {
			return Easing{}, false
		}
		if n > 1<<20 {
			n = 1 << 20
		}
		return Easing{kind: easeSteps, steps: n, pos: pos}, true
	case "linear":
		return parseLinearEasing(args)
	}
	return Easing{}, false
}

func easeNumber(s string) (float64, bool) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// parseLinearEasing reads the stops of linear() (CSS Easing 1 section 2.2.1):
// each is a number optionally followed by one or two percentages; missing
// inputs are filled in by spacing evenly between known ones.
func parseLinearEasing(args []string) (Easing, bool) {
	type stop struct {
		y    float64
		x    float64
		hasX bool
	}
	var stops []stop
	for _, a := range args {
		parts := splitFields(a)
		if len(parts) == 0 || len(parts) > 3 {
			return Easing{}, false
		}
		y, ok := easeNumber(parts[0])
		if !ok {
			return Easing{}, false
		}
		stops = append(stops, stop{y: y})
		for _, p := range parts[1:] {
			if len(p) < 2 || p[len(p)-1] != '%' {
				return Easing{}, false
			}
			x, ok := easeNumber(p[:len(p)-1])
			if !ok {
				return Easing{}, false
			}
			last := &stops[len(stops)-1]
			if !last.hasX {
				last.x, last.hasX = x/100, true
			} else {
				stops = append(stops, stop{y: y, x: x / 100, hasX: true})
			}
		}
		if len(stops) > 1<<12 {
			return Easing{}, false
		}
	}
	if len(stops) == 0 {
		return Easing{}, false
	}
	if !stops[0].hasX {
		stops[0].x, stops[0].hasX = 0, true
	}
	if n := len(stops) - 1; !stops[n].hasX {
		stops[n].x, stops[n].hasX = math.Max(1, stops[0].x), true
	}
	// An input is never smaller than one before it.
	hi := math.Inf(-1)
	for i := range stops {
		if stops[i].hasX {
			if stops[i].x < hi {
				stops[i].x = hi
			}
			hi = stops[i].x
		}
	}
	// Spread runs of missing inputs evenly.
	for i := 0; i < len(stops); {
		if stops[i].hasX {
			i++
			continue
		}
		j := i
		for !stops[j].hasX {
			j++
		}
		a, b := stops[i-1].x, stops[j].x
		for k := i; k < j; k++ {
			stops[k].x = a + (b-a)*float64(k-i+1)/float64(j-i+1)
		}
		i = j + 1
	}
	pts := make([]easePoint, len(stops))
	for i, s := range stops {
		pts[i] = easePoint{s.x, s.y}
	}
	return Easing{kind: easePoints, pts: pts}, true
}

func splitFields(s string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(s); i++ {
		sp := i == len(s) || s[i] == ' ' || s[i] == '\t' || s[i] == '\n'
		if sp {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	return out
}

// At returns the output progress for an input progress. before is the before
// flag of CSS Easing 1 section 2.3: it makes a step function take the value
// before a jump when the input sits exactly on one. Inputs outside 0..1
// extrapolate where the function allows it (cubic-bezier along its end
// tangents, linear() along its first and last segments); steps() stays within
// its outputs. NaN gives NaN.
func (e Easing) At(x float64, before bool) float64 {
	if math.IsNaN(x) {
		return x
	}
	switch e.kind {
	case easeBezier:
		return e.bezierAt(x)
	case easeSteps:
		return e.stepAt(x, before)
	case easePoints:
		return e.pointsAt(x)
	}
	return x
}

func (e Easing) bezierAt(x float64) float64 {
	if x == 0 || x == 1 {
		return x
	}
	// Extrapolate outside the unit interval along the end tangents.
	if x < 0 {
		switch {
		case e.x1 > 0:
			return x * e.y1 / e.x1
		case e.y1 == 0 && e.x2 > 0:
			return x * e.y2 / e.x2
		}
		return 0
	}
	if x > 1 {
		switch {
		case e.x2 < 1:
			return 1 + (x-1)*(e.y2-1)/(e.x2-1)
		case e.y2 == 1 && e.x1 < 1:
			return 1 + (x-1)*(e.y1-1)/(e.x1-1)
		}
		return 1
	}
	// Solve x(t) = x for t by bisection with a Newton polish, then evaluate y.
	lo, hi := 0.0, 1.0
	t := x
	for i := 0; i < 40; i++ {
		cx := bez(t, e.x1, e.x2)
		d := cx - x
		if math.Abs(d) < 1e-12 {
			break
		}
		if d > 0 {
			hi = t
		} else {
			lo = t
		}
		// Newton step when the slope is usable, else bisect.
		s := bezSlope(t, e.x1, e.x2)
		nt := t - d/s
		if s > 1e-6 && nt > lo && nt < hi {
			t = nt
		} else {
			t = (lo + hi) / 2
		}
	}
	return bez(t, e.y1, e.y2)
}

func bez(t, p1, p2 float64) float64 {
	u := 1 - t
	return float64(3*u*u*t*p1) + float64(3*u*t*t*p2) + float64(t*t*t)
}

func bezSlope(t, p1, p2 float64) float64 {
	u := 1 - t
	return float64(3*u*u*p1) + float64(6*u*t*(p2-p1)) + float64(3*t*t*(1-p2))
}

func (e Easing) stepAt(x float64, before bool) float64 {
	n := float64(e.steps)
	cur := math.Floor(x * n)
	if e.pos == stepStart || e.pos == stepBoth {
		cur++
	}
	if before && x*n == math.Floor(x*n) {
		cur--
	}
	if x >= 0 && cur < 0 {
		cur = 0
	}
	jumps := n
	switch e.pos {
	case stepNone:
		jumps = n - 1
	case stepBoth:
		jumps = n + 1
	}
	if x <= 1 && cur > jumps {
		cur = jumps
	}
	return cur / jumps
}

func (e Easing) pointsAt(x float64) float64 {
	p := e.pts
	n := len(p)
	if n == 1 {
		return p[0].y
	}
	// The last point at or before x, so a jump takes its upper value. Outside
	// the points the first or last segment is extended (CSS Easing 1 section
	// 2.2.1); a segment with no run answers its second point.
	lo, hi := 0, n
	for lo < hi {
		m := (lo + hi) / 2
		if p[m].x <= x {
			lo = m + 1
		} else {
			hi = m
		}
	}
	i := lo - 1
	switch {
	case i < 0:
		i = 0
	case i > n-2:
		i = n - 2
	}
	a, b := p[i], p[i+1]
	if b.x == a.x {
		return b.y
	}
	return a.y + (b.y-a.y)*(x-a.x)/(b.x-a.x)
}

// String serializes the easing the way getComputedStyle does for its
// keyword-or-function form: named functions by their canonical keyword
// where one exists is not attempted; the function form is always written.
func (e Easing) String() string {
	f := func(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }
	switch e.kind {
	case easeBezier:
		return "cubic-bezier(" + f(e.x1) + ", " + f(e.y1) + ", " + f(e.x2) + ", " + f(e.y2) + ")"
	case easeSteps:
		pos := [...]string{"jump-end", "jump-start", "jump-none", "jump-both"}[e.pos]
		return "steps(" + strconv.Itoa(e.steps) + ", " + pos + ")"
	case easePoints:
		s := "linear("
		for i, p := range e.pts {
			if i > 0 {
				s += ", "
			}
			s += f(p.y) + " " + f(p.x*100) + "%"
		}
		return s + ")"
	}
	return "linear"
}
