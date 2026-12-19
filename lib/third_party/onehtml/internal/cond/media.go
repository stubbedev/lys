// Package cond evaluates the conditions of conditional rules: media queries
// (Media Queries 4 and 5, with range syntax) and @supports conditions (CSS
// Conditional 3 and 4). Both are parsed from the tokens of internal/css and
// evaluated at once; neither recurses deeper than maxDepth.
package cond

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Env describes the output a media query is evaluated against. The zero value
// is a 1280 x 720 light-scheme screen with no preferences set.
type Env struct {
	// Print selects the print media type; otherwise it is screen.
	Print bool
	// Width and Height are the viewport in CSS px; zero means 1280 x 720.
	Width, Height float64
	// Dark is prefers-color-scheme: dark.
	Dark bool
	// ReducedMotion is prefers-reduced-motion: reduce.
	ReducedMotion bool
	// Contrast is prefers-contrast: "", "more", "less" or "custom".
	Contrast string
	// ForcedColors is forced-colors: active.
	ForcedColors bool
	// Scripting is scripting: enabled; otherwise scripting is none.
	Scripting bool
	// DevicePixelRatio is the resolution in dppx; zero means 1.
	DevicePixelRatio float64
	// ReducedTransparency and ReducedData are prefers-reduced-transparency
	// and prefers-reduced-data: reduce.
	ReducedTransparency, ReducedData bool
	// HoverNone and AnyHoverNone make hover and any-hover "none" (default "hover").
	HoverNone, AnyHoverNone bool
	// Pointer and AnyPointer are "none", "coarse" or "fine"; empty means "fine".
	Pointer, AnyPointer string
	// ColorBits is the bits per color component, zero meaning 8; Monochrome
	// makes the display monochrome: color is 0 and monochrome is 8.
	ColorBits  int
	Monochrome bool

	// Container, when set, evaluates a container query: the size features
	// read the query container instead of the viewport.
	Container *ContainerEnv
}

func (e *Env) width() float64 {
	if e.Width > 0 {
		return e.Width
	}
	return 1280
}

func (e *Env) height() float64 {
	if e.Height > 0 {
		return e.Height
	}
	return 720
}

// A tri is a three-valued truth: media queries and @supports conditions can be
// unknown, which a query list treats as false.
type tri uint8

const (
	triFalse tri = iota
	triTrue
	triUnknown
)

func triNot(a tri) tri {
	switch a {
	case triTrue:
		return triFalse
	case triFalse:
		return triTrue
	}
	return triUnknown
}

func triAnd(a, b tri) tri {
	if a == triFalse || b == triFalse {
		return triFalse
	}
	if a == triUnknown || b == triUnknown {
		return triUnknown
	}
	return triTrue
}

func triOr(a, b tri) tri {
	if a == triTrue || b == triTrue {
		return triTrue
	}
	if a == triUnknown || b == triUnknown {
		return triUnknown
	}
	return triFalse
}

// maxDepth bounds the nesting of parenthesised conditions.
const maxDepth = 32

// Matches evaluates the media query list in tokens [lo, hi) of t. An empty
// list matches. A query that does not parse is "not all" and the others still
// count, as Media Queries 4 section 3.1 says.
func Matches(t *css.Tokens, lo, hi int, env *Env) bool {
	if a, b := t.TrimWS(lo, hi); a >= b {
		return true
	}
	if env == nil {
		env = &Env{}
	}
	matched := false
	t.SplitComma(lo, hi, func(a, b int) bool {
		if queryMatches(t, a, b, env) {
			matched = true
			return false
		}
		return true
	})
	return matched
}

// MatchesText is Matches for a media query list held in a string, as in a
// media attribute.
func MatchesText(s string, env *Env) bool {
	t, err := css.Tokenize(s, nil)
	if err != nil {
		return false
	}
	return Matches(t, 0, len(t.Toks), env)
}

type mp struct {
	t     *css.Tokens
	i, hi int
	env   *Env
	depth int
}

func (p *mp) skip() { p.i = p.t.SkipWS(p.i, p.hi) }

func (p *mp) done() bool { p.skip(); return p.i >= p.hi }

