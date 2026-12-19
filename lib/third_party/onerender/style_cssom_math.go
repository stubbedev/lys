package onerender

import (
	"math"
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// A cssDim says what a math value measures: a plain number, an angle (kept in
// degrees) or a length (kept in px).
type cssDim uint8

const (
	dimNumber cssDim = iota
	dimAngle
	dimLength
	dimTime
)

// mathVal is one evaluated term of a math expression.
type mathVal struct {
	v   float64
	dim cssDim
}

// mathEval evaluates the math functions of CSS Values 4 section 10 over
// numbers, angles, times and lengths that need no percentage basis. It is
// what resolves calc(1turn / 4) to 90deg and calc(1 + 1) to 2 in a computed
// value. The grammar is bounded by depth so hostile input cannot recurse
// without limit.
type mathEval struct {
	s string
	i int
	c unitCtx
	// pct is what 100% stands for when hasPct is set: a percentage then reads
	// as a length (the font size of the parent, for font-size).
	pct    float64
	hasPct bool
}

const maxMathDepth = 32

// evalMath parses s as one math expression (a dimension, a number or a math
// function) and returns its value.
func evalMath(s string, c unitCtx) (mathVal, bool) {
	return evalMathPct(s, c, 0, false)
}

// evalMathPct is evalMath with percentages resolved against basis when
// hasPct is set.
func evalMathPct(s string, c unitCtx, basis float64, hasPct bool) (mathVal, bool) {
	e := mathEval{s: s, c: c, pct: basis, hasPct: hasPct}
	e.skip()
	v, ok := e.sum(0)
	e.skip()
	if !ok || e.i != len(e.s) || math.IsNaN(v.v) {
		return mathVal{}, false
	}
	return v, true
}

func (e *mathEval) skip() {
	for e.i < len(e.s) && (e.s[e.i] == ' ' || e.s[e.i] == '\t' || e.s[e.i] == '\n') {
		e.i++
	}
}

func (e *mathEval) sum(depth int) (mathVal, bool) {
	if depth > maxMathDepth {
		return mathVal{}, false
	}
	a, ok := e.prod(depth)
	if !ok {
		return a, false
	}
	for {
		e.skip()
		if e.i >= len(e.s) || (e.s[e.i] != '+' && e.s[e.i] != '-') {
			return a, true
		}
		op := e.s[e.i]
		e.i++
		b, ok := e.prod(depth)
		if !ok || a.dim != b.dim {
			return a, false
		}
		if op == '+' {
			a.v += b.v
		} else {
			a.v -= b.v
		}
	}
}

func (e *mathEval) prod(depth int) (mathVal, bool) {
	a, ok := e.atom(depth)
	if !ok {
		return a, false
	}
	for {
		e.skip()
		if e.i >= len(e.s) || (e.s[e.i] != '*' && e.s[e.i] != '/') {
			return a, true
		}
		op := e.s[e.i]
		e.i++
		b, ok := e.atom(depth)
		if !ok {
			return a, false
		}
		if op == '*' {
			switch {
			case b.dim == dimNumber:
			case a.dim == dimNumber:
				a.dim = b.dim
			default:
				return a, false
			}
			a.v *= b.v
		} else {
			if b.dim != dimNumber {
				if a.dim != b.dim {
					return a, false
				}
				a = mathVal{a.v / b.v, dimNumber}
				continue
			}
			a.v /= b.v
		}
	}
}

func (e *mathEval) atom(depth int) (mathVal, bool) {
	e.skip()
	if e.i >= len(e.s) || depth > maxMathDepth {
		return mathVal{}, false
	}
	ch := e.s[e.i]
	if ch == '(' {
		e.i++
		v, ok := e.sum(depth + 1)
		e.skip()
		if !ok || e.i >= len(e.s) || e.s[e.i] != ')' {
			return v, false
		}
		e.i++
		return v, true
	}
	if ch == '+' || ch == '-' {
		// A sign in front of an atom, never in front of a number token that
		// the sum already consumed as an operator.
		e.i++
		v, ok := e.atom(depth + 1)
		if ch == '-' {
			v.v = -v.v
		}
		return v, ok
	}
	if ch >= '0' && ch <= '9' || ch == '.' {
		return e.number()
	}
	if isAlpha(ch) {
		j := e.i
		for j < len(e.s) && (isAlpha(e.s[j]) || e.s[j] >= '0' && e.s[j] <= '9' || e.s[j] == '-') {
			j++
		}
		name := asciiLower(e.s[e.i:j])
		if j < len(e.s) && e.s[j] == '(' {
			e.i = j + 1
			return e.call(name, depth+1)
		}
		e.i = j
		switch name {
		case "pi":
			return mathVal{math.Pi, dimNumber}, true
		case "e":
			return mathVal{math.E, dimNumber}, true
		case "infinity":
			return mathVal{math.Inf(1), dimNumber}, true
		case "nan":
			return mathVal{math.NaN(), dimNumber}, true
		}
	}
	return mathVal{}, false
}

func (e *mathEval) number() (mathVal, bool) {
	j := e.i
	for j < len(e.s) && (e.s[j] >= '0' && e.s[j] <= '9' || e.s[j] == '.') {
		j++
	}
	if j < len(e.s) && (e.s[j] == 'e' || e.s[j] == 'E') {
		k := j + 1
		if k < len(e.s) && (e.s[k] == '+' || e.s[k] == '-') {
			k++
		}
		if k < len(e.s) && e.s[k] >= '0' && e.s[k] <= '9' {
			for k < len(e.s) && e.s[k] >= '0' && e.s[k] <= '9' {
				k++
			}
			j = k
		}
	}
	f, err := strconv.ParseFloat(e.s[e.i:j], 64)
	if err != nil {
		return mathVal{}, false
	}
	k := j
	for k < len(e.s) && isAlpha(e.s[k]) {
		k++
	}
	unit := asciiLower(e.s[j:k])
	e.i = k
	if k < len(e.s) && e.s[k] == '%' && unit == "" {
		e.i = k + 1
		if !e.hasPct {
			return mathVal{}, false
		}
		return mathVal{f * e.pct / 100, dimLength}, true
	}
	switch unit {
	case "":
		return mathVal{f, dimNumber}, true
	case "deg":
		return mathVal{f, dimAngle}, true
	case "grad":
		return mathVal{f * 0.9, dimAngle}, true
	case "rad":
		return mathVal{f * 180 / math.Pi, dimAngle}, true
	case "turn":
		return mathVal{f * 360, dimAngle}, true
	case "s":
		return mathVal{f, dimTime}, true
	case "ms":
		return mathVal{f / 1000, dimTime}, true
	}
	if sc, ok := e.c.scale(unit); ok {
		return mathVal{f * sc, dimLength}, true
	}
	return mathVal{}, false
}

// args reads comma-separated sums up to the closing parenthesis.
func (e *mathEval) args(depth int) ([]mathVal, bool) {
	var out []mathVal
	for {
		e.skip()
		v, ok := e.sum(depth)
		if !ok {
			return nil, false
		}
		out = append(out, v)
		e.skip()
		if e.i >= len(e.s) {
			return nil, false
		}
		switch e.s[e.i] {
		case ',':
			e.i++
		case ')':
			e.i++
			return out, true
		default:
			return nil, false
		}
		if len(out) > 64 {
			return nil, false
		}
	}
}

func (e *mathEval) call(name string, depth int) (mathVal, bool) {
	if name == "calc" || name == "" {
		v, ok := e.sum(depth)
		e.skip()
		if !ok || e.i >= len(e.s) || e.s[e.i] != ')' {
			return v, false
		}
		e.i++
		return v, true
	}
	var strategy string
	if name == "round" {
		// round(<strategy>?, a, b)
		e.skip()
		for _, k := range [...]string{"nearest", "up", "down", "to-zero"} {
			if len(e.s)-e.i > len(k) && e.s[e.i:e.i+len(k)] == k {
				strategy = k
				e.i += len(k)
				e.skip()
				if e.i < len(e.s) && e.s[e.i] == ',' {
					e.i++
				}
				break
			}
		}
	}
	a, ok := e.args(depth)
	if !ok || len(a) == 0 {
		return mathVal{}, false
	}
	same := func() bool {
		for _, x := range a[1:] {
			if x.dim != a[0].dim {
				return false
			}
		}
		return true
	}
	num := func(v mathVal) (float64, bool) { return v.v, v.dim == dimNumber }
	switch name {
	case "min", "max":
		if !same() {
			return mathVal{}, false
		}
		r := a[0]
		for _, x := range a[1:] {
			if name == "min" && x.v < r.v || name == "max" && x.v > r.v {
				r.v = x.v
			}
		}
		return r, true
	case "clamp":
		if len(a) != 3 || !same() {
			return mathVal{}, false
		}
		return mathVal{math.Max(a[0].v, math.Min(a[1].v, a[2].v)), a[0].dim}, true
	case "round":
		if len(a) != 2 || !same() {
			return mathVal{}, false
		}
		step := a[1].v
		if step == 0 {
			return mathVal{math.NaN(), a[0].dim}, true
		}
		q := a[0].v / step
		switch strategy {
		case "up":
			q = math.Ceil(q)
		case "down":
			q = math.Floor(q)
		case "to-zero":
			q = math.Trunc(q)
		default:
			q = math.Floor(q + 0.5)
		}
		return mathVal{q * step, a[0].dim}, true
	case "mod", "rem":
		if len(a) != 2 || !same() || a[1].v == 0 {
			return mathVal{}, false
		}
		r := math.Mod(a[0].v, a[1].v)
		if name == "mod" && r != 0 && (r < 0) != (a[1].v < 0) {
			r += a[1].v
		}
		return mathVal{r, a[0].dim}, true
	case "abs":
		return mathVal{math.Abs(a[0].v), a[0].dim}, len(a) == 1
	case "sign":
		s := 0.0
		if a[0].v > 0 {
			s = 1
		} else if a[0].v < 0 {
			s = -1
		}
		return mathVal{s, dimNumber}, len(a) == 1
	case "sin", "cos", "tan":
		if len(a) != 1 {
			return mathVal{}, false
		}
		r := a[0].v
		if a[0].dim == dimAngle {
			r = r * math.Pi / 180
		} else if a[0].dim != dimNumber {
			return mathVal{}, false
		}
		switch name {
		case "sin":
			r = gomath.Sin(r)
		case "cos":
			r = gomath.Cos(r)
		default:
			r = gomath.Tan(r)
		}
		return mathVal{r, dimNumber}, true
	case "asin", "acos", "atan":
		x, ok := num(a[0])
		if !ok || len(a) != 1 {
			return mathVal{}, false
		}
		switch name {
		case "asin":
			x = gomath.Asin(x)
		case "acos":
			x = gomath.Acos(x)
		default:
			x = gomath.Atan(x)
		}
		return mathVal{x * 180 / math.Pi, dimAngle}, true
	case "atan2":
		if len(a) != 2 || !same() {
			return mathVal{}, false
		}
		return mathVal{gomath.Atan2(a[0].v, a[1].v) * 180 / math.Pi, dimAngle}, true
	case "pow":
		x, ok1 := num(a[0])
		if len(a) != 2 {
			return mathVal{}, false
		}
		y, ok2 := num(a[1])
		return mathVal{gomath.Pow(x, y), dimNumber}, ok1 && ok2
	case "sqrt":
		x, ok := num(a[0])
		return mathVal{math.Sqrt(x), dimNumber}, ok && len(a) == 1
	case "exp":
		x, ok := num(a[0])
		return mathVal{gomath.Exp(x), dimNumber}, ok && len(a) == 1
	case "log":
		x, ok := num(a[0])
		if len(a) == 2 {
			b, ok2 := num(a[1])
			return mathVal{gomath.Log(x) / gomath.Log(b), dimNumber}, ok && ok2
		}
		return mathVal{gomath.Log(x), dimNumber}, ok && len(a) == 1
	case "hypot":
		if !same() {
			return mathVal{}, false
		}
		s := 0.0
		for _, x := range a {
			s += float64(x.v * x.v)
		}
		return mathVal{math.Sqrt(s), a[0].dim}, true
	}
	return mathVal{}, false
}

// fmtCSS writes a number the way getComputedStyle does: at most six
// significant digits, no trailing zeros, and no negative zero.
func fmtCSS(v float64) string {
	if v == 0 || math.IsNaN(v) {
		return "0"
	}
	if math.Abs(v) < 1e-10 {
		return "0"
	}
	return strconv.FormatFloat(v, 'g', 6, 64)
}

// angleText gives an angle (a dimension or a math function over angles) in
// degrees, as computed values are (CSS Values 4 section 6.1: the canonical
// unit of an angle is deg).
func angleText(s string, c unitCtx) (string, bool) {
	t := trimSpace(s)
	v, ok := evalMath(t, c)
	if !ok || v.dim != dimAngle && !(v.dim == dimNumber && v.v == 0) {
		return s, false
	}
	return fmtCSS(v.v) + "deg", true
}
