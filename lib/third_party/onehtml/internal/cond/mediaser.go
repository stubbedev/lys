package cond

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// foldableResolution reports whether the math function at i holds only
// numbers, resolution dimensions, operators and nested math functions, so
// that it can be folded without knowing a font size or a viewport.
func foldableResolution(t *css.Tokens, i int) bool {
	switch css.ASCIILower(t.Value(i)) {
	case "calc", "min", "max", "clamp", "round", "mod", "rem", "abs", "sign":
	default:
		return false
	}
	lo, hi := t.Inner(i)
	for j := lo; j < hi; j++ {
		switch t.Kind(j) {
		case css.Number, css.Whitespace, css.Comma, css.LParen, css.RParen, css.Function:
		case css.Delim:
		case css.Dimension:
			switch css.ASCIILower(t.Unit(j)) {
			case "x", "dppx", "dpi", "dpcm":
			default:
				return false
			}
		case css.Ident:
		default:
			return false
		}
	}
	return true
}

// SerializeMediaList returns the media query list in tokens [lo, hi) of t as
// CSSOM serializes it (CSSOM "serialize a media query list", with the Media
// Queries 5 grammar): queries joined by ", ", keywords and feature names in
// lower case, one space around ":" and the range operators, and "not all" for
// a query that does not parse. An empty list is the empty string.
func SerializeMediaList(t *css.Tokens, lo, hi int) string {
	if a, b := t.TrimWS(lo, hi); a >= b {
		return ""
	}
	var sb strings.Builder
	// A media query list keeps the empty queries around commas (each is
	// "not all"), unlike a plain comma-separated list of component values.
	start := lo
	for i := lo; ; {
		if i >= hi || t.Kind(i) == css.Comma {
			if start > lo {
				sb.WriteString(", ")
			}
			if q, ok := serializeQuery(t, start, i); ok {
				sb.WriteString(q)
			} else {
				sb.WriteString("not all")
			}
			if i >= hi {
				break
			}
			i++
			start = i
			continue
		}
		i = t.Next(i)
	}
	return sb.String()
}

// serializer parses one media query into its canonical text.
type serializer struct {
	t     *css.Tokens
	i, hi int
	depth int
}

func (s *serializer) skip() { s.i = s.t.SkipWS(s.i, s.hi) }

func (s *serializer) done() bool { s.skip(); return s.i >= s.hi }

func (s *serializer) isIdent(w string) bool {
	return s.i < s.hi && s.t.Kind(s.i) == css.Ident && s.t.ValueEquals(s.i, w)
}

func serializeQuery(t *css.Tokens, lo, hi int) (string, bool) {
	s := &serializer{t: t, i: lo, hi: hi}
	s.skip()
	if s.i >= s.hi {
		return "", false
	}
	if t.Kind(s.i) == css.Ident && !s.isIdent("not") || s.isIdent("not") && nextIsIdent(t, s.i+1, hi) {
		prefix := ""
		switch {
		case s.isIdent("not"):
			prefix = "not "
			s.i++
		case s.isIdent("only"):
			prefix = "only "
			s.i++
		}
		s.skip()
		if s.i >= s.hi || t.Kind(s.i) != css.Ident {
			return "", false
		}
		typ := css.ASCIILower(t.Value(s.i))
		switch typ {
		case "and", "or", "not", "only", "layer":
			return "", false
		}
		s.i++
		out := prefix + typ
		if !s.done() {
			if !s.isIdent("and") {
				return "", false
			}
			s.i++
			c, ok := s.condition(false)
			if !ok || !s.done() {
				return "", false
			}
			out += " and " + c
		}
		return out, true
	}
	c, ok := s.condition(true)
	if !ok || !s.done() {
		return "", false
	}
	return c, true
}

func nextIsIdent(t *css.Tokens, i, hi int) bool {
	j := t.SkipWS(i, hi)
	return j < hi && t.Kind(j) == css.Ident
}

// condition parses <media-condition> (or without "or" when orOK is false).
func (s *serializer) condition(orOK bool) (string, bool) {
	s.skip()
	if s.isIdent("not") {
		s.i++
		c, ok := s.inParens()
		return "not " + c, ok
	}
	first, ok := s.inParens()
	if !ok {
		return "", false
	}
	var out strings.Builder // a long chain must not be rebuilt on every term
	out.WriteString(first)
	op := ""
	for {
		s.skip()
		var w string
		switch {
		case s.isIdent("and"):
			w = "and"
		case orOK && s.isIdent("or"):
			w = "or"
		default:
			return out.String(), true
		}
		if op != "" && op != w {
			return "", false
		}
		op = w
		s.i++
		n, ok := s.inParens()
		if !ok {
			return "", false
		}
		out.WriteString(" " + w + " " + n)
	}
}

