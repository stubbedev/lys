package style

import (
	"math"
	"sort"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Registered custom properties (CSS Properties and Values API 1, @property).
// A registration gives a custom property a syntax its values must match, an
// initial value and whether it inherits. A value that does not match behaves
// as unset; the computed value is the value in canonical form (a length in
// px, a number without sign noise, a colour as rgb()).

// Registration is one @property rule.
type Registration struct {
	Name     string // "--name"
	Syntax   string // the syntax string, trimmed; "*" for any value
	Inherits bool
	// Initial is the computed initial value; HasInitial is false when the
	// rule has none (allowed for the universal syntax only).
	Initial    string
	HasInitial bool

	universal bool
	alts      []synAlt
}

type synAlt struct {
	kind string // a data type name ("length"), or "" for a keyword
	word string // the keyword, when kind is ""
	mult byte   // 0, '+' (space-separated list) or '#' (comma-separated list)
}

var synTypes = map[string]bool{
	"length": true, "number": true, "percentage": true, "length-percentage": true, "color": true, "image": true,
	"url": true, "integer": true, "angle": true, "time": true, "resolution": true, "transform-function": true,
	"custom-ident": true, "transform-list": true,
}

// parseSyntax reads a syntax string (API 1, section 5): "*", or alternatives
// separated by "|", each a <data-type> with an optional + or # or a keyword.
func parseSyntax(src string) (universal bool, alts []synAlt, ok bool) {
	src = strings.Trim(src, " \t\n\r\f")
	if src == "*" {
		return true, nil, true
	}
	if src == "" {
		return false, nil, false
	}
	for _, part := range strings.Split(src, "|") {
		part = strings.Trim(part, " \t\n\r\f")
		if part == "" {
			return false, nil, false
		}
		if part[0] == '<' {
			end := strings.IndexByte(part, '>')
			if end < 0 {
				return false, nil, false
			}
			name, rest := part[1:end], part[end+1:]
			if !synTypes[name] {
				return false, nil, false
			}
			a := synAlt{kind: name}
			switch rest {
			case "":
			case "+", "#":
				if name == "transform-list" {
					return false, nil, false
				}
				a.mult = rest[0]
			default:
				return false, nil, false
			}
			alts = append(alts, a)
			continue
		}
		if !validSyntaxIdent(part) {
			return false, nil, false
		}
		alts = append(alts, synAlt{word: part})
	}
	return false, alts, true
}

func validSyntaxIdent(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c >= 0x80 ||
			i > 0 && (c >= '0' && c <= '9' || c == '-') || i == 0 && c == '-' && len(s) > 1
		if !ok {
			return false
		}
	}
	return s != ""
}

// NewRegistration validates a @property rule's descriptors. It reports false
// when the rule is invalid and must be ignored: a name that is not a custom
// property, a syntax that does not parse, a missing or mismatching
// initial-value, or an initial value that depends on the element (relative
// units, var()).
func NewRegistration(name, syntax string, inherits bool, initial string, hasInitial bool) (*Registration, bool) {
	if len(name) < 3 || name[:2] != "--" {
		return nil, false
	}
	uni, alts, ok := parseSyntax(syntax)
	if !ok {
		return nil, false
	}
	r := &Registration{Name: name, Syntax: strings.Trim(syntax, " \t\n\r\f"), Inherits: inherits, universal: uni, alts: alts}
	initial = strings.TrimSpace(initial)
	if !hasInitial {
		if !uni {
			return nil, false
		}
		return r, true
	}
	if uni {
		r.Initial, r.HasInitial = initial, true
		return r, true
	}
	if hasSubstFnText(initial) || usesRelativeUnits(initial) {
		return nil, false
	}
	text, ok := r.compute(validationStyle(), initial)
	if !ok {
		return nil, false
	}
	r.Initial, r.HasInitial = text, true
	return r, true
}

func hasSubstFnText(s string) bool {
	t, err := css.Tokenize(s, nil)
	return err != nil || hasSubstFn(t, 0, len(t.Toks))
}