func (p *mp) isIdent(w string) bool {
	return p.i < p.hi && p.t.Kind(p.i) == css.Ident && p.t.ValueEquals(p.i, w)
}

func queryMatches(t *css.Tokens, lo, hi int, env *Env) bool {
	p := &mp{t: t, i: lo, hi: hi, env: env}
	p.skip()
	if p.i >= p.hi {
		return false
	}
	if p.t.Kind(p.i) == css.Ident && !p.isIdent("not") || p.isIdent("not") && p.nextIsType() {
		neg := false
		if p.isIdent("not") {
			neg = true
			p.i++
			p.skip()
		} else if p.isIdent("only") {
			p.i++
			p.skip()
		}
		if p.i >= p.hi || p.t.Kind(p.i) != css.Ident {
			return false
		}
		typ := css.ASCIILower(p.t.Value(p.i))
		switch typ {
		case "and", "or", "not", "only", "layer":
			return false
		}
		p.i++
		var res tri
		switch typ {
		case "all":
			res = triTrue
		case "screen":
			res = boolTri(!env.Print)
		case "print":
			res = boolTri(env.Print)
		default:
			res = triFalse // the deprecated types match nothing
		}
		if !p.done() {
			if !p.isIdent("and") {
				return false
			}
			p.i++
			c, ok := p.conditionNoOr()
			if !ok || !p.done() {
				return false
			}
			res = triAnd(res, c)
		}
		if neg {
			res = triNot(res)
		}
		return res == triTrue
	}
	c, ok := p.condition()
	if !ok || !p.done() {
		return false
	}
	return c == triTrue
}

// nextIsType reports whether the token after "not" starts a media type rather
// than a parenthesised condition.
func (p *mp) nextIsType() bool {
	j := p.t.SkipWS(p.i+1, p.hi)
	return j < p.hi && p.t.Kind(j) == css.Ident
}

func boolTri(b bool) tri {
	if b {
		return triTrue
	}
	return triFalse
}

// condition parses <media-condition>: not <in-parens>, or in-parens joined by
// "and" or by "or".
func (p *mp) condition() (tri, bool) {
	p.skip()
	if p.isIdent("not") {
		p.i++
		v, ok := p.inParens()
		return triNot(v), ok
	}
	return p.chain(true)
}

func (p *mp) conditionNoOr() (tri, bool) {
	p.skip()
	if p.isIdent("not") {
		p.i++
		v, ok := p.inParens()
		return triNot(v), ok
	}
	return p.chain(false)
}

func (p *mp) chain(allowOr bool) (tri, bool) {
	v, ok := p.inParens()
	if !ok {
		return triFalse, false
	}
	op := ""
	for {
		p.skip()
		var w string
		switch {
		case p.isIdent("and"):
			w = "and"
		case allowOr && p.isIdent("or"):
			w = "or"
		default:
			return v, true
		}
		if op != "" && op != w {
			return triFalse, false // and and or cannot mix without parentheses
		}
		op = w
		p.i++
		n, ok := p.inParens()
		if !ok {
			return triFalse, false
		}
		if w == "and" {
			v = triAnd(v, n)
		} else {
			v = triOr(v, n)
		}
	}
}

// inParens parses <media-in-parens>: a parenthesised condition or feature, or
// <general-enclosed>, which is unknown.
func (p *mp) inParens() (tri, bool) {
	p.skip()
	if p.i >= p.hi {
		return triFalse, false
	}
	k := p.t.Kind(p.i)
	switch k {
	case css.LParen:
		lo, hi := p.t.Inner(p.i)
		p.i = p.t.Next(p.i)
		if p.depth >= maxDepth {
			return triUnknown, true
		}
		return p.inner(lo, hi), true
	case css.Function:
		fn := p.t.Value(p.i)
		lo, hi := p.t.Inner(p.i)
		p.i = p.t.Next(p.i)
		if p.env.Container != nil && css.ASCIILower(fn) == "style" {
			return styleQuery(p.t, lo, hi, p.env.Container), true
		}
		return triUnknown, true
	}
	return triFalse, false
}

