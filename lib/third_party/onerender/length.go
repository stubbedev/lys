package onerender

import (
	"math"
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// LengthKind says what a [Length] holds.
type LengthKind uint8

// The kinds of [Length].
const (
	// LengthAuto is the keyword auto.
	LengthAuto LengthKind = iota
	// LengthPx is an absolute length in CSS px.
	LengthPx
	// LengthPercent is a percentage.
	LengthPercent
	// LengthCalc is a length-percentage that mixes px and percentages, or a
	// math function over them (min(), max(), clamp()).
	LengthCalc
	// LengthNone is the keyword none (max-width, max-height).
	LengthNone
	// LengthMinContent, LengthMaxContent and LengthFitContent are the
	// intrinsic sizing keywords; LengthFitContent with Px/Pct set is the
	// fit-content(<length-percentage>) function.
	LengthMinContent
	LengthMaxContent
	LengthFitContent
	// LengthStretch is stretch (also -webkit-fill-available).
	LengthStretch
	// LengthCalcSize is calc-size(<basis>, <expression>) (CSS Values 5
	// section 10.1): the expression is evaluated with the keyword size
	// standing for the basis, which is a length-percentage, another
	// calc-size() or one of the sizing keywords; any (no basis) is a nil
	// basis.
	LengthCalcSize
)

// Length is a computed length-percentage or sizing keyword. The zero value
// is auto.
//
// A pure px or percentage value uses Px or Pct alone. A calc() that adds a px
// part and a percentage part keeps both (Kind LengthCalc, Px, Pct); anything
// non-linear keeps its expression.
type Length struct {
	Kind LengthKind
	// Px and Pct are the px part and the percentage part (100 is the whole
	// basis). For LengthFitContent they are the argument when HasArg is set.
	Px, Pct float64
	HasArg  bool
	expr    *calcNode
	basis   *Length // LengthCalcSize: what size stands for; nil for any
}

// PxLength returns an absolute length.
func PxLength(px float64) Length { return Length{Kind: LengthPx, Px: px} }

// PercentLength returns a percentage length.
func PercentLength(pct float64) Length { return Length{Kind: LengthPercent, Pct: pct} }

// IsAuto reports whether l is auto.
func (l Length) IsAuto() bool { return l.Kind == LengthAuto }

// HasPercent reports whether resolving l needs a percentage basis.
func (l Length) HasPercent() bool {
	if l.Kind == LengthCalcSize {
		return l.expr.usesPercent() || l.basis != nil && l.basis.HasPercent()
	}
	if l.Kind == LengthFitContent {
		return l.HasArg && (l.Pct != 0 || l.expr != nil && l.expr.usesPercent())
	}
	return l.Kind == LengthPercent || (l.Kind == LengthCalc && (l.Pct != 0 || l.expr != nil && l.expr.usesPercent()))
}

// IsLengthPercentage reports whether l is a px, percentage or calc value.
func (l Length) IsLengthPercentage() bool {
	return l.Kind == LengthPx || l.Kind == LengthPercent || l.Kind == LengthCalc
}

// Resolve returns the px value of a length-percentage against basis. For any
// other kind it returns 0.
func (l Length) Resolve(basis float64) float64 {
	switch l.Kind {
	case LengthPx:
		return l.Px
	case LengthPercent:
		return float64(l.Pct*basis) / 100
	case LengthCalc, LengthFitContent:
		// fit-content(<length-percentage>) resolves its argument.
		if l.Kind == LengthFitContent && !l.HasArg {
			return 0
		}
		if l.expr != nil {
			return l.expr.eval(basis)
		}
		return l.Px + float64(l.Pct*basis)/100
	}
	return 0
}

// calcNode is a math expression over lengths. Percentages are kept as such
// until the basis is known.
type calcNode struct {
	op      byte // 'n' leaf, '+', '-', '*', '/', 'm' min, 'M' max, 'c' clamp
	px, pct float64
	a, b, c *calcNode
	isNum   bool
	isPct   bool // a percentage leaf, including 0%
	isAng   bool // an angle leaf, in radians: only a trigonometric function may consume it
	list    []*calcNode
}

func (n *calcNode) usesPercent() bool {
	if n == nil {
		return false
	}
	if n.op == 'n' {
		return n.pct != 0 || n.isPct
	}
	if n.a.usesPercent() || n.b.usesPercent() || n.c.usesPercent() {
		return true
	}
	for _, e := range n.list {
		if e.usesPercent() {
			return true
		}
	}
	return false
}

func (n *calcNode) eval(basis float64) float64 { return n.evalS(basis, 0) }

// evalS evaluates the expression with size standing for the basis of a
// calc-size() (zero elsewhere).
func (n *calcNode) evalS(basis, size float64) float64 {
	switch n.op {
	case 'n':
		return n.px + float64(n.pct*basis)/100
	case 'S':
		return size
	case '+':
		return n.a.evalS(basis, size) + n.b.evalS(basis, size)
	case '-':
		return n.a.evalS(basis, size) - n.b.evalS(basis, size)
	case '*':
		return float64(n.a.evalS(basis, size) * n.b.evalS(basis, size))
	case '/':
		d := n.b.evalS(basis, size)
		if d == 0 {
			return 0
		}
		return n.a.evalS(basis, size) / d
	case 'm', 'M':
		var r float64
		for i, e := range n.list {
			v := e.evalS(basis, size)
			if i == 0 || (n.op == 'm' && v < r) || (n.op == 'M' && v > r) {
				r = v
			}
		}
		return r
	case 'c':
		lo, v, hi := n.list[0].evalS(basis, size), n.list[1].evalS(basis, size), n.list[2].evalS(basis, size)
		return math.Max(lo, math.Min(v, hi))
	}
	return 0
}

// linear returns the node as px + pct% when it is linear in the basis.
func (n *calcNode) linear() (px, pct float64, ok bool) {
	switch n.op {
	case 'n':
		return n.px, n.pct, true
	case '+', '-':
		ap, ac, ok1 := n.a.linear()
		bp, bc, ok2 := n.b.linear()
		if !ok1 || !ok2 {
			return 0, 0, false
		}
		if n.op == '-' {
			bp, bc = -bp, -bc
		}
		return ap + bp, ac + bc, true
	case '*', '/':
		ap, ac, ok1 := n.a.linear()
		bp, bc, ok2 := n.b.linear()
		if !ok1 || !ok2 {
			return 0, 0, false
		}
		if n.op == '*' {
			if ac == 0 && bc == 0 {
				return float64(ap * bp), 0, true
			}
			if bc == 0 && n.b.isNumber() {
				return float64(ap * bp), float64(ac * bp), true
			}
			if ac == 0 && n.a.isNumber() {
				return float64(ap * bp), float64(bc * ap), true
			}
			return 0, 0, false
		}
		if bc != 0 || bp == 0 {
			return 0, 0, false
		}
		return ap / bp, ac / bp, true
	case 'm', 'M', 'c':
		// All-constant operands fold; mixed percentages stay expressions.
		for _, e := range n.list {
			if e.usesPercent() {
				return 0, 0, false
			}
		}
		return n.eval(0), 0, true
	}
	return 0, 0, false
}

func (n *calcNode) isNumber() bool { return n.op == 'n' && n.pct == 0 && n.isNum }

// ParseLength parses a computed length-percentage or sizing keyword as
// getComputedStyle serializes it. It reports false for text it does not
// understand.
func ParseLength(s string) (Length, bool) {
	s = trimSpace(s)
	switch s {
	case "auto":
		return Length{}, true
	case "none":
		return Length{Kind: LengthNone}, true
	case "min-content", "-webkit-min-content":
		return Length{Kind: LengthMinContent}, true
	case "max-content", "-webkit-max-content":
		return Length{Kind: LengthMaxContent}, true
	case "fit-content", "-webkit-fit-content":
		return Length{Kind: LengthFitContent}, true
	case "stretch", "-webkit-fill-available":
		return Length{Kind: LengthStretch}, true
	}
	if len(s) > 10 && s[:10] == "calc-size(" && s[len(s)-1] == ')' {
		return parseCalcSize(s[10 : len(s)-1])
	}
	if len(s) > 12 && s[:12] == "fit-content(" && s[len(s)-1] == ')' {
		a, ok := ParseLength(s[12 : len(s)-1])
		if !ok || !a.IsLengthPercentage() {
			return Length{}, false
		}
		r := Length{Kind: LengthFitContent, HasArg: true, Px: a.Px, Pct: a.Pct, expr: a.expr}
		return r, true
	}
	if l, ok := parseSimpleLength(s); ok {
		return l, true
	}
	p := calcParser{s: s}
	n, ok := p.parseTop()
	if !ok || n.isAng {
		return Length{}, false
	}
	return lengthFromNode(n), true
}

// parseSimpleLength reads the commonest forms, "12.5px" and "40%", the way
// the general parser does but without building an expression: computed
// styles are parsed on every restyle, so this must not allocate.
func parseSimpleLength(s string) (Length, bool) {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	d := i
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
		i++
	}
	if i == d || i == len(s) {
		return Length{}, false
	}
	unit := s[i:]
	if unit != "px" && unit != "%" {
		return Length{}, false
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return Length{}, false
	}
	if unit == "px" {
		return Length{Kind: LengthPx, Px: v}, true
	}
	if v == 0 {
		return Length{Kind: LengthPercent}, true
	}
	return Length{Kind: LengthPercent, Pct: v}, true
}

