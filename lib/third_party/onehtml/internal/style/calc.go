package style

import (
	"math"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Math functions of CSS Values 4 §10: calc() and its siblings, type-checked
// (§10.1), simplified (§10.12–10.13) and kept as text only where a percentage
// stops them from folding. The parser keeps its own stack of open functions, so
// nesting depth in the input never becomes recursion depth.

type dimKind uint8

const (
	dkNum dimKind = iota
	dkLen
	dkAng
	dkTime
	dkFreq
	dkRes
	dkFlex
	// dkMulti is the product or quotient of different dimensions, such as
	// length times angle: it exists between operations of a calculation and
	// is valid in no property (Values 4 §10.9, "Type Checking": a type is a
	// map from base types to exponents), until a division brings it back to
	// a single dimension or a number.
	dkMulti
)

// dimVec holds the exponents of the base types length, angle, time, frequency,
// resolution and flex in a multiplied value.
type dimVec [6]int8

// cv is a calculation result: a number in canonical units (number; px; deg; s;
// Hz; dppx; fr) plus an optional percentage part. A percentage alone is kind
// dkNum with hasPct and v == 0. text is set when the result could not be folded
// (a percentage meets a comparison): it holds the expression.
type cv struct {
	kind   dimKind
	v      float64
	pct    float64
	hasPct bool
	text   string
	isFn   bool // text is a single function call, needing no calc() wrapper
	kw     string
	none   bool
	ex     dimVec // the dimension, for dkMulti only
}

// dims returns the dimension of a plain value as exponents.
func (c cv) dims() dimVec {
	var d dimVec
	switch {
	case c.kind == dkNum:
	case c.kind == dkMulti:
		d = c.ex
	case c.kind <= dkFlex:
		d[c.kind-1] = 1
	}
	return d
}

// fromDims builds a plain value of the given dimension: a number, a single
// dimension to the first power, or a dkMulti.
func fromDims(v float64, d dimVec) cv {
	nz, at := 0, 0
	for i, e := range d {
		if e != 0 {
			nz++
			at = i
		}
	}
	switch {
	case nz == 0:
		return cv{kind: dkNum, v: v}
	case nz == 1 && d[at] == 1:
		return cv{kind: dimKind(at + 1), v: v}
	}
	return cv{kind: dkMulti, v: v, ex: d}
}

func (c cv) pctOnly() bool { return c.hasPct && c.kind == dkNum && c.v == 0 && c.text == "" }
func (c cv) plain() bool   { return !c.hasPct && c.text == "" && c.kw == "" && !c.none }
func (c cv) opaque() bool  { return c.text != "" }

// lenCtx supplies the inputs relative lengths need. The library never measures
// fonts: ex and ch are half an em, cap 0.7 em, ic one em, lh 1.2 em (Values 4
// §6.1.1 gives 0.5em for ex and ch when metrics are unknown).
type lenCtx struct {
	fontSize, rootFontSize     float64
	viewW, viewH               float64
	lineHeight, rootLineHeight float64 // 0: normal, 1.2 em

	// Optional measurements; zero takes the default: ex and ch are half an em,
	// cap 0.7 em, the small, large and dynamic viewports are the viewport, and
	// the container is the small viewport.
	exRatio, capRatio, rootExRatio, rootCapRatio float64
	// fm measures the font of the element (or of the root element) when the
	// caller supplied metrics: x-height, zero advance, cap height and
	// ideographic advance in em, a zero meaning unknown.
	fm                                         func(root bool) [4]float64
	up                                         func(root bool) bool // upright vertical text: ch falls back to 1em
	smallW, smallH, largeW, largeH, dynW, dynH float64
	contW, contH                               float64
	vertical                                   bool // vertical writing mode: the inline axis is the height
	cq                                         bool // container query units are measured (against contW and contH, or what cqf finds)
	cqf                                        ContainerFunc
}

// The font measurements a unit can ask for.
const (
	mEx = iota
	mCh
	mCap
	mIc
)

// ratio is the size of a font-relative unit in em: the measurement of the
// font when the caller gave metrics and knows it, else the estimate (Values 4
// section 6.1.1: ex and ch are half an em when unknown).
func (c *lenCtx) ratio(k int, root bool) float64 {
	if c.fm != nil {
		if v := c.fm(root)[k]; v > 0 {
			return v
		}
	}
	if k == mCh && c.up != nil && c.up(root) {
		return 1 // "0" is 0.5em wide by 1em tall when unmeasured
	}
	switch k {
	case mEx, mCh:
		if root {
			return def(c.rootExRatio, 0.5)
		}
		return def(c.exRatio, 0.5)
	case mCap:
		if root {
			return def(c.rootCapRatio, 0.7)
		}
		return def(c.capRatio, 0.7)
	}
	return 1
}

func def(v, d float64) float64 {
	if v > 0 {
		return v
	}
	return d
}

// viewport returns the viewport width or height of one of the viewport kinds
// ('v' standard, 's' small, 'l' large, 'd' dynamic, 'c' container).
func (c *lenCtx) viewport(kind byte, wide bool) float64 {
	w, h := c.viewW, c.viewH
	switch kind {
	case 's':
		w, h = def(c.smallW, w), def(c.smallH, h)
	case 'l':
		w, h = def(c.largeW, w), def(c.largeH, h)
	case 'd':
		w, h = def(c.dynW, w), def(c.dynH, h)
	case 'c':
		sw, sh := def(c.smallW, w), def(c.smallH, h)
		w, h = def(c.contW, sw), def(c.contH, sh)
	}
	if wide {
		return w
	}
	return h
}

var unitTable = map[string]struct {
	kind dimKind
	f    float64
}{
	"px": {dkLen, 1}, "cm": {dkLen, 96 / 2.54}, "mm": {dkLen, 96 / 25.4}, "q": {dkLen, 96 / 101.6},
	"in": {dkLen, 96}, "pt": {dkLen, 96.0 / 72}, "pc": {dkLen, 16},
	"deg": {dkAng, 1}, "grad": {dkAng, 0.9}, "rad": {dkAng, 180 / math.Pi}, "turn": {dkAng, 360},
	"s": {dkTime, 1}, "ms": {dkTime, 0.001},
	"hz": {dkFreq, 1}, "khz": {dkFreq, 1000},
	"dppx": {dkRes, 1}, "x": {dkRes, 1}, "dpi": {dkRes, 1.0 / 96}, "dpcm": {dkRes, 2.54 / 96},
	"fr": {dkFlex, 1},
}

// unit converts a dimension to canonical units. Container query units are not
// supported (they need layout) and report false.
func (c *lenCtx) unit(u string) (kind dimKind, f float64, ok bool) {
	u = asciiLower(u)
	if e, found := unitTable[u]; found {
		return e.kind, e.f, true
	}
	if c == nil {
		// No length context (a colour parsed on its own): a font- or
		// viewport-relative length has nothing to resolve against, so it is
		// invalid there, as lengths are in colour channels (Color 4 section 4).
		return 0, 0, false
	}
	switch u {
	case "em":
		return dkLen, c.fontSize, true
	case "rem":
		return dkLen, c.rootFontSize, true
	case "ex":
		return dkLen, c.fontSize * c.ratio(mEx, false), true
	case "ch":
		return dkLen, c.fontSize * c.ratio(mCh, false), true
	case "rex":
		return dkLen, c.rootFontSize * c.ratio(mEx, true), true
	case "rch":
		return dkLen, c.rootFontSize * c.ratio(mCh, true), true
	case "cap":
		return dkLen, c.fontSize * c.ratio(mCap, false), true
	case "rcap":
		return dkLen, c.rootFontSize * c.ratio(mCap, true), true
	case "ic":
		return dkLen, c.fontSize * c.ratio(mIc, false), true
	case "ric":
		return dkLen, c.rootFontSize * c.ratio(mIc, true), true
	case "lh":
		if c.lineHeight > 0 {
			return dkLen, c.lineHeight, true
		}
		return dkLen, c.fontSize * 1.2, true
	case "rlh":
		if c.rootLineHeight > 0 {
			return dkLen, c.rootLineHeight, true
		}
		return dkLen, c.rootFontSize * 1.2, true
	}
	// Viewport and container units: v, sv, lv, dv or cq, then w, h, i, b, min or max.
	var vk byte
	var rest string
	switch {
	case len(u) > 2 && u[:2] == "cq":
		return c.cqUnit(u[2:])
	case len(u) > 2 && (u[:2] == "sv" || u[:2] == "lv" || u[:2] == "dv"):
		vk, rest = u[0], u[2:]
	case len(u) > 1 && u[0] == 'v':
		vk, rest = 'v', u[1:]
	default:
		return 0, 0, false
	}
	w, h := c.viewport(vk, true), c.viewport(vk, false)
	switch rest {
	case "w":
		return dkLen, w / 100, true
	case "h":
		return dkLen, h / 100, true
	case "i":
		if c.vertical {
			return dkLen, h / 100, true
		}
		return dkLen, w / 100, true
	case "b":
		if c.vertical {
			return dkLen, w / 100, true
		}
		return dkLen, h / 100, true
	case "min":
		return dkLen, math.Min(w, h) / 100, true
	case "max":
		return dkLen, math.Max(w, h) / 100, true
	}
	return 0, 0, false
}

// mathCtx is the evaluation environment of one math expression.
type mathCtx struct {
	len *lenCtx
	env map[string]cv // ident -> value (relative color channel keywords)
	ops int           // work done, against maxMathOps

	// pctBase, when set, resolves percentages at once to a quantity of kind
	// pctKind, a base in canonical units: the percentage of a length is a length.
	pctBase *float64
	pctKind dimKind

	// anchors says which anchor functions are operands here (anchor.go); sty
	// computes their fallback lengths.
	anchors uint8
	sty     *Style
	// anchorDepth counts the anchor functions around this expression: the
	// fallback of one is itself a length-percentage and may hold another.
	anchorDepth int
}

// maxMathOps bounds the nodes of one expression.
const maxMathOps = 65536

// isMathFn reports whether name is a math function (case-insensitively).
func isMathFn(name string) bool {
	switch asciiLower(name) {
	case "calc", "min", "max", "clamp", "round", "mod", "rem", "sin", "cos", "tan", "asin", "acos", "atan",
		"atan2", "pow", "sqrt", "hypot", "log", "exp", "abs", "sign", "-webkit-calc":
		return true
	}
	return false
}

type mframe struct {
	fn     string
	args   []cv
	vals   []cv
	ops    []byte
	expect bool // an operand is expected next
	pos    int
	hi     int
	resume int
}

// parseOperand converts a single numeric token (number, percentage, dimension
// or ident constant) to a cv.
func (m *mathCtx) operand(t *css.Tokens, i int) (cv, bool) {
	switch t.Kind(i) {
	case css.Number:
		return cv{kind: dkNum, v: t.Number(i)}, true
	case css.Percentage:
		if m.pctBase != nil {
			return cv{kind: m.pctKind, v: t.Number(i) / 100 * *m.pctBase}, true
		}
		return cv{kind: dkNum, pct: t.Number(i), hasPct: true}, true
	case css.Dimension:
		k, f, ok := m.len.unit(t.Unit(i))
		if !ok {
			return cv{}, false
		}
		return cv{kind: k, v: t.Number(i) * f}, true
	case css.Ident:
		name := asciiLower(t.Value(i))
		if v, ok := m.env[name]; ok {
			return v, true
		}
		switch name {
		case "pi":
			return cv{v: math.Pi}, true
		case "e":
			return cv{v: math.E}, true
		case "infinity":
			return cv{v: math.Inf(1)}, true
		case "-infinity":
			return cv{v: math.Inf(-1)}, true
		case "nan":
			return cv{v: math.NaN()}, true
		case "none":
			return cv{none: true}, true
		case "nearest", "up", "down", "to-zero":
			return cv{kw: name}, true
		}
	}
	return cv{}, false
}

func prec(op byte) int {
	if op == '*' || op == '/' {
		return 2
	}
	return 1
}

func (f *mframe) reduce(m *mathCtx) bool {
	for len(f.ops) > 0 {
		if !f.reduceOne(m) {
			return false
		}
	}
	return true
}

func (f *mframe) reduceOne(m *mathCtx) bool {
	n := len(f.vals)
	if n < 2 || len(f.ops) == 0 {
		return false
	}
	op := f.ops[len(f.ops)-1]
	f.ops = f.ops[:len(f.ops)-1]
	a, b := f.vals[n-2], f.vals[n-1]
	f.vals = f.vals[:n-2]
	r, ok := binop(op, a, b)
	if !ok {
		return false
	}
	f.vals = append(f.vals, r)
	return true
}

// parseMath parses and evaluates the math function whose Function token is at
// index i (or a parenthesised group, for the color syntaxes that allow one). It
// returns the value and the index after the closing parenthesis.
func (m *mathCtx) parse(t *css.Tokens, i int) (res cv, next int, ok bool) {
	var stack []mframe
	push := func(fn string, i int) {
		lo, hi := t.Inner(i)
		stack = append(stack, mframe{fn: fn, expect: true, pos: lo, hi: hi, resume: t.Next(i)})
	}
	name := ""
	if t.Kind(i) == css.Function {
		name = asciiLower(t.Value(i))
	}
	push(name, i)
	for len(stack) > 0 {
		m.ops++
		if m.ops > maxMathOps {
			return cv{}, 0, false
		}
		f := &stack[len(stack)-1]
		if f.pos >= f.hi {
			// close the frame
			if f.expect && (len(f.vals) > 0 || len(f.ops) > 0 || len(f.args) == 0 && f.fn != "") {
				return cv{}, 0, false
			}
			if len(f.vals) > 0 {
				if !f.reduce(m) || len(f.vals) != 1 {
					return cv{}, 0, false
				}
				f.args = append(f.args, f.vals[0])
			} else if len(f.args) > 0 || f.fn == "" {
				return cv{}, 0, false
			}
			v, good := applyFn(f.fn, f.args)
			if !good {
				return cv{}, 0, false
			}
			resume := f.resume
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				if v.kind == dkMulti {
					return cv{}, 0, false // no property takes a product of dimensions
				}
				return v, resume, true
			}
			p := &stack[len(stack)-1]
			p.vals = append(p.vals, v)
			p.expect = false
			p.pos = resume
			continue
		}
		k := t.Kind(f.pos)
		switch {
		case k == css.Whitespace:
			f.pos++
		case k == css.Comma:
			if f.fn == "" || f.fn == "calc" || f.expect || !f.reduce(m) || len(f.vals) != 1 {
				return cv{}, 0, false
			}
			f.args = append(f.args, f.vals[0])
			f.vals, f.expect = f.vals[:0], true
			f.pos++
		case k == css.Function || k == css.LParen:
			if !f.expect {
				return cv{}, 0, false
			}
			fn := ""
			if k == css.Function {
				if _, isA := isAnchorFn(t.Value(f.pos)); isA {
					a, next, good := m.anchorOperand(t, f.pos)
					if !good {
						return cv{}, 0, false
					}
					f.vals = append(f.vals, a)
					f.expect = false
					f.pos = next
					continue
				}
				fn = asciiLower(t.Value(f.pos))
				if !isMathFn(fn) {
					return cv{}, 0, false
				}
				if fn == "-webkit-calc" {
					fn = "calc"
				}
			}
			push(fn, f.pos)
		case k == css.Delim:
			c := byte(0)
			if t.IsDelim(f.pos, '+') {
				c = '+'
			} else if t.IsDelim(f.pos, '-') {
				c = '-'
			} else if t.IsDelim(f.pos, '*') {
				c = '*'
			} else if t.IsDelim(f.pos, '/') {
				c = '/'
			}
			if c == 0 || f.expect {
				return cv{}, 0, false
			}
			if (c == '+' || c == '-') && (f.pos == 0 || t.Kind(f.pos-1) != css.Whitespace || f.pos+1 >= f.hi || t.Kind(f.pos+1) != css.Whitespace) {
				return cv{}, 0, false
			}
			for len(f.ops) > 0 && prec(f.ops[len(f.ops)-1]) >= prec(c) {
				if !f.reduceOne(m) {
					return cv{}, 0, false
				}
			}
			f.ops = append(f.ops, c)
			f.expect = true
			f.pos++
		default:
			if !f.expect {
				return cv{}, 0, false
			}
			v, good := m.operand(t, f.pos)
			if !good {
				return cv{}, 0, false
			}
			if v.none && t.Kind(f.pos) == css.Ident {
				if _, isEnv := m.env[asciiLower(t.Value(f.pos))]; isEnv {
					v = cv{} // a missing channel is 0 inside a calculation (Color 4 §14.1)
				}
			}
			f.vals = append(f.vals, v)
			f.expect = false
			f.pos++
		}
	}
	return cv{}, 0, false
}