// inner evaluates what is inside parentheses: a nested condition, or a
// feature test; anything else is unknown.
func (p *mp) inner(lo, hi int) tri {
	a, b := p.t.TrimWS(lo, hi)
	if a >= b {
		return triUnknown
	}
	// A nested condition starts with "not" or another parenthesis.
	if k := p.t.Kind(a); k == css.LParen || (k == css.Function && !isMathFunction(p.t.Value(a))) || (k == css.Ident && p.t.ValueEquals(a, "not")) {
		sub := &mp{t: p.t, i: a, hi: b, env: p.env, depth: p.depth + 1}
		v, ok := sub.condition()
		if ok && sub.done() {
			return v
		}
		return triUnknown
	}
	return evalFeature(p.t, a, b, p.env)
}

// --- features ---

type featKind uint8

const (
	fNumber featKind = iota // a length or number measured in px
	fRatio
	fRes
	fInt
	fEnum
	fPlainNumber // a <number> only: the legacy -webkit-device-pixel-ratio
)

type feature struct {
	kind featKind
	num  func(e *Env) float64
	enum func(e *Env) string
	// values lists the keywords a discrete feature accepts.
	values []string
}

var features = map[string]feature{
	"width":        {kind: fNumber, num: func(e *Env) float64 { return e.width() }},
	"height":       {kind: fNumber, num: func(e *Env) float64 { return e.height() }},
	"device-width": {kind: fNumber, num: func(e *Env) float64 { return e.width() }},
	"device-height": {kind: fNumber, num: func(e *Env) float64 {
		return e.height()
	}},
	"aspect-ratio":        {kind: fRatio, num: func(e *Env) float64 { return e.width() / e.height() }},
	"device-aspect-ratio": {kind: fRatio, num: func(e *Env) float64 { return e.width() / e.height() }},
	"resolution": {kind: fRes, num: func(e *Env) float64 {
		if e.DevicePixelRatio > 0 {
			return e.DevicePixelRatio
		}
		return 1
	}},
	// Compatibility Standard 2.1: the legacy prefixed ratio is a number, and
	// its min- and max- forms put the prefix before them.
	"-webkit-device-pixel-ratio": {kind: fPlainNumber, num: func(e *Env) float64 {
		if e.DevicePixelRatio > 0 {
			return e.DevicePixelRatio
		}
		return 1
	}},
	"color": {kind: fInt, num: func(e *Env) float64 {
		switch {
		case e.Monochrome:
			return 0
		case e.ColorBits > 0:
			return float64(e.ColorBits)
		}
		return 8
	}},
	"color-index": {kind: fInt, num: func(*Env) float64 { return 0 }},
	"monochrome": {kind: fInt, num: func(e *Env) float64 {
		if e.Monochrome {
			return 8
		}
		return 0
	}},
	"grid": {kind: fInt, num: func(*Env) float64 { return 0 }},
	"orientation": {kind: fEnum, values: []string{"portrait", "landscape"}, enum: func(e *Env) string {
		if e.height() >= e.width() {
			return "portrait"
		}
		return "landscape"
	}},
	"prefers-color-scheme": {kind: fEnum, values: []string{"light", "dark"}, enum: func(e *Env) string {
		if e.Dark {
			return "dark"
		}
		return "light"
	}},
	"prefers-reduced-motion": {kind: fEnum, values: []string{"no-preference", "reduce"}, enum: func(e *Env) string {
		if e.ReducedMotion {
			return "reduce"
		}
		return "no-preference"
	}},
	"prefers-contrast": {kind: fEnum, values: []string{"no-preference", "more", "less", "custom"}, enum: func(e *Env) string {
		if e.Contrast == "" {
			return "no-preference"
		}
		return e.Contrast
	}},
	"forced-colors": {kind: fEnum, values: []string{"none", "active"}, enum: func(e *Env) string {
		if e.ForcedColors {
			return "active"
		}
		return "none"
	}},
	"prefers-reduced-transparency": {kind: fEnum, values: []string{"no-preference", "reduce"}, enum: func(e *Env) string { return reduceOrNo(e.ReducedTransparency) }},
	"prefers-reduced-data":         {kind: fEnum, values: []string{"no-preference", "reduce"}, enum: func(e *Env) string { return reduceOrNo(e.ReducedData) }},
	"inverted-colors":              {kind: fEnum, values: []string{"none", "inverted"}, enum: func(*Env) string { return "none" }},
	"hover":                        {kind: fEnum, values: []string{"none", "hover"}, enum: func(e *Env) string { return hoverOrNone(e.HoverNone) }},
	"any-hover":                    {kind: fEnum, values: []string{"none", "hover"}, enum: func(e *Env) string { return hoverOrNone(e.AnyHoverNone) }},
	"pointer":                      {kind: fEnum, values: []string{"none", "coarse", "fine"}, enum: func(e *Env) string { return pointerOrFine(e.Pointer) }},
	"any-pointer":                  {kind: fEnum, values: []string{"none", "coarse", "fine"}, enum: func(e *Env) string { return pointerOrFine(e.AnyPointer) }},
	"display-mode":                 {kind: fEnum, values: []string{"fullscreen", "standalone", "minimal-ui", "browser", "picture-in-picture"}, enum: func(*Env) string { return "browser" }},
	"scripting": {kind: fEnum, values: []string{"none", "initial-only", "enabled"}, enum: func(e *Env) string {
		if e.Scripting {
			return "enabled"
		}
		return "none"
	}},
	"update": {kind: fEnum, values: []string{"none", "slow", "fast"}, enum: func(e *Env) string {
		if e.Print {
			return "none"
		}
		return "fast"
	}},
	"overflow-block": {kind: fEnum, values: []string{"none", "scroll", "paged"}, enum: func(e *Env) string {
		if e.Print {
			return "paged"
		}
		return "scroll"
	}},
	"overflow-inline": {kind: fEnum, values: []string{"none", "scroll"}, enum: func(e *Env) string {
		if e.Print {
			return "none"
		}
		return "scroll"
	}},
	"dynamic-range":       {kind: fEnum, values: []string{"standard", "high"}, enum: func(*Env) string { return "standard" }},
	"video-dynamic-range": {kind: fEnum, values: []string{"standard", "high"}, enum: func(*Env) string { return "standard" }},
	"color-gamut":         {kind: fEnum, values: []string{"srgb", "p3", "rec2020"}, enum: func(*Env) string { return "srgb" }},
}

