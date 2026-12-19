package onerender

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/css"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Animatable values (CSS Transitions 1 "animatable properties", CSS Values 4
// "combining values"): each value is read from computed-style text, mixed
// with another of the same type and written back as text, so one engine
// serves every property whatever typed field it ends up in.

type valKind uint8

const (
	vkDiscrete     valKind = iota // flips at the midpoint
	vkNumber                      // a real number
	vkInteger                     // a number rounded after mixing
	vkLength                      // a length or percentage
	vkLengthPos                   // the same, never negative
	vkColor                       // a colour
	vkPair                        // a pair of lengths (border radii)
	vkPosList                     // a list of two-value positions or sizes
	vkShadow                      // box-shadow
	vkTextShadow                  // text-shadow
	vkFilter                      // a filter function list
	vkTransform                   // transform
	vkTranslate                   // translate
	vkRotate                      // rotate
	vkScale                       // scale
	vkAspect                      // aspect-ratio
	vkTracks                      // grid-template-columns / rows
	vkShape                       // clip-path basic shapes
	vkVisibility                  // visibility
	vkWeight                      // font-weight, bounded 1..1000
	vkPercent                     // font-stretch: a percentage
	vkOffsetRotate                // offset-rotate
)

var valKinds = map[string]valKind{}

func init() {
	set := func(k valKind, names ...string) {
		for _, n := range names {
			valKinds[n] = k
		}
	}
	set(vkNumber, "opacity", "flex-grow", "flex-shrink", "font-size-adjust", "fill-opacity", "stroke-opacity", "stop-opacity",
		"flood-opacity", "shape-image-threshold", "tab-size", "zoom", "line-height-number")
	set(vkInteger, "order", "z-index", "widows", "orphans", "column-count")
	set(vkLength, "margin-top", "margin-right", "margin-bottom", "margin-left", "top", "right", "bottom", "left",
		"text-indent", "letter-spacing", "word-spacing", "outline-offset", "background-position-x", "background-position-y",
		"text-underline-offset", "vertical-align", "scroll-margin-top", "scroll-margin-right", "scroll-margin-bottom",
		"scroll-margin-left", "scroll-padding-top", "scroll-padding-right", "scroll-padding-bottom", "scroll-padding-left",
		"mask-position-x", "mask-position-y", "line-height", "shape-margin", "stroke-width", "stroke-dashoffset",
		"border-spacing", "offset-distance", "inset-block-start", "inset-inline-start")
	set(vkLengthPos, "width", "height", "min-width", "min-height", "max-width", "max-height", "padding-top", "padding-right",
		"padding-bottom", "padding-left", "border-top-width", "border-right-width", "border-bottom-width", "border-left-width",
		"outline-width", "flex-basis", "column-gap", "row-gap", "font-size", "perspective", "column-width", "column-rule-width",
		"text-decoration-thickness")
	set(vkColor, "color", "background-color", "border-top-color", "border-right-color", "border-bottom-color", "border-left-color",
		"outline-color", "text-decoration-color", "column-rule-color", "caret-color", "accent-color", "fill", "stroke",
		"flood-color", "lighting-color", "stop-color", "text-emphasis-color", "-webkit-text-fill-color",
		"-webkit-text-stroke-color", "-webkit-tap-highlight-color")
	set(vkPair, "border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius")
	set(vkPosList, "background-size", "mask-size", "object-position",
		"perspective-origin", "transform-origin", "mask-position", "-webkit-mask-position", "-webkit-mask-size")
	set(vkShadow, "box-shadow")
	set(vkTextShadow, "text-shadow")
	set(vkFilter, "filter", "backdrop-filter")
	set(vkTransform, "transform")
	set(vkTranslate, "translate")
	set(vkRotate, "rotate")
	set(vkScale, "scale")
	set(vkAspect, "aspect-ratio")
	set(vkTracks, "grid-template-columns", "grid-template-rows")
	set(vkShape, "clip-path", "shape-outside")
	set(vkVisibility, "visibility")
	set(vkWeight, "font-weight")
	set(vkPercent, "font-stretch")
	set(vkOffsetRotate, "offset-rotate")
	valKinds["offset-position"] = vkPosList
	valKinds["offset-anchor"] = vkPosList
}

// discreteProps are properties that animate by flipping, and so take part in
// a transition only with transition-behavior: allow-discrete.
var discreteProps = []string{
	"display", "content", "overflow-x", "overflow-y", "position", "float", "clear", "box-sizing", "cursor", "pointer-events",
	"text-align", "white-space", "list-style-type", "flex-direction", "flex-wrap", "font-style", "text-decoration-line",
	"text-transform", "user-select", "direction", "background-image", "background-repeat", "align-items", "align-self",
	"justify-content", "align-content", "border-top-style", "border-right-style", "border-bottom-style", "border-left-style",
	"outline-style", "overflow-wrap", "word-break", "table-layout", "mix-blend-mode", "isolation", "font-family",
}

// animCtx carries what turning specified text into computed text needs.
type animCtx struct {
	u   unitCtx
	cur string // the element's computed colour, for currentcolor
	// custom names the property each registered custom property interpolates
	// like.
	custom map[string]string
}