// text renders c as an expression term.
func (c cv) term() string {
	if c.text != "" {
		return c.text
	}
	return c.rawString()
}

func unitName(k dimKind) string {
	switch k {
	case dkLen:
		return "px"
	case dkAng:
		return "deg"
	case dkTime:
		return "s"
	case dkFreq:
		return "Hz"
	case dkRes:
		return "dppx"
	case dkFlex:
		return "fr"
	}
	return ""
}

// rawString serializes a folded value as a sum, percentage first (Values 4
// §10.13), without the calc() wrapper.
func (c cv) rawString() string {
	if c.kind == dkNum && !c.hasPct {
		return fmtNum(c.v)
	}
	if c.pctOnly() {
		return fmtNum(c.pct) + "%"
	}
	if !c.hasPct {
		return fmtNum(c.v) + unitName(c.kind)
	}
	var b strings.Builder
	b.WriteString(fmtNum(c.pct) + "%")
	if c.v != 0 || math.IsNaN(c.v) {
		if c.v < 0 {
			b.WriteString(" - " + fmtNum(-c.v) + unitName(c.kind))
		} else {
			b.WriteString(" + " + fmtNum(c.v) + unitName(c.kind))
		}
	}
	return b.String()
}

func (c cv) isSum() bool { return c.text != "" && !c.isFn || c.text == "" && c.hasPct && !c.pctOnly() }