func reduceOrNo(b bool) string {
	if b {
		return "reduce"
	}
	return "no-preference"
}

func hoverOrNone(none bool) string {
	if none {
		return "none"
	}
	return "hover"
}

func pointerOrFine(p string) string {
	if p == "" {
		return "fine"
	}
	return p
}

// colorGamutIncludes: a gamut test is true for the display gamut and every
// smaller one.
func gamutMatches(want, have string) bool {
	rank := map[string]int{"srgb": 0, "p3": 1, "rec2020": 2}
	return rank[want] <= rank[have]
}

type value struct {
	num   float64
	ident string
	ok    bool
	isNum bool
}

// parseValue reads one media feature value of the kind the feature takes,
// from tokens [lo, hi) trimmed of whitespace.
func parseValue(t *css.Tokens, lo, hi int, f feature, env *Env) value {
	lo, hi = t.TrimWS(lo, hi)
	if lo >= hi {
		return value{}
	}
	switch f.kind {
	case fEnum:
		if hi == lo+1 && t.Kind(lo) == css.Ident {
			return value{ident: css.ASCIILower(t.Value(lo)), ok: true}
		}
		return value{}
	case fInt:
		if hi == lo+1 && t.Kind(lo) == css.Number && t.IsInteger(lo) {
			return value{num: t.Number(lo), ok: true, isNum: true}
		}
		return value{}
	case fRatio:
		return parseRatio(t, lo, hi)
	case fPlainNumber:
		if hi == lo+1 && t.Kind(lo) == css.Number {
			return value{num: t.Number(lo), ok: true, isNum: true}
		}
		return value{}
	case fRes:
		if hi == lo+1 && t.Kind(lo) == css.Ident && t.ValueEquals(lo, "infinite") {
			return value{num: math.Inf(1), ok: true, isNum: true}
		}
		if hi == lo+1 && t.Kind(lo) == css.Dimension {
			n := t.Number(lo)
			switch css.ASCIILower(t.Unit(lo)) {
			case "dppx", "x":
				return value{num: n, ok: true, isNum: true}
			case "dpi":
				return value{num: n / 96, ok: true, isNum: true}
			case "dpcm":
				return value{num: n * 2.54 / 96, ok: true, isNum: true}
			}
		}
		return value{}
	}
	// A length.
	if px, ok := mediaLength(t, lo, hi, env); ok {
		return value{num: px, ok: true, isNum: true}
	}
	return value{}
}

