package style

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Sizing functions: fit-content(<length-percentage>) (Sizing 3 4.1) and
// calc-size() (Values 5), on the sizing properties.

// maxCalcSizeDepth bounds calc-size() nested as the basis of another.
const maxCalcSizeDepth = 8

// sizingKeywords are the basis keywords calc-size() accepts besides a
// length-percentage.
const sizingBasisKeywords = "auto min-content max-content fit-content stretch -webkit-fill-available contain any"

// sizingFunction computes the function at the cursor of a sizing property, or
// reports false when it is not one of them (the cursor is left unmoved) or
// is invalid. ok2 tells which.
func (s *Style) sizingFunction(c *cur, depth int) (out string, isFn, ok bool) {
	c.ws()
	if c.kind() != css.Function {
		return "", false, false
	}
	name := asciiLower(c.t.Value(c.i))
	if name != "fit-content" && name != "calc-size" {
		return "", false, false
	}
	lo, hi := c.t.Inner(c.i)
	next := c.t.Next(c.i)
	if name == "fit-content" {
		v := newValue(c.t, lo, hi)
		if v.empty() {
			return "", true, false
		}
		arg, good := s.lengthValue(v, handler{kind: hLength, flags: fNonNeg})
		if !good {
			return "", true, false
		}
		c.i = next
		return "fit-content(" + arg + ")", true, true
	}
	// calc-size( <basis>, <calc-sum using size> )
	if depth >= maxCalcSizeDepth {
		return "", true, false
	}
	comma := -1
	for i := lo; i < hi; i = c.t.Next(i) {
		if c.t.Kind(i) == css.Comma {
			comma = i
			break
		}
	}
	if comma < 0 {
		return "", true, false
	}
	basis, good := s.calcSizeBasis(newValue(c.t, lo, comma), depth)
	if !good {
		return "", true, false
	}
	expr := newValue(c.t, comma+1, hi)
	if expr.empty() {
		return "", true, false
	}
	probe, good := textValue("calc(" + serializeTokens(expr.t, expr.lo, expr.hi) + ")")
	if !good {
		return "", true, false
	}
	m := mathCtx{len: s.lenCtx(), env: map[string]cv{"size": {kind: dkLen, v: 1}}}
	r, _, good := m.parse(probe.t, probe.lo)
	if !good || r.kw != "" || r.none || (r.kind != dkLen && !r.pctOnly()) {
		return "", true, false
	}
	c.i = next
	return "calc-size(" + basis + ", " + serializeTokens(expr.t, expr.lo, expr.hi) + ")", true, true
}

// calcSizeBasis computes the first argument of calc-size().
func (s *Style) calcSizeBasis(v value, depth int) (string, bool) {
	c := v.cursor()
	if out, isFn, ok := s.sizingFunction(c, depth+1); isFn {
		if !ok || !c.done() || !strings.HasPrefix(out, "calc-size(") {
			return "", false
		}
		return out, true
	}
	return s.lengthValue(v, handler{kind: hLength, flags: fNonNeg, kws: sizingBasisKeywords})
}
