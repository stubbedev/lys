package cond

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Lengths in media features (Media Queries 4 section 2.4.1): relative units
// use the initial values, so em is 16px and a viewport unit is a share of the
// viewport the query is evaluated against; math functions (Values 4 section
// 10) are evaluated at once because nothing in a media query can leave a
// percentage or a keyword unresolved.

// mv is a media-query calculation result: a number, or a length in px.
type mv struct {
	v   float64
	len bool
}

// viewportUnitPx converts a viewport-relative length to px. The small, large
// and dynamic viewports are the viewport itself.
func viewportUnitPx(n float64, unit string, env *Env) (float64, bool) {
	u := css.ASCIILower(unit)
	if len(u) == 3 && (u[0] == 's' || u[0] == 'l' || u[0] == 'd') {
		u = u[1:]
	}
	w, h := env.width(), env.height()
	switch u {
	case "vw", "vi":
		return n * w / 100, true
	case "vh", "vb":
		return n * h / 100, true
	case "vmin":
		return n * math.Min(w, h) / 100, true
	case "vmax":
		return n * math.Max(w, h) / 100, true
	}
	return 0, false
}

// mediaLength reads tokens [lo, hi) (trimmed) as a length and returns it in px.
// A bare zero is a length; any other number is not.
func mediaLength(t *css.Tokens, lo, hi int, env *Env) (float64, bool) {
	if hi == lo+1 {
		switch t.Kind(lo) {
		case css.Number:
			return 0, t.Number(lo) == 0
		case css.Dimension:
			if px, ok := lengthPxEnv(t.Number(lo), t.Unit(lo), env); ok {
				return px, true
			}
			return viewportUnitPx(t.Number(lo), t.Unit(lo), env)
		}
	}
	if t.Kind(lo) == css.Function && t.Next(lo) == hi {
		if r, ok := mathFn(t, lo, env, 0); ok && r.len {
			return r.v, true
		}
	}
	return 0, false
}

// maxMathDepth bounds nested math functions and parentheses.
const maxMathDepth = 32

// mathFn evaluates the math function at token i: calc, min, max, clamp.
func mathFn(t *css.Tokens, i int, env *Env, depth int) (mv, bool) {
	if depth > maxMathDepth {
		return mv{}, false
	}
	lo, hi := t.Inner(i)
	switch css.ASCIILower(t.Value(i)) {
	case "calc", "-webkit-calc":
		return sum(t, lo, hi, env, depth+1)
	case "min", "max", "clamp":
		var args []mv
		bad := false
		t.SplitComma(lo, hi, func(a, b int) bool {
			a, b = t.TrimWS(a, b)
			r, ok := sum(t, a, b, env, depth+1)
			if !ok || (len(args) > 0 && args[0].len != r.len) {
				bad = true
				return false
			}
			args = append(args, r)
			return true
		})
		name := css.ASCIILower(t.Value(i))
		if bad || len(args) == 0 {
			return mv{}, false
		}
		switch name {
		case "clamp":
			if len(args) != 3 {
				return mv{}, false
			}
			v := math.Max(args[0].v, math.Min(args[1].v, args[2].v))
			return mv{v, args[0].len}, true
		case "min", "max":
			r := args[0]
			for _, a := range args[1:] {
				if name == "min" {
					r.v = math.Min(r.v, a.v)
				} else {
					r.v = math.Max(r.v, a.v)
				}
			}
			return r, true
		}
	}
	return mv{}, false
}

// sum parses a calculation sum in [lo, hi): terms joined by + and -, each
// surrounded by whitespace.
func sum(t *css.Tokens, lo, hi int, env *Env, depth int) (mv, bool) {
	lo, hi = t.TrimWS(lo, hi)
	i := lo
	acc, next, ok := product(t, i, hi, env, depth)
	if !ok {
		return mv{}, false
	}
	i = next
	for {
		j := t.SkipWS(i, hi)
		if j >= hi {
			return acc, true
		}
		if j == i || !(t.IsDelim(j, '+') || t.IsDelim(j, '-')) {
			return mv{}, false
		}
		k := j + 1
		if t.SkipWS(k, hi) == k {
			return mv{}, false
		}
		r, n2, ok := product(t, t.SkipWS(k, hi), hi, env, depth)
		if !ok || r.len != acc.len {
			return mv{}, false
		}
		if t.IsDelim(j, '+') {
			acc.v += r.v
		} else {
			acc.v -= r.v
		}
		i = n2
	}
}

// product parses factors joined by * and /; it returns the index after them.
func product(t *css.Tokens, lo, hi int, env *Env, depth int) (mv, int, bool) {
	acc, i, ok := factor(t, lo, hi, env, depth)
	if !ok {
		return mv{}, 0, false
	}
	for {
		j := t.SkipWS(i, hi)
		if j >= hi || !(t.IsDelim(j, '*') || t.IsDelim(j, '/')) {
			return acc, i, true
		}
		r, n2, ok := factor(t, t.SkipWS(j+1, hi), hi, env, depth)
		if !ok {
			return mv{}, 0, false
		}
		if t.IsDelim(j, '*') {
			if acc.len && r.len {
				return mv{}, 0, false
			}
			acc = mv{acc.v * r.v, acc.len || r.len}
		} else {
			if r.len || r.v == 0 {
				return mv{}, 0, false
			}
			acc.v /= r.v
		}
		i = n2
	}
}

// factor reads one number, length, parenthesised sum or nested function.
func factor(t *css.Tokens, i, hi int, env *Env, depth int) (mv, int, bool) {
	if i >= hi || depth > maxMathDepth {
		return mv{}, 0, false
	}
	switch t.Kind(i) {
	case css.Number:
		return mv{v: t.Number(i)}, i + 1, true
	case css.Dimension:
		if px, ok := lengthPxEnv(t.Number(i), t.Unit(i), env); ok {
			return mv{px, true}, i + 1, true
		}
		if px, ok := viewportUnitPx(t.Number(i), t.Unit(i), env); ok {
			return mv{px, true}, i + 1, true
		}
	case css.LParen:
		a, b := t.Inner(i)
		r, ok := sum(t, a, b, env, depth+1)
		return r, t.Next(i), ok
	case css.Function:
		r, ok := mathFn(t, i, env, depth+1)
		return r, t.Next(i), ok
	}
	return mv{}, 0, false
}

// isMathFunction reports whether name is a math function, which starts a
// feature value in a range test, not a nested condition.
func isMathFunction(name string) bool {
	switch css.ASCIILower(name) {
	case "calc", "-webkit-calc", "min", "max", "clamp":
		return true
	}
	return false
}
