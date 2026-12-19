package cond

import "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"

// Query is one comma-separated query of a media query list.
type Query struct {
	// Lo and Hi are the token range of the query, commas excluded.
	Lo, Hi int
	// Text is the CSSOM serialization of the query: "not all" when it is
	// not valid (Media Queries 4, section 3.1).
	Text string
	// Valid reports whether the query parses.
	Valid bool
	// Negated and Only report a leading "not" or "only" before a media type.
	Negated, Only bool
	// Type is the lower-case media type of a valid query that names one.
	Type string
}

// Queries splits the media query list in tokens [lo, hi) of t. Empty queries
// around commas are kept (each is "not all"); an empty list has none.
func Queries(t *css.Tokens, lo, hi int) []Query {
	if a, b := t.TrimWS(lo, hi); a >= b {
		return nil
	}
	var out []Query
	start := lo
	for i := lo; ; {
		if i >= hi || t.Kind(i) == css.Comma {
			out = append(out, describe(t, start, i))
			if i >= hi {
				break
			}
			i++
			start = i
			continue
		}
		i = t.Next(i)
	}
	return out
}

func describe(t *css.Tokens, lo, hi int) Query {
	q := Query{Lo: lo, Hi: hi}
	text, ok := serializeQuery(t, lo, hi)
	if !ok {
		q.Text = "not all"
		return q
	}
	q.Text, q.Valid = text, true
	i := t.SkipWS(lo, hi)
	if t.Kind(i) != css.Ident {
		return q
	}
	switch {
	case t.ValueEquals(i, "not"):
		if !nextIsIdent(t, i+1, hi) {
			return q // "not (condition)"
		}
		q.Negated = true
		i = t.SkipWS(i+1, hi)
	case t.ValueEquals(i, "only"):
		q.Only = true
		i = t.SkipWS(i+1, hi)
	}
	q.Type = css.ASCIILower(t.Value(i))
	return q
}

// QueryMatches evaluates the single media query in tokens [lo, hi) of t.
func QueryMatches(t *css.Tokens, lo, hi int, env *Env) bool {
	if env == nil {
		env = &Env{}
	}
	return queryMatches(t, lo, hi, env)
}

// SupportsValid reports whether the tokens [lo, hi) are a well-formed
// condition as SupportsImport reads it (a condition, or a bare declaration),
// whatever it evaluates to.
func SupportsValid(t *css.Tokens, lo, hi int, p *Probes) bool {
	a, b := t.TrimWS(lo, hi)
	if a >= b {
		return false
	}
	if bareDeclaration(t, a, b) {
		return true
	}
	s := &sp{t: t, i: a, hi: b, p: p}
	_, ok := s.condition()
	return ok && s.done()
}

func bareDeclaration(t *css.Tokens, a, b int) bool {
	if t.Kind(a) != css.Ident || t.ValueEquals(a, "not") {
		return false
	}
	j := t.SkipWS(a+1, b)
	return j < b && t.Kind(j) == css.Colon
}