func lengthFromNode(n *calcNode) Length {
	// A bare 0% stays a percentage: it still needs a basis (a percentage
	// height of an auto-height parent behaves as auto, which 0px does not).
	if n.op == 'n' && n.pct == 0 && n.px == 0 && n.isPct {
		return Length{Kind: LengthPercent}
	}
	if px, pct, ok := n.linear(); ok {
		switch {
		case pct == 0:
			if n.usesPercent() {
				// calc(40px + 0%) still needs a percentage basis.
				return Length{Kind: LengthCalc, expr: n}
			}
			return Length{Kind: LengthPx, Px: px}
		case px == 0:
			return Length{Kind: LengthPercent, Pct: pct}
		}
		return Length{Kind: LengthCalc, Px: px, Pct: pct}
	}
	return Length{Kind: LengthCalc, expr: n}
}

// calcParser reads a bare dimension or a math function.
type calcParser struct {
	s         string
	i         int
	allowSize bool // the keyword size is a value (inside calc-size())
}

func (p *calcParser) skip() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n') {
		p.i++
	}
}

func (p *calcParser) parseTop() (*calcNode, bool) {
	p.skip()
	n, ok := p.parseSum(0)
	p.skip()
	return n, ok && p.i == len(p.s)
}

const calcMaxDepth = 32