// usesRelativeUnits reports a length unit that needs the element (font-relative
// and container units); the initial value must be computationally independent.
func usesRelativeUnits(s string) bool {
	t, err := css.Tokenize(s, nil)
	if err != nil {
		return true
	}
	for i := range t.Toks {
		if t.Kind(i) != css.Dimension {
			continue
		}
		switch asciiLower(t.Unit(i)) {
		case "em", "ex", "ch", "cap", "ic", "lh", "rem", "rex", "rch", "rcap", "ric", "rlh",
			"cqw", "cqh", "cqi", "cqb", "cqmin", "cqmax":
			return true
		}
	}
	return false
}

// compute reads text against the syntax and returns its canonical form.
func (r *Registration) compute(s *Style, text string) (string, bool) {
	text = strings.TrimSpace(text)
	if r.universal {
		return text, true
	}
	v, ok := textValue(text)
	if !ok || v.empty() {
		return "", false
	}
	for _, a := range r.alts {
		if out, ok := a.match(s, v); ok {
			return out, true
		}
	}
	return "", false
}

func (a synAlt) match(s *Style, v value) (string, bool) {
	cs := components(v)
	if len(cs) == 0 {
		return "", false
	}
	if a.kind == "" {
		if len(cs) != 1 || v.t.Kind(cs[0][0]) != css.Ident || cs[0][1] != cs[0][0]+1 || v.t.Value(cs[0][0]) != a.word {
			return "", false
		}
		return a.word, true
	}
	if a.kind == "transform-list" {
		var parts []string
		for _, c := range cs {
			if !isTransformFn(v.t, c) {
				return "", false
			}
			parts = append(parts, serializeTokens(v.t, c[0], c[1]))
		}
		return strings.Join(parts, " "), true
	}
	switch a.mult {
	case 0:
		if len(cs) != 1 {
			return "", false
		}
		return a.one(s, v, cs[0])
	case '+':
		var parts []string
		for _, c := range cs {
			out, ok := a.one(s, v, c)
			if !ok {
				return "", false
			}
			parts = append(parts, out)
		}
		return strings.Join(parts, " "), true
	}
	// '#': one component between commas.
	var parts []string
	ok := true
	v.t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		piece := components(newValue(v.t, lo, hi))
		if len(piece) != 1 {
			ok = false
			return false
		}
		out, good := a.one(s, v, piece[0])
		if !good {
			ok = false
			return false
		}
		parts = append(parts, out)
		return true
	})
	if !ok || len(parts) == 0 || v.t.Kind(v.hi-1) == css.Comma {
		return "", false
	}
	return strings.Join(parts, ", "), true
}

func isTransformFn(t *css.Tokens, c [2]int) bool {
	if t.Kind(c[0]) != css.Function || t.Next(c[0]) != c[1] {
		return false
	}
	switch asciiLower(t.Value(c[0])) {
	case "matrix", "matrix3d", "translate", "translatex", "translatey", "translatez", "translate3d", "scale",
		"scalex", "scaley", "scalez", "scale3d", "rotate", "rotatex", "rotatey", "rotatez", "rotate3d",
		"skew", "skewx", "skewy", "perspective":
		return true
	}
	return false
}