func parseRatio(t *css.Tokens, lo, hi int) value {
	if t.Kind(lo) != css.Number || t.Number(lo) < 0 {
		return value{}
	}
	a := t.Number(lo)
	j := t.SkipWS(lo+1, hi)
	if j >= hi {
		return value{num: a, ok: true, isNum: true}
	}
	if !t.IsDelim(j, '/') {
		return value{}
	}
	j = t.SkipWS(j+1, hi)
	if j >= hi-0 || t.Kind(j) != css.Number || t.SkipWS(j+1, hi) < hi {
		return value{}
	}
	b := t.Number(j)
	if b == 0 {
		if a == 0 {
			return value{}
		}
		return value{num: math.Inf(1), ok: true, isNum: true}
	}
	return value{num: a / b, ok: true, isNum: true}
}

// lengthPx converts an absolute or font-relative length to px. Relative
// lengths in a media query use the initial font size, 16px.
func lengthPx(n float64, unit string) (float64, bool) {
	switch css.ASCIILower(unit) {
	case "px":
		return n, true
	case "em", "rem":
		return n * 16, true
	case "ex", "rex":
		return n * 8, true
	case "ch", "rch":
		return n * 8, true
	case "cap", "rcap":
		return n * 11, true
	case "ic", "ric":
		return n * 16, true
	case "lh", "rlh":
		return n * 18, true
	case "cm":
		return n * 96 / 2.54, true
	case "mm":
		return n * 96 / 25.4, true
	case "q":
		return n * 96 / 101.6, true
	case "in":
		return n * 96, true
	case "pt":
		return n * 96 / 72, true
	case "pc":
		return n * 16, true
	}
	return 0, false
}

func evalFeature(t *css.Tokens, lo, hi int, env *Env) tri {
	// Plain: name ":" value; boolean: name; range: a mix with <, > and =.
	hasColon, hasCmp := false, false
	for i := lo; i < hi; i = t.Next(i) {
		switch {
		case t.Kind(i) == css.Colon:
			hasColon = true
		case t.IsDelim(i, '<') || t.IsDelim(i, '>') || t.IsDelim(i, '='):
			hasCmp = true
		}
	}
	switch {
	case hasCmp && !hasColon:
		return evalRange(t, lo, hi, env)
	case hasColon && !hasCmp:
		return evalPlain(t, lo, hi, env)
	case !hasColon && !hasCmp:
		return evalBoolean(t, lo, hi, env)
	}
	return triUnknown
}

func evalBoolean(t *css.Tokens, lo, hi int, env *Env) tri {
	if hi != lo+1 || t.Kind(lo) != css.Ident {
		return triUnknown
	}
	name := css.ASCIILower(t.Value(lo))
	f, ok := env.feature(name)
	if !ok {
		return triUnknown
	}
	switch f.kind {
	case fEnum:
		e := f.enum(env)
		if e == "" {
			return triUnknown
		}
		return boolTri(e != "none" && e != "no-preference")
	}
	n := f.num(env)
	if math.IsNaN(n) {
		return triUnknown
	}
	return boolTri(n != 0)
}