func (c cv) factor() string {
	if c.isSum() {
		return "(" + c.term() + ")"
	}
	return c.term()
}

func binop(op byte, a, b cv) (cv, bool) {
	if a.kw != "" || b.kw != "" || a.none || b.none {
		return cv{}, false
	}
	switch op {
	case '+', '-':
		sign := 1.0
		if op == '-' {
			sign = -1
		}
		if a.opaque() || b.opaque() {
			if a.kind != b.kind && !a.pctOnly() && !b.pctOnly() {
				return cv{}, false
			}
			s := " + "
			rhs := b.term()
			if op == '-' {
				s = " - "
				if b.isSum() {
					rhs = "(" + rhs + ")"
				}
			}
			k := a.kind
			if a.pctOnly() {
				k = b.kind
			}
			return cv{kind: k, text: a.term() + s + rhs, hasPct: true}, true
		}
		var k dimKind
		switch {
		case a.kind == dkMulti || b.kind == dkMulti:
			if a.kind != b.kind || a.ex != b.ex || a.hasPct || b.hasPct {
				return cv{}, false
			}
			k = dkMulti
		case a.kind == dkNum && b.kind == dkNum:
			if a.pctOnly() != b.pctOnly() {
				return cv{}, false // a number and a percentage do not mix (Values 4 §10.1)
			}
			k = dkNum
		case a.pctOnly():
			k = b.kind
		case b.pctOnly():
			k = a.kind
		case a.kind == b.kind:
			k = a.kind
		default:
			return cv{}, false
		}
		r := cv{kind: k, v: a.v + float64(sign*b.v), ex: a.ex}
		if a.hasPct || b.hasPct {
			r.hasPct = true
			r.pct = a.pct + float64(sign*b.pct)
		}
		return r, true
	case '*':
		if a.opaque() || b.opaque() {
			if !(a.plain() && a.kind == dkNum || b.plain() && b.kind == dkNum) {
				return cv{}, false
			}
			return cv{kind: a.kind + b.kind, text: a.factor() + " * " + b.factor(), hasPct: true}, true
		}
		if a.plain() && b.plain() && a.kind != dkNum && b.kind != dkNum {
			// Values 4 §10.9: the exponents add.
			ad, bd := a.dims(), b.dims()
			for i := range ad {
				ad[i] += bd[i]
			}
			return fromDims(a.v*b.v, ad), true
		}
		if a.plain() && a.kind == dkNum {
			a, b = b, a
		}
		if !(b.plain() && b.kind == dkNum) {
			return cv{}, false
		}
		r := a
		if !r.pctOnly() {
			r.v *= b.v
		}
		r.pct *= b.v
		return r, true
	case '/':
		if a.opaque() {
			if !(b.plain() && b.kind == dkNum) {
				return cv{}, false
			}
			return cv{kind: a.kind, text: a.factor() + " / " + b.factor(), hasPct: true}, true
		}
		if b.plain() && b.kind == dkNum {
			r := a
			if !r.pctOnly() {
				r.v /= b.v
			}
			r.pct /= b.v
			return r, true
		}
		if a.plain() && b.plain() {
			// Values 4 §10.9: the exponents subtract; equal types give a number.
			ad, bd := a.dims(), b.dims()
			for i := range ad {
				ad[i] -= bd[i]
			}
			return fromDims(a.v/b.v, ad), true
		}
		return cv{}, false
	}
	return cv{}, false
}