// one checks a single component against the data type and returns its
// canonical text.
func (a synAlt) one(s *Style, v value, c [2]int) (string, bool) {
	pv := pieceValue(v, c[0], c[1])
	t := v.t
	k := t.Kind(c[0])
	if t.Next(c[0]) != c[1] {
		return "", false
	}
	switch a.kind {
	case "length", "length-percentage":
		if k == css.Ident {
			return "", false
		}
		h := handler{kind: hLength}
		if a.kind == "length" {
			h.flags = fNoPct
		}
		return s.lengthValue(pv, h)
	case "percentage":
		cc := pv.cursor()
		r, ok, _ := s.numeric(cc)
		if !ok || !cc.done() || !r.pctOnly() {
			return "", false
		}
		return lengthString(r), true
	case "number":
		cc := pv.cursor()
		r, ok, _ := s.numeric(cc)
		if !ok || !cc.done() || r.kind != dkNum || !r.plain() {
			return "", false
		}
		return fmtNum(r.v), true
	case "integer":
		if k != css.Number || !t.IsInteger(c[0]) {
			return "", false
		}
		return fmtNum(t.Number(c[0])), true
	case "color":
		cc := pv.cursor()
		col, ok := s.colorCtx().parseColor(cc)
		if !ok || !cc.done() {
			return "", false
		}
		return col.String(), true
	case "angle":
		// Computed angles are in degrees, times in seconds and resolutions
		// in dppx (CSS Values 4 §6).
		return convertedToken(t, c, k, map[string]float64{"deg": 1, "grad": 0.9, "rad": 180 / math.Pi, "turn": 360}, "deg")
	case "time":
		return convertedToken(t, c, k, map[string]float64{"s": 1, "ms": 0.001}, "s")
	case "resolution":
		return convertedToken(t, c, k, map[string]float64{"dppx": 1, "x": 1, "dpi": 1.0 / 96, "dpcm": 2.54 / 96}, "dppx")
	case "url":
		if k == css.URL || k == css.Function && asciiEq(t.Value(c[0]), "url") {
			return serializeTokens(t, c[0], c[1]), true
		}
	case "image":
		if k == css.URL || k == css.Function && isImageFn(t.Value(c[0])) {
			return serializeTokens(t, c[0], c[1]), true
		}
	case "transform-function":
		if isTransformFn(t, c) {
			return serializeTokens(t, c[0], c[1]), true
		}
	case "custom-ident":
		if k == css.Ident && isCustomIdent(pv) {
			return t.Value(c[0]), true
		}
	}
	return "", false
}

// convertedToken reads a dimension whose unit is one of the keys of factors and
// writes it in the canonical unit. Case of the unit does not matter.
func convertedToken(t *css.Tokens, c [2]int, k css.Kind, factors map[string]float64, canon string) (string, bool) {
	if k != css.Dimension {
		return "", false
	}
	u := asciiLower(t.Unit(c[0]))
	f, ok := factors[u]
	if !ok {
		return "", false
	}
	return fmtNum(finite(t.Number(c[0])*f)) + canon, true
}

// prep lists the registered names once: all of them in order, and those that
// do not inherit.
func (c *Context) prep() {
	c.prepOnce.Do(func() {
		for n := range c.Registered {
			c.names = append(c.names, n)
		}
		sort.Strings(c.names)
		for _, n := range c.names {
			if !c.Registered[n].Inherits {
				c.noInh = append(c.noInh, n)
			}
		}
	})
}

// inheritable is the parent's custom property values without the registered
// properties that do not inherit. It returns parent itself when there is
// nothing to drop.
func (c *Context) inheritable(parent map[string]string) map[string]string {
	c.prep()
	drop := false
	for _, n := range c.noInh {
		if _, ok := parent[n]; ok {
			drop = true
			break
		}
	}
	if !drop {
		return parent
	}
	out := make(map[string]string, len(parent))
	for k, v := range parent {
		out[k] = v
	}
	for _, n := range c.noInh {
		delete(out, n)
	}
	return out
}

// applyRegistrations adjusts a style's custom property values for the
// registrations: a value that does not match its syntax is unset; a property
// with no value gets its initial value; a property that does not inherit does
// not take its parent's value.
func (s *Style) applyRegistrations(vals, inherited map[string]string) {
	s.ctx.prep()
	for _, name := range s.ctx.names {
		r := s.ctx.Registered[name]
		_, declared := s.lastCustom[name]
		if v, ok := vals[name]; ok && declared {
			if out, ok := r.compute(s, v); ok {
				vals[name] = out
				continue
			}
			delete(vals, name) // invalid at computed-value time: unset
			s.markInvalid(name)
			if r.Inherits {
				if iv, ok := inherited[name]; ok {
					vals[name] = iv
					continue
				}
			}
		}
		if _, ok := vals[name]; ok {
			continue
		}
		if r.HasInitial {
			vals[name] = r.Initial
		}
	}
}

// markInvalid records that a registered custom property's declared value did
// not match its syntax.
func (s *Style) markInvalid(name string) {
	if s.badCustom == nil {
		s.badCustom = map[string]bool{}
	}
	s.badCustom[name] = true
}

// CustomInvalid reports whether the registered custom property's declared
// value did not match its syntax, so that it behaves as unset.
func (s *Style) CustomInvalid(name string) bool { return s.badCustom[name] }