func fmtNum(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	v = math.Round(v*1e6) / 1e6
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// ---- splitting helpers ----

// animSplit splits s at top-level runs of the separator: white space when sep
// is ' ', else the byte itself, outside parentheses and quotes.
func animSplit(s string, sep byte) []string {
	var out []string
	depth, start := 0, -1
	var quote byte
	flush := func(i int) {
		if start >= 0 {
			if t := trimSpace(s[start:i]); t != "" || sep != ' ' {
				out = append(out, t)
			}
			start = -1
		}
	}
	if sep == ',' {
		start = 0
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch {
		case c == '"' || c == '\'':
			quote = c
			if start < 0 {
				start = i
			}
		case c == '(':
			depth++
			if start < 0 {
				start = i
			}
		case c == ')':
			depth--
		case sep == ' ' && depth <= 0 && (c == ' ' || c == '\t' || c == '\n'):
			flush(i)
		case sep == ',' && depth <= 0 && c == ',':
			flush(i)
			start = i + 1
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if sep == ' ' {
		flush(len(s))
	} else if start >= 0 {
		out = append(out, trimSpace(s[start:]))
	}
	return out
}

// ---- lengths and percentages ----

// lp is a length-percentage: px plus a percentage (100 is the whole).
type lp struct {
	px, pct float64
	// hp is set when a percentage was written, even 0%: it keeps the calc()
	// form (calc(0% + 10px)) the way browsers write mixed lengths.
	hp bool
}

func (v lp) String() string {
	switch {
	case !v.hp && v.pct == 0 && v.px == 0:
		return "0px"
	case !v.hp && v.pct == 0:
		return fmtNum(v.px) + "px"
	case v.px == 0:
		return fmtNum(v.pct) + "%"
	}
	if v.px < 0 {
		return "calc(" + fmtNum(v.pct) + "% - " + fmtNum(-v.px) + "px)"
	}
	return "calc(" + fmtNum(v.pct) + "% + " + fmtNum(v.px) + "px)"
}

type animCalcVal struct {
	px, pct, n float64
	num, hp    bool
}

type animCalcParser struct {
	s   string
	i   int
	u   unitCtx
	dep int
}

func (c *animCalcParser) ws() {
	for c.i < len(c.s) && (c.s[c.i] == ' ' || c.s[c.i] == '\t' || c.s[c.i] == '\n') {
		c.i++
	}
}

func (c *animCalcParser) expr() (animCalcVal, bool) {
	a, ok := c.term()
	if !ok {
		return a, false
	}
	for {
		c.ws()
		if c.i >= len(c.s) || (c.s[c.i] != '+' && c.s[c.i] != '-') {
			return a, true
		}
		op := c.s[c.i]
		c.i++
		b, ok := c.term()
		if !ok || a.num != b.num {
			return a, false
		}
		if op == '-' {
			b = animCalcVal{-b.px, -b.pct, -b.n, b.num, b.hp}
		}
		a = animCalcVal{a.px + b.px, a.pct + b.pct, a.n + b.n, a.num, a.hp || b.hp}
	}
}

func (c *animCalcParser) term() (animCalcVal, bool) {
	a, ok := c.factor()
	if !ok {
		return a, false
	}
	for {
		c.ws()
		if c.i >= len(c.s) || (c.s[c.i] != '*' && c.s[c.i] != '/') {
			return a, true
		}
		op := c.s[c.i]
		c.i++
		b, ok := c.factor()
		if !ok {
			return a, false
		}
		switch {
		case op == '*' && b.num:
			a = animCalcVal{a.px * b.n, a.pct * b.n, a.n * b.n, a.num, a.hp}
		case op == '*' && a.num:
			a = animCalcVal{b.px * a.n, b.pct * a.n, 0, false, b.hp}
		case op == '/' && b.num && b.n != 0:
			a = animCalcVal{a.px / b.n, a.pct / b.n, a.n / b.n, a.num, a.hp}
		default:
			return a, false
		}
	}
}

func (c *animCalcParser) factor() (animCalcVal, bool) {
	c.ws()
	if c.i >= len(c.s) || c.dep > 32 {
		return animCalcVal{}, false
	}
	if c.s[c.i] == '(' || (len(c.s)-c.i > 5 && asciiLower(c.s[c.i:c.i+5]) == "calc(") {
		if c.s[c.i] != '(' {
			c.i += 4
		}
		c.i++
		c.dep++
		v, ok := c.expr()
		c.dep--
		c.ws()
		if !ok || c.i >= len(c.s) || c.s[c.i] != ')' {
			return v, false
		}
		c.i++
		return v, true
	}
	j := c.i
	if j < len(c.s) && (c.s[j] == '+' || c.s[j] == '-') {
		j++
	}
	for j < len(c.s) && (c.s[j] >= '0' && c.s[j] <= '9' || c.s[j] == '.') {
		j++
	}
	// An exponent: 1e3 (but not the unit em).
	if j < len(c.s) && (c.s[j] == 'e' || c.s[j] == 'E') && j+1 < len(c.s) && (c.s[j+1] >= '0' && c.s[j+1] <= '9' || (c.s[j+1] == '-' || c.s[j+1] == '+') && j+2 < len(c.s) && c.s[j+2] >= '0' && c.s[j+2] <= '9') {
		j += 2
		for j < len(c.s) && c.s[j] >= '0' && c.s[j] <= '9' {
			j++
		}
	}
	v, err := strconv.ParseFloat(c.s[c.i:j], 64)
	if err != nil {
		return animCalcVal{}, false
	}
	k := j
	for k < len(c.s) && isAlpha(c.s[k]) {
		k++
	}
	unit := c.s[j:k]
	if k < len(c.s) && c.s[k] == '%' && unit == "" {
		c.i = k + 1
		return animCalcVal{pct: v, hp: true}, true
	}
	c.i = k
	if unit == "" {
		return animCalcVal{n: v, num: true}, true
	}
	sc, ok := c.u.scale(unit)
	if !ok {
		return animCalcVal{}, false
	}
	return animCalcVal{px: float64(v * sc)}, true
}

// parseLP reads a length, a percentage or a linear calc() of them. A bare 0
// counts as a length.
func parseLP(s string, u unitCtx) (lp, bool) {
	s = trimSpace(s)
	if s == "" {
		return lp{}, false
	}
	c := &animCalcParser{s: s, u: u}
	v, ok := c.expr()
	c.ws()
	if !ok || c.i != len(s) {
		return lp{}, false
	}
	if v.num {
		if v.n != 0 {
			return lp{}, false
		}
		return lp{}, true
	}
	return lp{v.px, v.pct, v.hp}, true
}

// mixMathLengths interpolates two length-percentages of which at least one is
// a min(), max() or clamp() that needs a percentage basis. Such a value is not
// a sum of px and a percentage, so the mix is written as a weighted sum of the
// two values, which resolves against the basis later (CSS Values 4 section
// 10.9, observed in browsers). ok1 and ok2 say which side is a plain sum.
func mixMathLengths(a, b string, t float64, ok1, ok2 bool) (string, bool) {
	a, b = trimSpace(a), trimSpace(b)
	operand := func(s string, plain bool) (string, bool) {
		if indexOf(s, "%") < 0 && !plain {
			return "", false
		}
		if _, ok := ParseLength(s); !ok {
			return "", false
		}
		return s, true
	}
	x, okx := operand(a, ok1)
	y, oky := operand(b, ok2)
	if !okx || !oky {
		return "", false
	}
	if t == 0 {
		return x, true
	}
	if t == 1 {
		return y, true
	}
	return "calc(" + fmtNum(1-t) + " * " + x + " + " + fmtNum(t) + " * " + y + ")", true
}

func mixLP(a, b lp, t float64) lp {
	return lp{lerp(a.px, b.px, t), lerp(a.pct, b.pct, t), a.hp || b.hp}
}

func lerp(a, b, t float64) float64 { return float64(a*(1-t)) + float64(b*t) }

// ---- colours ----

type rgba struct{ r, g, b, a float64 } // r, g, b 0..255 and a 0..1, not premultiplied

func parseAnimColor(s string, cur string) (rgba, bool) {
	s = trimSpace(s)
	if asciiLower(s) == "currentcolor" {
		if cur == "" || asciiLower(cur) == "currentcolor" {
			return rgba{0, 0, 0, 1}, true
		}
		s = cur
	}
	c, err := parseCSSColor(s)
	if err != nil || c.IsCurrentColor() {
		return rgba{}, false
	}
	if c.SystemName() == "highlight" {
		// Chrome's Highlight in an unstyled page (observed in Chrome 156).
		return rgba{0, 65, 198, 0.8}, true
	}
	n := c.NRGBA()
	return rgba{float64(n.R), float64(n.G), float64(n.B), float64(n.A) / 255}, true
}

func mixColor(a, b rgba, t float64) rgba {
	pa, pb := a.a, b.a
	al := lerp(pa, pb, t)
	if al <= 0 {
		return rgba{0, 0, 0, 0}
	}
	return rgba{
		lerp(a.r*pa, b.r*pb, t) / al,
		lerp(a.g*pa, b.g*pb, t) / al,
		lerp(a.b*pa, b.b*pb, t) / al,
		al,
	}
}

func chanText(v float64) string {
	v = math.Max(0, math.Min(255, v))
	return strconv.Itoa(int(math.Floor(v + 0.5)))
}

func alphaText(a float64) string {
	a = math.Max(0, math.Min(1, a))
	// The shortest text that is the same 8-bit alpha, as browsers write it.
	for d := 1; d <= 3; d++ {
		s := strconv.FormatFloat(a, 'f', d, 64)
		f, _ := strconv.ParseFloat(s, 64)
		if math.Floor(float64(f*255)+0.5) == math.Floor(float64(a*255)+0.5) {
			return trimZeros(s)
		}
	}
	return trimZeros(strconv.FormatFloat(a, 'f', 4, 64))
}

func trimZeros(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}

func (c rgba) String() string {
	if c.a >= 1 {
		return "rgb(" + chanText(c.r) + ", " + chanText(c.g) + ", " + chanText(c.b) + ")"
	}
	return "rgba(" + chanText(c.r) + ", " + chanText(c.g) + ", " + chanText(c.b) + ", " + alphaText(c.a) + ")"
}

// ---- shadows ----

type animShadow struct {
	c            rgba
	x, y, b, s   float64
	inset        bool
	hasSpread    bool
	colorWritten bool
}

func animParseShadows(s string, cur string, u unitCtx, text bool) ([]animShadow, bool) {
	s = trimSpace(s)
	if asciiLower(s) == "none" || s == "" {
		return nil, true
	}
	var out []animShadow
	for _, item := range animSplit(s, ',') {
		sh := animShadow{c: rgba{0, 0, 0, 1}}
		if cur != "" {
			if c, ok := parseAnimColor(cur, ""); ok {
				sh.c = c
			}
		}
		var lens []float64
		for _, tok := range animSplit(item, ' ') {
			if asciiLower(tok) == "inset" {
				if text {
					return nil, false
				}
				sh.inset = true
				continue
			}
			if l, ok := parseLP(tok, u); ok && l.pct == 0 && (tok[0] == '-' || tok[0] == '+' || tok[0] == '.' || tok[0] >= '0' && tok[0] <= '9' || strings.HasPrefix(tok, "calc(")) {
				lens = append(lens, l.px)
				continue
			}
			c, ok := parseAnimColor(tok, cur)
			if !ok {
				return nil, false
			}
			sh.c, sh.colorWritten = c, true
		}
		if len(lens) < 2 || len(lens) > 4 || text && len(lens) > 3 {
			return nil, false
		}
		sh.x, sh.y = lens[0], lens[1]
		if len(lens) > 2 {
			sh.b = lens[2]
		}
		if len(lens) > 3 {
			sh.s, sh.hasSpread = lens[3], true
		}
		if sh.b < 0 {
			return nil, false
		}
		out = append(out, sh)
		if len(out) > 64 {
			return nil, false
		}
	}
	return out, true
}

func animShadowsText(sh []animShadow, text bool) string {
	if len(sh) == 0 {
		return "none"
	}
	parts := make([]string, len(sh))
	for i, s := range sh {
		p := s.c.String() + " " + fmtNum(s.x) + "px " + fmtNum(s.y) + "px " + fmtNum(s.b) + "px"
		if !text {
			p += " " + fmtNum(s.s) + "px"
			if s.inset {
				p += " inset"
			}
		}
		parts[i] = p
	}
	return strings.Join(parts, ", ")
}

func animMixShadows(a, b []animShadow, t float64) ([]animShadow, bool) {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	out := make([]animShadow, n)
	for i := 0; i < n; i++ {
		var x, y animShadow
		switch {
		case i < len(a) && i < len(b):
			x, y = a[i], b[i]
			if x.inset != y.inset {
				return nil, false
			}
		case i < len(a):
			x = a[i]
			y = animShadow{c: rgba{x.c.r, x.c.g, x.c.b, 0}, inset: x.inset}
			y.c = rgba{0, 0, 0, 0}
		default:
			y = b[i]
			x = animShadow{c: rgba{0, 0, 0, 0}, inset: y.inset}
		}
		out[i] = animShadow{c: mixColor(x.c, y.c, t), x: lerp(x.x, y.x, t), y: lerp(x.y, y.y, t),
			b: math.Max(0, lerp(x.b, y.b, t)), s: lerp(x.s, y.s, t), inset: x.inset}
	}
	return out, true
}

// ---- filters ----

type animFilterFn struct {
	name string
	v    float64
	sh   animShadow
}

var animFilterIdentity = map[string]float64{
	"blur": 0, "brightness": 1, "contrast": 1, "grayscale": 0, "hue-rotate": 0, "invert": 0, "opacity": 1, "saturate": 1, "sepia": 0,
}

func animParseFilter(s string, cur string, u unitCtx) ([]animFilterFn, bool) {
	s = trimSpace(s)
	if asciiLower(s) == "none" || s == "" {
		return nil, true
	}
	var out []animFilterFn
	for _, tok := range animSplit(s, ' ') {
		open := strings.IndexByte(tok, '(')
		if open < 0 || tok[len(tok)-1] != ')' {
			return nil, false
		}
		name, arg := asciiLower(tok[:open]), trimSpace(tok[open+1:len(tok)-1])
		f := animFilterFn{name: name}
		switch name {
		case "drop-shadow":
			shs, ok := animParseShadows(arg, cur, u, true)
			if !ok || len(shs) != 1 {
				return nil, false
			}
			f.sh = shs[0]
		case "blur":
			if arg == "" {
				f.v = 0
			} else if l, ok := parseLP(arg, u); ok && l.pct == 0 {
				f.v = l.px
			} else {
				return nil, false
			}
		case "hue-rotate":
			if arg == "" {
				break
			}
			a, ok := angleOf(arg)
			if !ok {
				return nil, false
			}
			f.v = a * 180 / math.Pi
		default:
			id, ok := animFilterIdentity[name]
			if !ok {
				return nil, false
			}
			f.v = id
			if arg != "" {
				if strings.HasSuffix(arg, "%") {
					x, err := strconv.ParseFloat(arg[:len(arg)-1], 64)
					if err != nil {
						return nil, false
					}
					f.v = x / 100
				} else {
					x, err := strconv.ParseFloat(arg, 64)
					if err != nil {
						return nil, false
					}
					f.v = x
				}
			}
		}
		out = append(out, f)
		if len(out) > 64 {
			return nil, false
		}
	}
	return out, true
}

func animFilterText(fs []animFilterFn) string {
	if len(fs) == 0 {
		return "none"
	}
	parts := make([]string, len(fs))
	for i, f := range fs {
		switch f.name {
		case "blur":
			parts[i] = "blur(" + fmtNum(f.v) + "px)"
		case "hue-rotate":
			parts[i] = "hue-rotate(" + fmtNum(f.v) + "deg)"
		case "drop-shadow":
			parts[i] = "drop-shadow(" + animShadowsText([]animShadow{f.sh}, true) + ")"
		default:
			parts[i] = f.name + "(" + fmtNum(f.v) + ")"
		}
	}
	return strings.Join(parts, " ")
}

func animMixFilters(a, b []animFilterFn, t float64) ([]animFilterFn, bool) {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	out := make([]animFilterFn, n)
	ident := func(f animFilterFn) animFilterFn {
		if f.name == "drop-shadow" {
			z := f
			z.sh = animShadow{c: rgba{0, 0, 0, 0}}
			return z
		}
		return animFilterFn{name: f.name, v: animFilterIdentity[f.name]}
	}
	for i := 0; i < n; i++ {
		var x, y animFilterFn
		switch {
		case i < len(a) && i < len(b):
			x, y = a[i], b[i]
		case i < len(a):
			x = a[i]
			y = ident(x)
		default:
			y = b[i]
			x = ident(y)
		}
		if x.name != y.name {
			return nil, false
		}
		f := animFilterFn{name: x.name, v: lerp(x.v, y.v, t)}
		if x.name == "drop-shadow" {
			shs, _ := animMixShadows([]animShadow{x.sh}, []animShadow{y.sh}, t)
			f.sh = shs[0]
		}
		switch f.name {
		case "blur":
			f.v = math.Max(0, f.v)
		case "brightness", "contrast", "saturate":
			f.v = math.Max(0, f.v)
		case "grayscale", "invert", "sepia":
			f.v = math.Max(0, math.Min(1, f.v))
		case "opacity":
			f.v = math.Max(0, math.Min(1, f.v))
		}
		out[i] = f
	}
	return out, true
}

// ---- the entry points ----

// normalizeValue turns specified text for a property into the computed text
// the mixing functions read: lengths in px, colours as rgb(), keywords kept.
func normalizeValue(name, v string, c animCtx) string {
	v = trimSpace(v)
	if v == "" {
		return v
	}
	if isCustomName(name) {
		p, ok := c.custom[name]
		if !ok {
			return v
		}
		name = p
	}
	if strings.Contains(v, "gradient(") && (name == "background-image" || name == "mask-image" || name == "border-image-source" || name == "list-style-image") {
		return gradientText(v, c)
	}
	if strings.HasSuffix(name, "-position-x") || strings.HasSuffix(name, "-position-y") {
		if p, ok := posKeywords[asciiLower(v)]; ok {
			return p
		}
	}
	switch valKinds[name] {
	case vkNumber, vkInteger:
		if strings.Contains(v, "(") {
			// A calc() that comes out as a number.
			p := calcParser{s: v}
			if n, ok := p.parseTop(); ok && n.isNumber() {
				return fmtNum(n.eval(0))
			}
		}
	case vkColor:
		if asciiLower(v) == "currentcolor" {
			return "currentcolor"
		}
		if nonLegacyColor(v) {
			// Kept as written: it mixes in OKLab and serializes in its own
			// function (CSS Color 4 section 13).
			if _, ok := parseAnimColor(v, c.cur); ok {
				return v
			}
		}
		if col, ok := parseAnimColor(v, c.cur); ok {
			return col.String()
		}
	case vkLength, vkLengthPos:
		if name == "font-size" {
			if px, ok := fontSizeKeyword(v, c.u.fs); ok {
				return fmtNum(px) + "px"
			}
		}
		if name == "line-height" {
			if _, ok := parseNum(v); ok {
				return v
			}
		}
		if l, ok := parseLP(v, c.u); ok {
			return l.String()
		}
	case vkWeight:
		switch asciiLower(v) {
		case "normal":
			return "400"
		case "bold":
			return "700"
		}
	case vkShadow, vkTextShadow:
		if sh, ok := animParseShadows(v, c.cur, c.u, valKinds[name] == vkTextShadow); ok {
			return animShadowsText(sh, valKinds[name] == vkTextShadow)
		}
	case vkFilter:
		if f, ok := animParseFilter(v, c.cur, c.u); ok {
			return animFilterText(f)
		}
	case vkShape:
		// Browsers write a shape's lengths with units.
		t := v
		if sh, ok := parseShape(t, c.u); ok {
			return sh.String()
		}
	}
	return v
}

func parseNum(s string) (float64, bool) {
	s = trimSpace(s)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// mixValues interpolates two computed values of a property at t, where t may
// lie outside 0..1 for easing functions that overshoot. ok is false when the
// two cannot be mixed (the property then animates discretely).
func mixValues(name, a, b string, t float64, c animCtx) (string, bool) {
	a, b = trimSpace(a), trimSpace(b)
	if isCustomName(name) {
		p, ok := c.custom[name]
		if !ok {
			return "", false
		}
		name = p
	}
	switch valKinds[name] {
	case vkNumber, vkInteger, vkWeight:
		x, ok1 := parseNum(a)
		y, ok2 := parseNum(b)
		if !ok1 || !ok2 {
			return "", false
		}
		r := lerp(x, y, t)
		switch valKinds[name] {
		case vkInteger:
			r = math.Floor(r + 0.5)
		case vkWeight:
			r = math.Max(1, math.Min(1000, r))
		}
		if name == "opacity" || name == "fill-opacity" || name == "stroke-opacity" || name == "stop-opacity" || name == "flood-opacity" {
			r = math.Max(0, math.Min(1, r))
		}
		if name == "flex-grow" || name == "flex-shrink" || name == "font-size-adjust" {
			r = math.Max(0, r)
		}
		return fmtNum(r), true
	case vkPercent:
		x, ok1 := parsePercent(a)
		y, ok2 := parsePercent(b)
		if !ok1 || !ok2 {
			return "", false
		}
		return fmtNum(math.Max(0, lerp(x, y, t))) + "%", true
	case vkLength, vkLengthPos:
		if name == "line-height" {
			// A number and a length are different types: only like mixes.
			if x, ok := parseNum(a); ok {
				if y, ok := parseNum(b); ok {
					return fmtNum(lerp(x, y, t)), true
				}
				return "", false
			}
		}
		x, ok1 := parseLP(a, c.u)
		y, ok2 := parseLP(b, c.u)
		if !ok1 || !ok2 {
			return mixMathLengths(a, b, t, ok1, ok2)
		}
		if t == 1 {
			return y.String(), true
		}
		r := mixLP(x, y, t)
		if valKinds[name] == vkLengthPos {
			if r.pct == 0 {
				r.px = math.Max(0, r.px)
			} else if r.px < 0 && r.pct == 0 {
				r.px = 0
			}
		}
		return r.String(), true
	case vkColor:
		if nonLegacyColor(a) || nonLegacyColor(b) {
			if r, ok := mixOKLab(a, b, t, c.cur); ok {
				return r, true
			}
		}
		x, ok1 := parseAnimColor(a, c.cur)
		y, ok2 := parseAnimColor(b, c.cur)
		if !ok1 || !ok2 {
			return "", false
		}
		return mixColor(x, y, t).String(), true
	case vkPair:
		return mixPairs(name, a, b, t, c)
	case vkPosList:
		return mixPosList(name, a, b, t, c)
	case vkShadow, vkTextShadow:
		text := valKinds[name] == vkTextShadow
		x, ok1 := animParseShadows(a, c.cur, c.u, text)
		y, ok2 := animParseShadows(b, c.cur, c.u, text)
		if !ok1 || !ok2 {
			return "", false
		}
		r, ok := animMixShadows(x, y, t)
		if !ok {
			return "", false
		}
		return animShadowsText(r, text), true
	case vkFilter:
		x, ok1 := animParseFilter(a, c.cur, c.u)
		y, ok2 := animParseFilter(b, c.cur, c.u)
		if !ok1 || !ok2 {
			return "", false
		}
		r, ok := animMixFilters(x, y, t)
		if !ok {
			return "", false
		}
		return animFilterText(r), true
	case vkTransform:
		return mixTransforms(a, b, t, c)
	case vkOffsetRotate:
		return mixOffsetRotate(a, b, t)
	case vkTranslate, vkRotate, vkScale:
		return mixIndividual(valKinds[name], a, b, t, c)
	case vkAspect:
		x, ok1 := parseRatio2(a)
		y, ok2 := parseRatio2(b)
		if !ok1 || !ok2 {
			return "", false
		}
		r := gomath.Exp(lerp(gomath.Log(x), gomath.Log(y), t))
		return fmtNum(r) + " / 1", true
	case vkTracks:
		return mixTracks(a, b, t, c)
	case vkShape:
		return mixShape(a, b, t, c)
	case vkVisibility:
		if a == b {
			return a, true
		}
		if a != "visible" && b != "visible" {
			return "", false
		}
		// Visible for every t strictly inside the interval, and at the end
		// that is visible (CSS Transitions 1 section 2, visibility).
		if t > 0 && t < 1 {
			return "visible", true
		}
		if t <= 0 {
			return a, true
		}
		return b, true
	}
	return "", false
}

func parsePercent(s string) (float64, bool) {
	s = trimSpace(s)
	if p, ok := fontStretchKeywords[s]; ok {
		s = p
	}
	if !strings.HasSuffix(s, "%") {
		return 0, false
	}
	return parseNum(s[:len(s)-1])
}

func parseRatio2(s string) (float64, bool) {
	s = trimSpace(s)
	if strings.HasPrefix(asciiLower(s), "auto") {
		return 0, false
	}
	parts := strings.Split(s, "/")
	if len(parts) > 2 {
		return 0, false
	}
	w, ok := parseNum(parts[0])
	if !ok || w <= 0 {
		return 0, false
	}
	h := 1.0
	if len(parts) == 2 {
		if h, ok = parseNum(parts[1]); !ok || h <= 0 {
			return 0, false
		}
	}
	return w / h, true
}

// mixPairs mixes a one- or two-value length pair (a border radius).
func mixPairs(name, a, b string, t float64, c animCtx) (string, bool) {
	pa, ok1 := parsePair(a, c.u)
	pb, ok2 := parsePair(b, c.u)
	if !ok1 || !ok2 {
		return "", false
	}
	var r [2]lp
	for i := range r {
		if t == 1 {
			r[i] = pb[i]
		} else {
			r[i] = mixLP(pa[i], pb[i], t)
		}
		if r[i].pct == 0 && r[i].px < 0 {
			r[i].px = 0
		}
	}
	if r[0] == r[1] {
		return r[0].String(), true
	}
	return r[0].String() + " " + r[1].String(), true
}

func parsePair(s string, u unitCtx) ([2]lp, bool) {
	f := animSplit(s, ' ')
	if len(f) < 1 || len(f) > 2 {
		return [2]lp{}, false
	}
	a, ok := parseLP(f[0], u)
	if !ok {
		return [2]lp{}, false
	}
	b := a
	if len(f) == 2 {
		if b, ok = parseLP(f[1], u); !ok {
			return [2]lp{}, false
		}
	}
	return [2]lp{a, b}, true
}

var posKeywords = map[string]string{"left": "0%", "top": "0%", "center": "50%", "right": "100%", "bottom": "100%"}

// parsePosItem reads one position or size: one to three values that are
// lengths, percentages or the position keywords. A one-value size keeps its
// arity; a position fills the missing axis with 50%.
func parsePosItem(name, s string, u unitCtx) ([]lp, bool) {
	f := animSplit(s, ' ')
	if len(f) < 1 || len(f) > 3 {
		return nil, false
	}
	isSize := strings.HasSuffix(name, "size")
	if !isSize {
		pt := positionText(s, u)
		f = animSplit(pt, ' ')
		if len(f) < 2 || len(f) > 3 {
			return nil, false
		}
	}
	out := make([]lp, len(f))
	for i, x := range f {
		if p, ok := posKeywords[x]; ok && !isSize {
			x = p
		}
		v, ok := parseLP(x, u)
		if !ok {
			return nil, false
		}
		out[i] = v
	}
	if isSize && len(out) == 1 {
		return nil, false
	}
	return out, true
}

func mixPosList(name, a, b string, t float64, c animCtx) (string, bool) {
	la, lb := animSplit(a, ','), animSplit(b, ',')
	if len(la) == 0 || len(lb) == 0 || len(la) > 32 || len(lb) > 32 {
		return "", false
	}
	// Repeatable lists: the list lengths are repeated to their least common
	// multiple (CSS Values 4 section 2.3).
	n := lcm(len(la), len(lb))
	if n > 256 {
		return "", false
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		x, ok1 := parsePosItem(name, la[i%len(la)], c.u)
		y, ok2 := parsePosItem(name, lb[i%len(lb)], c.u)
		if !ok1 || !ok2 || len(x) != len(y) {
			return "", false
		}
		parts := make([]string, len(x))
		for j := range x {
			if t == 1 {
				parts[j] = y[j].String()
			} else {
				parts[j] = mixLP(x[j], y[j], t).String()
			}
		}
		out[i] = strings.Join(parts, " ")
	}
	return strings.Join(out, ", "), true
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func lcm(a, b int) int { return a / gcd(a, b) * b }

// mixTracks mixes two track lists of equal length made of lengths.
func mixTracks(a, b string, t float64, c animCtx) (string, bool) {
	fa, fb := animSplit(a, ' '), animSplit(b, ' ')
	if len(fa) != len(fb) || len(fa) == 0 || len(fa) > 1024 {
		return "", false
	}
	out := make([]string, len(fa))
	for i := range fa {
		x, ok1 := parseLP(fa[i], c.u)
		y, ok2 := parseLP(fb[i], c.u)
		if !ok1 || !ok2 {
			return "", false
		}
		out[i] = mixLP(x, y, t).String()
	}
	return strings.Join(out, " "), true
}

// mixShape mixes two basic shapes of one kind: inset(), circle(), ellipse()
// and polygon() with the same number of points.
func mixShape(a, b string, t float64, c animCtx) (string, bool) {
	if hasPrefix(asciiLower(a), "path(") && hasPrefix(asciiLower(b), "path(") {
		return mixPathShape(a, b, t)
	}
	sa, ok1 := parseShape(a, c.u)
	sb, ok2 := parseShape(b, c.u)
	if !ok1 || !ok2 || sa.name != sb.name || len(sa.v) != len(sb.v) || sa.rule != sb.rule {
		return "", false
	}
	r := shape{name: sa.name, rule: sa.rule, v: make([]lp, len(sa.v))}
	for i := range sa.v {
		r.v[i] = mixLP(sa.v[i], sb.v[i], t)
		if (sa.name == "circle" || sa.name == "ellipse") && i < sa.radii && r.v[i].pct == 0 && r.v[i].px < 0 {
			r.v[i].px = 0
		}
	}
	r.radii = sa.radii
	r.hasPos = sa.hasPos || sb.hasPos
	return r.String(), true
}

type shape struct {
	name  string
	rule  string
	radii int // how many leading values are radii (circle, ellipse)
	// hasPos is set when the position was written, even as the default
	// 50% 50%, which browsers then keep.
	hasPos bool
	v      []lp
}

func parseShape(s string, u unitCtx) (shape, bool) {
	s = trimSpace(s)
	open := strings.IndexByte(s, '(')
	if open < 0 || s[len(s)-1] != ')' {
		return shape{}, false
	}
	name, arg := asciiLower(s[:open]), trimSpace(s[open+1:len(s)-1])
	sh := shape{name: name}
	switch name {
	case "inset":
		// The edges, then optionally "round" and the corner radii, each a
		// one to four value box shorthand (CSS Shapes 1 section 4.3.2).
		edges, round := arg, ""
		if i := strings.Index(asciiLower(arg), "round"); i >= 0 {
			edges, round = trimSpace(arg[:i]), trimSpace(arg[i+5:])
			if round == "" || strings.Contains(round, "/") {
				return shape{}, false
			}
		}
		box := func(text string) ([4]lp, bool) {
			var e [4]lp
			f := animSplit(text, ' ')
			if len(f) < 1 || len(f) > 4 {
				return e, false
			}
			for i, x := range f {
				v, ok := parseLP(x, u)
				if !ok {
					return e, false
				}
				e[i] = v
			}
			switch len(f) {
			case 1:
				e[1], e[2], e[3] = e[0], e[0], e[0]
			case 2:
				e[2], e[3] = e[0], e[1]
			case 3:
				e[3] = e[1]
			}
			return e, true
		}
		e, ok := box(edges)
		if !ok {
			return shape{}, false
		}
		var rr [4]lp
		if round != "" {
			if rr, ok = box(round); !ok {
				return shape{}, false
			}
		}
		sh.v = append(e[:], rr[:]...)
	case "circle", "ellipse":
		want := 1
		if name == "ellipse" {
			want = 2
		}
		rad, pos := arg, "50% 50%"
		if i := strings.Index(asciiLower(arg), " at "); i >= 0 {
			rad, pos = arg[:i], arg[i+4:]
			sh.hasPos = true
		} else if strings.HasPrefix(asciiLower(arg), "at ") {
			rad, pos = "", arg[3:]
			sh.hasPos = true
		}
		rf := animSplit(rad, ' ')
		if len(rf) == 0 {
			return shape{}, false
		}
		if len(rf) != want {
			return shape{}, false
		}
		for _, x := range rf {
			v, ok := parseLP(x, u)
			if !ok {
				return shape{}, false
			}
			sh.v = append(sh.v, v)
		}
		sh.radii = want
		pf := animSplit(positionText(pos, u), ' ')
		if len(pf) != 2 {
			return shape{}, false
		}
		for _, x := range pf {
			v, ok := parseLP(x, u)
			if !ok {
				return shape{}, false
			}
			sh.v = append(sh.v, v)
		}
	case "polygon":
		items := animSplit(arg, ',')
		if len(items) > 0 {
			l := asciiLower(items[0])
			if l == "evenodd" || l == "nonzero" {
				sh.rule = l
				items = items[1:]
			}
		}
		if len(items) == 0 || len(items) > 1024 {
			return shape{}, false
		}
		for _, it := range items {
			f := animSplit(it, ' ')
			if len(f) != 2 {
				return shape{}, false
			}
			for _, x := range f {
				v, ok := parseLP(x, u)
				if !ok {
					return shape{}, false
				}
				sh.v = append(sh.v, v)
			}
		}
	default:
		return shape{}, false
	}
	return sh, true
}

// boxText writes four edge values in the shortest box form.
func boxText(v []lp) string {
	a, b, c, d := v[0].String(), v[1].String(), v[2].String(), v[3].String()
	switch {
	case a == b && b == c && c == d:
		return a
	case a == c && b == d:
		return a + " " + b
	case b == d:
		return a + " " + b + " " + c
	}
	return a + " " + b + " " + c + " " + d
}

func (s shape) String() string {
	switch s.name {
	case "inset":
		out := "inset(" + boxText(s.v[0:4])
		if s.v[4:8] != nil {
			zero := true
			for _, r := range s.v[4:8] {
				if r.px != 0 || r.pct != 0 {
					zero = false
				}
			}
			if !zero {
				out += " round " + boxText(s.v[4:8])
			}
		}
		return out + ")"
	case "circle", "ellipse":
		parts := make([]string, 0, 3)
		for i := 0; i < s.radii; i++ {
			parts = append(parts, s.v[i].String())
		}
		r := strings.Join(parts, " ")
		x, y := s.v[s.radii].String(), s.v[s.radii+1].String()
		if x == "50%" && y == "50%" && !s.hasPos {
			return s.name + "(" + r + ")"
		}
		return s.name + "(" + r + " at " + x + " " + y + ")"
	}
	pts := make([]string, 0, len(s.v)/2)
	for i := 0; i+1 < len(s.v); i += 2 {
		pts = append(pts, s.v[i].String()+" "+s.v[i+1].String())
	}
	out := "polygon("
	if s.rule != "" {
		out += s.rule + ", "
	}
	return out + strings.Join(pts, ", ") + ")"
}

// fontSizeKeyword resolves the absolute size keywords and smaller/larger
// against the parent's size (CSS Fonts 4 section 2.5).
func fontSizeKeyword(v string, parent float64) (float64, bool) {
	switch asciiLower(v) {
	case "xx-small":
		return 9, true
	case "x-small":
		return 10, true
	case "small":
		return 13, true
	case "medium":
		return 16, true
	case "large":
		return 18, true
	case "x-large":
		return 24, true
	case "xx-large":
		return 32, true
	case "xxx-large":
		return 48, true
	case "smaller":
		return parent / 1.2, true
	case "larger":
		return float64(parent * 1.2), true
	}
	return 0, false
}

// gradientText writes the colours of the gradients in an image value as rgb()
// and separates arguments with ", ", as browsers serialize them. Anything it
// does not understand is left as written.
func gradientText(v string, c animCtx) string {
	var b strings.Builder
	for i := 0; i < len(v); {
		j := strings.Index(v[i:], "gradient(")
		if j < 0 {
			b.WriteString(v[i:])
			break
		}
		j += i + len("gradient(")
		b.WriteString(v[i:j])
		depth, k := 1, j
		for k < len(v) && depth > 0 {
			switch v[k] {
			case '(':
				depth++
			case ')':
				depth--
			}
			k++
		}
		if depth != 0 {
			b.WriteString(v[j:])
			break
		}
		args := animSplit(v[j:k-1], ',')
		for n, a := range args {
			if n > 0 {
				b.WriteString(", ")
			}
			toks := animSplit(a, ' ')
			for m, t := range toks {
				if m > 0 {
					b.WriteByte(' ')
				}
				if col, ok := parseAnimColor(t, c.cur); ok && !strings.ContainsAny(t[:1], "0123456789.+-") {
					t = col.String()
				}
				b.WriteString(t)
			}
		}
		b.WriteByte(')')
		i = k
	}
	return b.String()
}

// nonLegacyColor reports whether text is a colour written in a function whose
// computed value is not rgb(): such colours interpolate in OKLab.
func nonLegacyColor(s string) bool {
	s = asciiLower(trimSpace(s))
	for _, p := range [...]string{"oklab(", "oklch(", "lab(", "lch(", "color(", "color-mix("} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// mixOKLab interpolates two colours in OKLab with premultiplied alpha (CSS
// Color 4 sections 12 and 13), a missing component taking the other colour's
// value, and writes the result as oklab().
func mixOKLab(a, b string, t float64, cur string) (string, bool) {
	conv := func(s string) (v [3]float64, miss [3]bool, al float64, ok bool) {
		s = trimSpace(s)
		if asciiLower(s) == "currentcolor" {
			s = cur
		}
		col, err := parseCSSColor(s)
		if err != nil || col.IsCurrentColor() {
			return
		}
		lab, err := col.Convert(css.OKLab)
		if err != nil {
			return
		}
		for i := range v {
			v[i], miss[i] = lab.Component(i)
		}
		al, _ = lab.Alpha()
		return v, miss, al, true
	}
	x, mx, ax, ok1 := conv(a)
	y, my, ay, ok2 := conv(b)
	if !ok1 || !ok2 {
		return "", false
	}
	for i := range x {
		if mx[i] && !my[i] {
			x[i] = y[i]
		} else if my[i] && !mx[i] {
			y[i] = x[i]
		}
	}
	al := lerp(ax, ay, t)
	var r [3]float64
	for i := range r {
		r[i] = lerp(x[i]*ax, y[i]*ay, t)
		if al > 0 {
			r[i] /= al
		}
	}
	out := "oklab(" + fmtNum(r[0]) + " " + fmtNum(r[1]) + " " + fmtNum(r[2])
	if al < 1 {
		out += " / " + fmtNum(math.Max(0, al))
	}
	return out + ")", true
}

// offsetRotateParts reads an offset-rotate value as its keyword ("auto" or
// "" for a plain angle) and its angle in degrees; reverse is auto 180deg
// (CSS Motion Path 1 section 2.5).
func offsetRotateParts(s string) (kw string, deg float64, ok bool) {
	for _, w := range animSplit(s, ' ') {
		switch w {
		case "auto":
			kw = "auto"
		case "reverse":
			kw, deg = "auto", deg+180
		default:
			r, isAng := parseAngle(w)
			if !isAng {
				return "", 0, false
			}
			deg += r * 180 / math.Pi
		}
	}
	return kw, deg, true
}

// mixOffsetRotate mixes two offset-rotate values as angles when both have the
// auto keyword or neither does, and not at all otherwise.
func mixOffsetRotate(a, b string, t float64) (string, bool) {
	ka, da, ok1 := offsetRotateParts(a)
	kb, db, ok2 := offsetRotateParts(b)
	if !ok1 || !ok2 || ka != kb {
		return "", false
	}
	r := fmtNum(lerp(da, db, t)) + "deg"
	if ka == "auto" {
		return "auto " + r, true
	}
	return r, true
}

// pathSeg is one command of path() data with its numbers.
type pathSeg struct {
	cmd byte
	v   []float64
}

// parsePathShape reads path([nonzero|evenodd,] "data") into its fill rule and
// commands, one segment per command with its arguments, so that a command
// repeated for several argument sets becomes several segments. ok is false
// for anything that is not that form.
func parsePathShape(s string) (rule string, segs []pathSeg, ok bool) {
	s = trimSpace(s)
	if !hasPrefix(asciiLower(s), "path(") || s[len(s)-1] != ')' {
		return "", nil, false
	}
	arg := trimSpace(s[5 : len(s)-1])
	if i := strings.IndexByte(arg, ','); i >= 0 && !strings.ContainsAny(arg[:i], `"'`) {
		rule = asciiLower(trimSpace(arg[:i]))
		if rule != "nonzero" && rule != "evenodd" {
			return "", nil, false
		}
		arg = trimSpace(arg[i+1:])
	}
	if len(arg) < 2 || (arg[0] != '"' && arg[0] != '\'') || arg[len(arg)-1] != arg[0] {
		return "", nil, false
	}
	d := arg[1 : len(arg)-1]
	arity := func(c byte) int {
		switch c | 0x20 {
		case 'm', 'l', 't':
			return 2
		case 'h', 'v':
			return 1
		case 'q', 's':
			return 4
		case 'c':
			return 6
		case 'a':
			return 7
		case 'z':
			return 0
		}
		return -1
	}
	var cmd byte
	var nums []float64
	flush := func() bool {
		n := arity(cmd)
		if cmd == 0 || n < 0 {
			return false
		}
		if n == 0 {
			if len(nums) != 0 {
				return false
			}
			segs = append(segs, pathSeg{cmd: cmd})
			return true
		}
		if len(nums) == 0 || len(nums)%n != 0 || len(segs)+len(nums)/n > 4096 {
			return false
		}
		for i := 0; i < len(nums); i += n {
			segs = append(segs, pathSeg{cmd, append([]float64(nil), nums[i:i+n]...)})
		}
		return true
	}
	for i := 0; i < len(d); {
		c := d[i]
		switch {
		case c == ' ' || c == ',' || c == '\t' || c == '\n':
			i++
		case c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z':
			if cmd != 0 && !flush() {
				return "", nil, false
			}
			cmd, nums = c, nums[:0]
			i++
		default:
			j := i
			if j < len(d) && (d[j] == '-' || d[j] == '+') {
				j++
			}
			for j < len(d) && (d[j] >= '0' && d[j] <= '9' || d[j] == '.') {
				j++
			}
			if j < len(d) && (d[j] == 'e' || d[j] == 'E') {
				j++
				if j < len(d) && (d[j] == '-' || d[j] == '+') {
					j++
				}
				for j < len(d) && d[j] >= '0' && d[j] <= '9' {
					j++
				}
			}
			f, err := strconv.ParseFloat(d[i:j], 64)
			if err != nil || j == i || math.IsInf(f, 0) {
				return "", nil, false
			}
			nums = append(nums, f)
			i = j
		}
	}
	if !flush() {
		return "", nil, false
	}
	return rule, segs, true
}

// mixPathShape interpolates two path() values at t. CSS Shapes 1 section 3.1
// (and Shapes 2 for path()): the paths mix when they have the same fill rule
// and the same commands in the same order, each number mixing on its own; the
// flags of an arc cannot mix and must agree.
func mixPathShape(a, b string, t float64) (string, bool) {
	ra, sa, ok1 := parsePathShape(a)
	rb, sb, ok2 := parsePathShape(b)
	if !ok1 || !ok2 || ra != rb || len(sa) != len(sb) {
		return "", false
	}
	var out strings.Builder
	for i := range sa {
		x, y := sa[i], sb[i]
		if x.cmd != y.cmd || len(x.v) != len(y.v) {
			return "", false
		}
		if i > 0 {
			out.WriteByte(' ')
		}
		out.WriteByte(x.cmd)
		for k := range x.v {
			v := x.v[k]
			if x.cmd|0x20 == 'a' && (k == 3 || k == 4) {
				if x.v[k] != y.v[k] {
					return "", false
				}
			} else {
				v = lerp(x.v[k], y.v[k], t)
			}
			if k > 0 {
				out.WriteByte(' ')
			}
			out.WriteString(fmtNum(v))
		}
	}
	rule := ""
	if ra != "" {
		rule = ra + ", "
	}
	return "path(" + rule + "'" + out.String() + "')", true
}