func (p *calcParser) parseSum(depth int) (*calcNode, bool) {
	if depth > calcMaxDepth {
		return nil, false
	}
	a, ok := p.parseProd(depth)
	if !ok {
		return nil, false
	}
	for {
		p.skip()
		if p.i >= len(p.s) || (p.s[p.i] != '+' && p.s[p.i] != '-') {
			return a, true
		}
		op := p.s[p.i]
		p.i++
		b, ok := p.parseProd(depth)
		if !ok {
			return nil, false
		}
		a = &calcNode{op: op, a: a, b: b}
	}
}

func (p *calcParser) parseProd(depth int) (*calcNode, bool) {
	a, ok := p.parseAtom(depth)
	if !ok {
		return nil, false
	}
	for {
		p.skip()
		if p.i >= len(p.s) || (p.s[p.i] != '*' && p.s[p.i] != '/') {
			return a, true
		}
		op := p.s[p.i]
		p.i++
		b, ok := p.parseAtom(depth)
		if !ok {
			return nil, false
		}
		a = &calcNode{op: op, a: a, b: b}
	}
}

func (p *calcParser) parseAtom(depth int) (*calcNode, bool) {
	p.skip()
	if p.i >= len(p.s) {
		return nil, false
	}
	c := p.s[p.i]
	if c == '(' {
		p.i++
		n, ok := p.parseSum(depth + 1)
		p.skip()
		if !ok || p.i >= len(p.s) || p.s[p.i] != ')' {
			return nil, false
		}
		p.i++
		return n, true
	}
	if isAlpha(c) {
		j := p.i
		for j < len(p.s) && (isAlpha(p.s[j]) || p.s[j] == '-') {
			j++
		}
		name := p.s[p.i:j]
		if j >= len(p.s) || p.s[j] != '(' {
			switch name {
			case "size":
				if p.allowSize {
					p.i = j
					return &calcNode{op: 'S'}, true
				}
			case "pi":
				p.i = j
				return &calcNode{op: 'n', px: math.Pi, isNum: true}, true
			case "e":
				p.i = j
				return &calcNode{op: 'n', px: math.E, isNum: true}, true
			}
			return nil, false
		}
		p.i = j + 1
		var args []*calcNode
		for {
			n, ok := p.parseSum(depth + 1)
			if !ok {
				return nil, false
			}
			args = append(args, n)
			p.skip()
			if p.i < len(p.s) && p.s[p.i] == ',' {
				p.i++
				continue
			}
			break
		}
		if p.i >= len(p.s) || p.s[p.i] != ')' {
			return nil, false
		}
		p.i++
		switch name {
		case "calc", "-webkit-calc":
			if len(args) != 1 {
				return nil, false
			}
			return args[0], true
		case "sin", "cos", "tan", "sqrt", "pow", "hypot", "abs":
			return foldMathFunc(name, args)
		case "min":
			return &calcNode{op: 'm', list: args}, true
		case "max":
			return &calcNode{op: 'M', list: args}, true
		case "clamp":
			if len(args) != 3 {
				return nil, false
			}
			return &calcNode{op: 'c', list: args}, true
		}
		return nil, false
	}
	// number with optional unit
	j := p.i
	if j < len(p.s) && (p.s[j] == '+' || p.s[j] == '-') {
		j++
	}
	for j < len(p.s) && (p.s[j] >= '0' && p.s[j] <= '9' || p.s[j] == '.') {
		j++
	}
	if j < len(p.s) && (p.s[j] == 'e' || p.s[j] == 'E') && j+1 < len(p.s) && (p.s[j+1] >= '0' && p.s[j+1] <= '9' || p.s[j+1] == '-' || p.s[j+1] == '+') {
		j += 2
		for j < len(p.s) && p.s[j] >= '0' && p.s[j] <= '9' {
			j++
		}
	}
	v, err := strconv.ParseFloat(p.s[p.i:j], 64)
	if err != nil {
		return nil, false
	}
	k := j
	for k < len(p.s) && (isAlpha(p.s[k]) || p.s[k] == '%') {
		k++
	}
	unit := p.s[j:k]
	p.i = k
	switch unit {
	case "":
		return &calcNode{op: 'n', px: v, isNum: true}, true
	case "px":
		return &calcNode{op: 'n', px: v}, true
	case "%":
		return &calcNode{op: 'n', pct: v, isPct: true}, true
	case "pt":
		return &calcNode{op: 'n', px: v * 96 / 72}, true
	case "in":
		return &calcNode{op: 'n', px: v * 96}, true
	case "cm":
		return &calcNode{op: 'n', px: v * 96 / 2.54}, true
	case "mm":
		return &calcNode{op: 'n', px: v * 96 / 25.4}, true
	case "pc":
		return &calcNode{op: 'n', px: v * 16}, true
	case "q", "Q":
		return &calcNode{op: 'n', px: v * 96 / 101.6}, true
	case "deg":
		return &calcNode{op: 'n', px: v * math.Pi / 180, isAng: true}, true
	case "grad":
		return &calcNode{op: 'n', px: v * math.Pi / 200, isAng: true}, true
	case "rad":
		return &calcNode{op: 'n', px: v, isAng: true}, true
	case "turn":
		return &calcNode{op: 'n', px: v * 2 * math.Pi, isAng: true}, true
	}
	return nil, false
}

