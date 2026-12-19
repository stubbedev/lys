package style

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// attr() (CSS Values 5, "Attribute References"): the value of an attribute of
// the element, substituted at computed-value time like var().

// AttrFunc looks up an attribute of the element being styled. It reports
// false when the element has no such attribute. The name is as written in the
// style sheet; the lookup applies the host language's case rules.
type AttrFunc func(name string) (value string, ok bool)

// UsesAttr reports whether any declaration holds an attr() function, so the
// element's attributes can change the style computed from them.
func UsesAttr(decls []*Declaration) bool {
	for _, d := range decls {
		if d.usesAttr {
			return true
		}
	}
	return false
}

// AttrNames returns the attribute names the declaration's attr() functions
// read, lower-cased, and whether some name is only known per element (it is
// built with var() or another substitution) so the list is incomplete.
func (d *Declaration) AttrNames() (names []string, dynamic bool) {
	return d.attrNames, d.attrDyn
}

// scanAttr records the attr() functions in the range: the attribute names
// they read when those are plain identifiers, else dynamic.
func (d *Declaration) scanAttr(t *css.Tokens, lo, hi int) {
	for i := lo; i < hi; i++ {
		if t.Kind(i) != css.Function || !asciiEq(t.Value(i), "attr") {
			continue
		}
		d.usesAttr = true
		ilo, ihi := t.Inner(i)
		end := ilo
		for end < ihi && t.Kind(end) != css.Comma {
			end = t.Next(end)
		}
		name, _, ok := parseAttrArg(t, ilo, end)
		if !ok || hasSubstFn(t, ilo, end) {
			d.attrDyn = true
			continue
		}
		name = asciiLower(name)
		dup := false
		for _, n := range d.attrNames {
			dup = dup || n == name
		}
		if !dup {
			d.attrNames = append(d.attrNames, name)
		}
	}
}

// attrKind is how attr() reads the attribute value.
type attrKind uint8

const (
	attrString attrKind = iota // raw-string, or no type
	attrNumber
	attrUnit
	attrType
)

type attrType1 struct {
	kind    attrKind
	unit    string // for attrUnit: the unit as written; "%" for a percentage
	syntax  string // for attrType: the contents of type()
	omitted bool
}

// parseAttrArg reads "<attr-name> <attr-type>?" from tokens [lo, hi). A name
// with a namespace prefix reads no attribute here (the documents handled have
// no namespaced attributes), so it parses with ns set.
func parseAttrArg(t *css.Tokens, lo, hi int) (name string, typ attrType1, ok bool) {
	i := t.SkipWS(lo, hi)
	typ.omitted = true
	if i >= hi {
		return "", typ, false
	}
	ns := false
	switch {
	case t.IsDelim(i, '|'):
		i++
		if i >= hi || t.Kind(i) != css.Ident {
			return "", typ, false
		}
		name = t.Value(i)
		i++
	case t.Kind(i) == css.Ident:
		name = t.Value(i)
		i++
		if i < hi && t.IsDelim(i, '|') {
			ns = true
			i++
			if i >= hi || t.Kind(i) != css.Ident {
				return "", typ, false
			}
			name = t.Value(i)
			i++
		}
	default:
		return "", typ, false
	}
	if ns {
		name = "|" + name // never matches an attribute: the prefix names no namespace
	}
	i = t.SkipWS(i, hi)
	if i >= hi {
		return name, typ, true
	}
	typ.omitted = false
	switch {
	case t.Kind(i) == css.Ident:
		switch w := asciiLower(t.Value(i)); w {
		case "raw-string":
			typ.kind = attrString
		case "number":
			typ.kind = attrNumber
		default:
			typ.kind, typ.unit = attrUnit, t.Value(i)
		}
		i++
	case t.IsDelim(i, '%'):
		typ.kind, typ.unit = attrUnit, "%"
		i++
	case t.Kind(i) == css.Function && asciiEq(t.Value(i), "type"):
		ilo, ihi := t.Inner(i)
		typ.kind, typ.syntax = attrType, strings.TrimSpace(t.Text(ilo, ihi))
		i = t.Next(i)
	default:
		return "", typ, false
	}
	if t.SkipWS(i, hi) < hi {
		return "", typ, false
	}
	return name, typ, true
}