// applyFn evaluates a math function over its arguments.
func applyFn(fn string, args []cv) (cv, bool) {
	switch fn {
	case "", "calc":
		if len(args) != 1 || args[0].kw != "" || args[0].none {
			return cv{}, false
		}
		return args[0], true
	case "min", "max":
		return minMax(fn, args)
	case "clamp":
		if len(args) != 3 {
			return cv{}, false
		}
		lo, v, hi := args[0], args[1], args[2]
		if v.none || v.kw != "" {
			return cv{}, false
		}
		var parts []cv
		if lo.none && hi.none {
			return v, true
		}
		if lo.none {
			return minMax("min", []cv{v, hi})
		}
		if hi.none {
			return minMax("max", []cv{lo, v})
		}
		parts = []cv{lo, v, hi}
		if sameKindFoldable(parts) {
			return cv{kind: lo.kind, v: math.Max(lo.v, math.Min(v.v, hi.v)), pct: math.Max(lo.pct, math.Min(v.pct, hi.pct)), hasPct: lo.hasPct}, true
		}
		if !sameKind(parts) {
			return cv{}, false
		}
		k := v.kind
		for _, a := range parts {
			if !a.pctOnly() {
				k = a.kind
				break
			}
		}
		return cv{kind: k, hasPct: true, isFn: true, text: "clamp(" + lo.term() + ", " + v.term() + ", " + hi.term() + ")"}, true
	}
	return applyNumeric(fn, args)
}