func evalPlain(t *css.Tokens, lo, hi int, env *Env) tri {
	if t.Kind(lo) != css.Ident {
		return triUnknown
	}
	name := css.ASCIILower(t.Value(lo))
	j := t.SkipWS(lo+1, hi)
	if j >= hi || t.Kind(j) != css.Colon {
		return triUnknown
	}
	op := 0 // 0 equals, -1 max, +1 min
	prefixed := false
	switch {
	case len(name) > 4 && name[:4] == "min-":
		op, name = 1, name[4:]
	case len(name) > 4 && name[:4] == "max-":
		op, name = -1, name[4:]
	case len(name) > 12 && name[:12] == "-webkit-min-":
		op, name, prefixed = 1, "-webkit-"+name[12:], true
	case len(name) > 12 && name[:12] == "-webkit-max-":
		op, name, prefixed = -1, "-webkit-"+name[12:], true
	}
	f, ok := env.feature(name)
	if !ok || (f.kind == fPlainNumber && op != 0 && !prefixed) {
		return triUnknown
	}
	v := parseValue(t, j+1, hi, f, env)
	if !v.ok {
		return triUnknown
	}
	if f.kind == fEnum {
		if op != 0 {
			return triUnknown // min- and max- take only range-valued features
		}
		if !contains(f.values, v.ident) {
			return triUnknown
		}
		if name == "color-gamut" {
			return boolTri(gamutMatches(v.ident, f.enum(env)))
		}
		have := f.enum(env)
		if have == "" {
			return triUnknown
		}
		return boolTri(have == v.ident)
	}
	if name == "grid" || name == "orientation" || (op != 0 && f.kind == fEnum) {
		if op != 0 {
			return triUnknown
		}
	}
	have := f.num(env)
	if math.IsNaN(have) {
		return triUnknown
	}
	switch op {
	case 1:
		return boolTri(have >= v.num)
	case -1:
		return boolTri(have <= v.num)
	}
	return boolTri(numEq(have, v.num))
}

func numEq(a, b float64) bool { return math.Abs(a-b) < 1e-9*math.Max(1, math.Abs(b)) }

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// evalRange handles "value op name", "name op value" and the double form
// "value op name op value".
func evalRange(t *css.Tokens, lo, hi int, env *Env) tri {
	type part struct {
		lo, hi int
	}
	var parts []part
	var ops []string
	start := lo
	i := lo
	for i < hi {
		if t.IsDelim(i, '<') || t.IsDelim(i, '>') || t.IsDelim(i, '=') {
			op := string(t.DelimRune(i))
			j := i + 1
			if op != "=" && j < hi && t.IsDelim(j, '=') {
				op += "="
				j++
			}
			parts = append(parts, part{start, i})
			ops = append(ops, op)
			start = j
			i = j
			if len(ops) > 2 {
				return triUnknown
			}
			continue
		}
		i = t.Next(i)
	}
	parts = append(parts, part{start, hi})
	if len(ops) == 0 || len(parts) != len(ops)+1 {
		return triUnknown
	}
	nameAt := -1
	var f feature
	var fname string
	for k, pt := range parts {
		a, b := t.TrimWS(pt.lo, pt.hi)
		if b == a+1 && t.Kind(a) == css.Ident {
			if ff, ok := env.feature(css.ASCIILower(t.Value(a))); ok && ff.kind != fEnum && ff.kind != fPlainNumber {
				if nameAt >= 0 {
					return triUnknown
				}
				nameAt, f, fname = k, ff, css.ASCIILower(t.Value(a))
			}
		}
	}
	_ = fname
	if nameAt < 0 {
		return triUnknown
	}
	if len(ops) == 2 {
		if nameAt != 1 {
			return triUnknown
		}
		// Both operators must point the same way, and neither may be "=".
		if ops[0] == "=" || ops[1] == "=" || ops[0][0] != ops[1][0] {
			return triUnknown
		}
	} else if nameAt != 0 && nameAt != 1 {
		return triUnknown
	}
	have := f.num(env)
	if math.IsNaN(have) {
		return triUnknown
	}
	res := triTrue
	for k, op := range ops {
		other := parts[k]
		left := true // the name is on the right of this operator unless k >= nameAt
		if k >= nameAt {
			other = parts[k+1]
			left = false
		}
		v := parseValue(t, other.lo, other.hi, f, env)
		if !v.ok {
			return triUnknown
		}
		var a, b float64
		if left { // value op name
			a, b = v.num, have
		} else { // name op value
			a, b = have, v.num
		}
		var ok bool
		switch op {
		case "<":
			ok = a < b
		case "<=":
			ok = a <= b || numEq(a, b)
		case ">":
			ok = a > b
		case ">=":
			ok = a >= b || numEq(a, b)
		case "=":
			ok = numEq(a, b)
		}
		res = triAnd(res, boolTri(ok))
	}
	return res
}