// attrSubstitute evaluates the attr() function at tk[i]: the tokens of its
// value, or ok false when the first argument fails to parse, the attribute is
// missing or its value does not fit the type (the caller then uses the
// fallback). omitted tells that the type was omitted, whose fallback is an
// empty string.
func (env *substEnv) attrSubstitute(tk *css.Tokens, i int) (text string, ok, omitted bool) {
	ilo, ihi := tk.Inner(i)
	end := ilo
	for end < ihi && tk.Kind(end) != css.Comma {
		end = tk.Next(end)
	}
	// Substitute var() and friends in the first argument, then parse it.
	first := tk
	flo, fhi := ilo, end
	if hasSubstFn(tk, ilo, end) {
		if env.depth >= maxSubstDepth {
			return "", false, false
		}
		e := *env
		e.depth++
		s, good := substitute(tk, ilo, end, &e)
		if !good {
			return "", false, false
		}
		tt, err := css.Tokenize(s, nil)
		if err != nil {
			return "", false, false
		}
		first, flo, fhi = tt, 0, len(tt.Toks)
	}
	name, typ, good := parseAttrArg(first, flo, fhi)
	if !good {
		return "", false, false
	}
	if env.st == nil || env.st.el == nil || env.st.el.Attrs == nil {
		return "", false, typ.omitted
	}
	val, found := env.st.el.Attrs(name)
	if !found || name[0] == '|' {
		return "", false, typ.omitted
	}
	switch typ.kind {
	case attrString:
		return css.SerializeString(val), true, typ.omitted
	case attrNumber, attrUnit:
		if asciiEq(typ.unit, "url") {
			// attr(<name> url) (GCPM 3) is a <url> and only where one is
			// expected: the first argument of target-counter() and kin.
			if !env.url {
				return "", false, false
			}
			return "url(" + css.SerializeString(val) + ")", true, false
		}
		n, good := attrNumberText(val)
		if !good {
			return "", false, false
		}
		if typ.kind == attrNumber {
			return n, true, false
		}
		if typ.unit != "%" && !knownUnit(typ.unit) {
			return "", false, false
		}
		return n + typ.unit, true, false
	}
	out, good := env.attrTyped(val, typ.syntax)
	return out, good, false
}

// attrNumberText reads the attribute value as one number token, after
// stripping leading and trailing whitespace.
func attrNumberText(v string) (string, bool) {
	v = strings.Trim(v, " \t\n\r\f")
	if v == "" {
		return "", false
	}
	t, err := css.Tokenize(v, nil)
	if err != nil || len(t.Toks) != 1 || t.Kind(0) != css.Number {
		return "", false
	}
	return t.Raw(0), true
}

// knownUnit reports whether u names a CSS dimension unit.
func knownUnit(u string) bool {
	u = asciiLower(u)
	if _, ok := unitTable[u]; ok {
		return true
	}
	if _, _, ok := (&lenCtx{cq: true}).unit(u); ok {
		return true
	}
	return false
}

// attrTyped parses the attribute value against type(<syntax>) and returns the
// text to substitute.
func (env *substEnv) attrTyped(val, syntax string) (string, bool) {
	syntax = strings.TrimSpace(syntax)
	val = strings.Trim(val, " \t\n\r\f")
	t, err := css.Tokenize(val, nil)
	if err != nil {
		return "", false
	}
	if hasSubstFn(t, 0, len(t.Toks)) || !validTopLevel(t, 0, len(t.Toks)) {
		return "", false
	}
	switch {
	case syntax == "*":
		return val, val != ""
	case syntax == "<string>":
		// A quoted string, taken as one value.
		if len(t.Toks) == 1 && t.Kind(0) == css.String {
			return css.SerializeString(t.Value(0)), true
		}
		return "", false
	case strings.Contains(syntax, "<url>"):
		return "", false // attr() values are not allowed in URLs
	}
	uni, alts, ok := parseSyntax(syntax)
	if !ok || uni {
		return "", false
	}
	reg := &Registration{Syntax: syntax, alts: alts}
	return reg.compute(env.st, val)
}