func sameKind(a []cv) bool {
	for _, x := range a {
		if x.none || x.kw != "" {
			return false
		}
		if x.kind != a[0].kind && !x.pctOnly() && !a[0].pctOnly() {
			return false
		}
		if x.kind == dkMulti && a[0].kind == dkMulti && x.ex != a[0].ex {
			return false
		}
	}
	return true
}

// sameKindFoldable: all args fold to constants (no percentages mixed with
// dimensions, no opaque ones).
func sameKindFoldable(a []cv) bool {
	if !sameKind(a) {
		return false
	}
	pct := a[0].pctOnly()
	for _, x := range a {
		if x.opaque() || x.pctOnly() != pct || (x.hasPct && !pct) {
			return false
		}
	}
	return true
}

func minMax(fn string, args []cv) (cv, bool) {
	if len(args) == 0 || !sameKind(args) {
		return cv{}, false
	}
	if !sameKindFoldable(args) {
		var parts []string
		k := args[0].kind
		for _, a := range args {
			parts = append(parts, a.term())
			if !a.pctOnly() {
				k = a.kind
			}
		}
		return cv{kind: k, hasPct: true, isFn: true, text: fn + "(" + strings.Join(parts, ", ") + ")"}, true
	}
	r := args[0]
	val := func(c cv) float64 {
		if c.pctOnly() {
			return c.pct
		}
		return c.v
	}
	for _, a := range args[1:] {
		x, y := val(a), val(r)
		switch {
		case math.IsNaN(x) || math.IsNaN(y):
			r = withVal(r, math.NaN())
		case fn == "min" && x < y, fn == "max" && x > y:
			r = a
		}
	}
	return r, true
}