// foldMathFunc folds sin(), cos(), tan(), sqrt(), pow(), hypot() and abs()
// (CSS Values 4 section 10) over constant arguments into a leaf. An argument
// with a percentage cannot be known here, so such a call is rejected rather
// than guessed at. sin, cos and tan take an angle or a number of radians and
// give a number; sqrt and pow take numbers; hypot and abs keep their
// argument's type.
func foldMathFunc(name string, args []*calcNode) (*calcNode, bool) {
	vals := make([]float64, len(args))
	for i, a := range args {
		px, pct, ok := a.linear()
		if !ok || pct != 0 || a.usesPercent() {
			return nil, false
		}
		vals[i] = px
	}
	var v float64
	num := true
	switch name {
	case "sin", "cos", "tan":
		if len(vals) != 1 {
			return nil, false
		}
		switch name {
		case "sin":
			v = gomath.Sin(vals[0])
		case "cos":
			v = gomath.Cos(vals[0])
		default:
			v = gomath.Tan(vals[0])
		}
	case "sqrt":
		if len(vals) != 1 || vals[0] < 0 {
			return nil, false
		}
		v = math.Sqrt(vals[0])
	case "pow":
		if len(vals) != 2 {
			return nil, false
		}
		v = gomath.Pow(vals[0], vals[1])
	case "hypot":
		num = args[0].isNumber()
		for _, x := range vals {
			v = gomath.Hypot(v, x)
		}
	case "abs":
		if len(vals) != 1 {
			return nil, false
		}
		num = args[0].isNumber()
		v = math.Abs(vals[0])
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, false
	}
	return &calcNode{op: 'n', px: v, isNum: num}, true
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func trimSpace(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t' || s[j-1] == '\n' || s[j-1] == '\r') {
		j--
	}
	return s[i:j]
}

// parseCalcSize reads the inside of calc-size(): a basis, a comma and an
// expression over size.
func parseCalcSize(in string) (Length, bool) {
	args := splitTopCommas(in)
	if len(args) != 2 {
		return Length{}, false
	}
	var basis *Length
	switch b := trimSpace(args[0]); b {
	case "any":
	default:
		l, ok := ParseLength(b)
		if !ok || l.Kind == LengthNone {
			return Length{}, false
		}
		basis = &l
	}
	p := calcParser{s: args[1], allowSize: true}
	n, ok := p.parseTop()
	if !ok {
		return Length{}, false
	}
	return Length{Kind: LengthCalcSize, expr: n, basis: basis}, true
}

// sizeFor evaluates a calc-size() length given the basis size in px (ignored
// for any) and the percentage basis.
func (l Length) calcSizeValue(size, pctBasis float64) float64 {
	if l.expr == nil {
		return 0
	}
	return l.expr.evalS(pctBasis, size)
}