func (s *serializer) inParens() (string, bool) {
	s.skip()
	if s.i >= s.hi {
		return "", false
	}
	t := s.t
	switch t.Kind(s.i) {
	case css.LParen:
		lo, hi := t.Inner(s.i)
		s.i = t.Next(s.i)
		return s.parenContent(lo, hi), true
	case css.Function:
		i := s.i
		s.i = t.Next(i)
		return t.SerializeTokens(i, s.i), true
	}
	return "", false
}

// parenContent serializes what is inside one pair of parentheses: a nested
// condition, a feature, or general-enclosed text kept as written.
func (s *serializer) parenContent(lo, hi int) string {
	t := s.t
	a, b := t.TrimWS(lo, hi)
	if a >= b {
		return "()"
	}
	if k := t.Kind(a); s.depth < maxDepth && (k == css.LParen || k == css.Function || k == css.Ident && t.ValueEquals(a, "not")) {
		sub := &serializer{t: t, i: a, hi: b, depth: s.depth + 1}
		if c, ok := sub.condition(true); ok && sub.done() {
			return "(" + c + ")"
		}
		return "(" + enclosed(t, a, b) + ")"
	}
	if f, ok := serializeFeature(t, a, b); ok {
		return "(" + f + ")"
	}
	return "(" + enclosed(t, a, b) + ")"
}

// enclosed serializes general-enclosed content with one space where the
// source had white space.
func enclosed(t *css.Tokens, a, b int) string { return t.SerializeTokens(a, b) }

// serializeFeature handles <mf-boolean>, <mf-plain> and <mf-range> in tokens
// [a, b), already trimmed.
func serializeFeature(t *css.Tokens, a, b int) (string, bool) {
	if t.Kind(a) == css.Ident && b == a+1 {
		return css.ASCIILower(t.Value(a)), true
	}
	hasCmp := false
	for i := a; i < b; i = t.Next(i) {
		if t.IsDelim(i, '<') || t.IsDelim(i, '>') || t.IsDelim(i, '=') {
			hasCmp = true
			break
		}
	}
	if !hasCmp {
		if t.Kind(a) != css.Ident {
			return "", false
		}
		j := t.SkipWS(a+1, b)
		if j >= b || t.Kind(j) != css.Colon {
			return "", false
		}
		v, ok := featureValue(t, j+1, b)
		if !ok {
			return "", false
		}
		return css.ASCIILower(t.Value(a)) + ": " + v, true
	}
	// Range: parts separated by one or two comparison operators.
	var parts []string
	var ops []string
	start := a
	for i := a; i < b; {
		if t.IsDelim(i, '<') || t.IsDelim(i, '>') || t.IsDelim(i, '=') {
			op := string(t.DelimRune(i))
			j := i + 1
			if op != "=" && j < b && t.IsDelim(j, '=') {
				op += "="
				j++
			}
			p, ok := featureValue(t, start, i)
			if !ok {
				return "", false
			}
			parts = append(parts, p)
			ops = append(ops, op)
			start = j
			i = j
			if len(ops) > 2 {
				return "", false
			}
			continue
		}
		i = t.Next(i)
	}
	p, ok := featureValue(t, start, b)
	if !ok {
		return "", false
	}
	parts = append(parts, p)
	var sb strings.Builder
	for k, p := range parts {
		sb.WriteString(p)
		if k < len(ops) {
			sb.WriteString(" " + ops[k] + " ")
		}
	}
	return sb.String(), true
}

// featureValue serializes a feature name or value in [lo, hi): a lone
// identifier in lower case, a ratio with spaces around the slash, anything
// else token by token.
func featureValue(t *css.Tokens, lo, hi int) (string, bool) {
	lo, hi = t.TrimWS(lo, hi)
	if lo >= hi {
		return "", false
	}
	if hi == lo+1 && t.Kind(lo) == css.Ident {
		return css.ASCIILower(t.Value(lo)), true
	}
	var sb strings.Builder
	for i := lo; i < hi; i = t.Next(i) {
		switch {
		case t.Kind(i) == css.Whitespace:
			continue
		case t.Kind(i) == css.Function && foldableResolution(t, i):
			// A calculation of resolutions serializes as its simplified value
			// (Values 4 section 10.12), in the canonical unit dppx.
			if q := style.ParseQuantity(t.SerializeTokens(i, t.Next(i)), style.QuantityOptions{Allow: []string{"resolution", "number"}}); q.Valid {
				if sb.Len() > 0 && !strings.HasSuffix(sb.String(), " / ") {
					sb.WriteByte(' ')
				}
				sb.WriteString(q.CSS)
				continue
			}
		case t.IsDelim(i, '/'):
			sb.WriteString(" / ")
			continue
		}
		if sb.Len() > 0 && !strings.HasSuffix(sb.String(), " / ") {
			sb.WriteByte(' ')
		}
		sb.WriteString(t.SerializeTokens(i, t.Next(i)))
	}
	return sb.String(), true
}