func withVal(c cv, v float64) cv {
	if c.pctOnly() {
		c.pct = v
	} else {
		c.v = v
	}
	return c
}

// toNumber returns the value of a number, or of an angle in radians.
func toNumber(c cv, angleOK bool) (float64, bool) {
	if !c.plain() {
		return 0, false
	}
	switch {
	case c.kind == dkNum:
		return c.v, true
	case c.kind == dkAng && angleOK:
		return c.v * math.Pi / 180, true
	}
	return 0, false
}

func applyNumeric(fn string, args []cv) (cv, bool) {
	for _, a := range args {
		if a.none {
			return cv{}, false
		}
	}
	num := func(i int, ang bool) (float64, bool) {
		if i >= len(args) {
			return 0, false
		}
		return toNumber(args[i], ang)
	}
	one := func(f func(float64) float64, ang bool, outAng bool) (cv, bool) {
		if len(args) != 1 {
			return cv{}, false
		}
		x, ok := num(0, ang)
		if !ok {
			return cv{}, false
		}
		r := cv{v: f(x)}
		if outAng {
			r.kind, r.v = dkAng, r.v*180/math.Pi
		}
		return r, true
	}
	switch fn {
	case "sin":
		return one(gomath.Sin, true, false)
	case "cos":
		return one(gomath.Cos, true, false)
	case "tan":
		return one(gomath.Tan, true, false)
	case "asin":
		return one(gomath.Asin, false, true)
	case "acos":
		return one(gomath.Acos, false, true)
	case "atan":
		return one(gomath.Atan, false, true)
	case "sqrt":
		return one(math.Sqrt, false, false)
	case "exp":
		return one(gomath.Exp, false, false)
	case "atan2":
		if len(args) != 2 || !args[0].plain() || !args[1].plain() || args[0].kind != args[1].kind {
			return cv{}, false
		}
		return cv{kind: dkAng, v: gomath.Atan2(args[0].v, args[1].v) * 180 / math.Pi}, true
	case "pow":
		x, ok1 := num(0, false)
		y, ok2 := num(1, false)
		if len(args) != 2 || !ok1 || !ok2 {
			return cv{}, false
		}
		return cv{v: gomath.Pow(x, y)}, true
	case "log":
		x, ok := num(0, false)
		if !ok || len(args) < 1 || len(args) > 2 {
			return cv{}, false
		}
		if len(args) == 2 {
			b, ok := num(1, false)
			if !ok {
				return cv{}, false
			}
			return cv{v: gomath.Log(x) / gomath.Log(b)}, true
		}
		return cv{v: gomath.Log(x)}, true
	case "hypot":
		if len(args) == 0 || !sameKindFoldable(args) {
			return cv{}, false
		}
		s := 0.0
		for _, a := range args {
			v := a.v
			if a.pctOnly() {
				v = a.pct
			}
			s += float64(v * v)
		}
		r := args[0]
		return withVal(r, math.Sqrt(s)), true
	case "abs", "sign":
		if len(args) != 1 || args[0].opaque() || args[0].kw != "" {
			return cv{}, false
		}
		a := args[0]
		if a.hasPct && !a.pctOnly() {
			return cv{}, false
		}
		v := a.v
		if a.pctOnly() {
			v = a.pct
		}
		if fn == "abs" {
			return withVal(a, math.Abs(v)), true
		}
		s := v
		if v > 0 {
			s = 1
		} else if v < 0 {
			s = -1
		}
		return cv{v: s}, true
	case "mod", "rem":
		if len(args) != 2 || !sameKindFoldable(args) {
			return cv{}, false
		}
		x, y := args[0], args[1]
		xv, yv := x.v, y.v
		if x.pctOnly() {
			xv, yv = x.pct, y.pct
		}
		var r float64
		if fn == "rem" {
			r = math.Mod(xv, yv)
		} else {
			r = math.Mod(xv, yv)
			if r != 0 && (r < 0) != (yv < 0) {
				r += yv
			}
		}
		if yv == 0 {
			r = math.NaN()
		}
		return withVal(x, r), true
	case "round":
		strat := "nearest"
		if len(args) > 0 && args[0].kw != "" {
			strat, args = args[0].kw, args[1:]
		}
		if len(args) == 1 {
			args = append(args, cv{kind: args[0].kind, v: 1})
			if args[0].kind != dkNum {
				return cv{}, false
			}
		}
		if len(args) != 2 || !sameKindFoldable(args) {
			return cv{}, false
		}
		a, b := args[0], args[1]
		av, bv := a.v, b.v
		if a.pctOnly() {
			av, bv = a.pct, b.pct
		}
		var r float64
		switch {
		case bv == 0 || math.IsInf(av, 0) || math.IsNaN(av) || math.IsNaN(bv):
			r = math.NaN()
		case math.IsInf(bv, 0):
			r = av
			switch strat {
			case "up":
				if av > 0 {
					r = math.Inf(1)
				} else if av != 0 {
					r = math.Copysign(0, -1)
				}
			case "down":
				if av < 0 {
					r = math.Inf(-1)
				} else if av != 0 {
					r = 0
				}
			default:
				r = math.Copysign(0, av)
			}
		default:
			q := av / bv
			switch strat {
			case "up":
				q = math.Ceil(q)
			case "down":
				q = math.Floor(q)
			case "to-zero":
				q = math.Trunc(q)
			default:
				q = math.Floor(q + 0.5)
			}
			r = q * bv
		}
		return withVal(a, r), true
	}
	return cv{}, false
}
