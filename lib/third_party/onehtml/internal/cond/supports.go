package cond

import "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"

// Probes answers the questions an @supports condition asks of the engine.
type Probes struct {
	// Declaration reports whether the property accepts the value in tokens
	// [lo, hi) of t (the value has no leading or trailing whitespace and no
	// !important).
	Declaration func(name string, t *css.Tokens, lo, hi int) bool
	// Selector reports whether the tokens [lo, hi) are a supported selector.
	Selector func(t *css.Tokens, lo, hi int) bool
}

// Supports evaluates the @supports condition in tokens [lo, hi) of t.
func Supports(t *css.Tokens, lo, hi int, p *Probes) bool {
	sp := &sp{t: t, i: lo, hi: hi, p: p}
	v, ok := sp.condition()
	return ok && sp.done() && v == triTrue
}

// SupportsImport evaluates the argument of supports() in an @import rule:
// either a condition or a bare declaration.
func SupportsImport(t *css.Tokens, lo, hi int, p *Probes) bool {
	a, b := t.TrimWS(lo, hi)
	if a >= b {
		return false
	}
	if bareDeclaration(t, a, b) {
		return declProbe(t, a, b, p) == triTrue
	}
	return Supports(t, a, b, p)
}

type sp struct {
	t     *css.Tokens
	i, hi int
	p     *Probes
	depth int
}

func (s *sp) skip() { s.i = s.t.SkipWS(s.i, s.hi) }

func (s *sp) done() bool { s.skip(); return s.i >= s.hi }

func (s *sp) isIdent(w string) bool {
	return s.i < s.hi && s.t.Kind(s.i) == css.Ident && s.t.ValueEquals(s.i, w)
}

func (s *sp) condition() (tri, bool) {
	s.skip()
	if s.isIdent("not") {
		s.i++
		v, ok := s.inParens()
		return triNot(v), ok
	}
	v, ok := s.inParens()
	if !ok {
		return triFalse, false
	}
	op := ""
	for {
		s.skip()
		var w string
		switch {
		case s.isIdent("and"):
			w = "and"
		case s.isIdent("or"):
			w = "or"
		default:
			return v, true
		}
		if op != "" && op != w {
			return triFalse, false
		}
		op = w
		s.i++
		n, ok := s.inParens()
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

func (s *sp) inParens() (tri, bool) {
	s.skip()
	if s.i >= s.hi {
		return triFalse, false
	}
	switch s.t.Kind(s.i) {
	case css.LParen:
		lo, hi := s.t.Inner(s.i)
		s.i = s.t.Next(s.i)
		if s.depth >= maxDepth {
			return triFalse, true
		}
		a, b := s.t.TrimWS(lo, hi)
		if a >= b {
			return triFalse, true
		}
		k := s.t.Kind(a)
		if k == css.LParen || k == css.Function || (k == css.Ident && s.t.ValueEquals(a, "not")) {
			sub := &sp{t: s.t, i: a, hi: b, p: s.p, depth: s.depth + 1}
			v, ok := sub.condition()
			if ok && sub.done() {
				return v, true
			}
			return triFalse, true // general-enclosed
		}
		return declProbe(s.t, a, b, s.p), true
	case css.Function:
		lo, hi := s.t.Inner(s.i)
		name := css.ASCIILower(s.t.Value(s.i))
		s.i = s.t.Next(s.i)
		switch name {
		case "selector":
			a, b := s.t.TrimWS(lo, hi)
			return boolTri(a < b && s.p != nil && s.p.Selector != nil && s.p.Selector(s.t, a, b)), true
		case "font-tech":
			return boolTri(fontKeyword(s.t, lo, hi, supportedFontTech)), true
		case "font-format":
			return boolTri(fontKeyword(s.t, lo, hi, supportedFontFormat)), true
		}
		return triFalse, true
	}
	return triFalse, false
}

// declProbe checks "name : value [!important]".
func declProbe(t *css.Tokens, lo, hi int, p *Probes) tri {
	if t.Kind(lo) != css.Ident {
		return triFalse
	}
	j := t.SkipWS(lo+1, hi)
	if j >= hi || t.Kind(j) != css.Colon {
		return triFalse
	}
	a, b := t.TrimWS(j+1, hi)
	// Drop a trailing !important.
	for k := a; k < b; k = t.Next(k) {
		if t.IsDelim(k, '!') {
			if m := t.SkipWS(k+1, b); m < b && t.Kind(m) == css.Ident && t.ValueEquals(m, "important") && t.SkipWS(m+1, b) >= b {
				_, b = t.TrimWS(a, k)
			}
			break
		}
	}
	if p == nil || p.Declaration == nil {
		return triFalse
	}
	return boolTri(p.Declaration(t.Value(lo), t, a, b))
}

// The font technologies and formats the engine reports as supported by
// font-tech() and font-format() (CSS Fonts 4, 4.3.1). The list is fixed so
// results are deterministic: the formats a modern browser loads, with the
// colour-font and variation technologies it renders.
var (
	supportedFontTech = []string{
		"features-opentype", "variations", "palettes",
		"color-colrv0", "color-colrv1", "color-svg", "color-sbix", "color-cbdt",
	}
	supportedFontFormat = []string{
		"woff2", "woff", "truetype", "opentype", "collection",
		"woff2-variations", "woff-variations", "truetype-variations", "opentype-variations",
	}
)

// fontKeyword reports whether tokens [lo, hi) are exactly one identifier
// that is in list (compared ASCII case-insensitively).
// font-format() also takes a string in older drafts; only keywords count.
func fontKeyword(t *css.Tokens, lo, hi int, list []string) bool {
	a, b := t.TrimWS(lo, hi)
	if b != a+1 || t.Kind(a) != css.Ident {
		return false
	}
	name := css.ASCIILower(t.Value(a))
	for _, x := range list {
		if x == name {
			return true
		}
	}
	return false
}
