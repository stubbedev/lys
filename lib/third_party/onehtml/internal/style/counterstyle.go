package style

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// listStyleTypeValue computes list-style-type (CSS Lists 3 section 3.3):
//
//	none | <counter-style> | <string>
//
// where <counter-style> is a <counter-style-name> or symbols() (Counter
// Styles 3 section 6). A name is any identifier except the CSS-wide keywords,
// none and default.
func listStyleTypeValue(v value) (string, bool) {
	c := v.cursor()
	c.ws()
	switch c.kind() {
	case css.String:
		out := serializeTokens(v.t, c.i, c.i+1)
		c.i++
		return out, c.done()
	case css.Ident:
		id := c.t.Value(c.i)
		c.i++
		if !c.done() {
			return "", false
		}
		if l := asciiLower(id); l == "default" || isCSSWide(l) {
			return "", false
		}
		return css.SerializeIdent(id), true
	case css.Function:
		if !asciiEq(c.t.Value(c.i), "symbols") {
			return "", false
		}
		out, ok := symbolsFunction(c.t, c.i)
		c.i = c.t.Next(c.i)
		return out, ok && c.done()
	}
	return "", false
}

// symbolsFunction validates and normalizes symbols() at token i:
//
//	symbols( <symbols-type>? [ <string> | <image> ]+ )
//
// alphabetic and numeric need at least two symbols. A bare identifier among
// the symbols is invalid, and so is additive, which symbols() does not offer.
func symbolsFunction(t *css.Tokens, i int) (string, bool) {
	lo, hi := t.Inner(i)
	typ := ""
	var syms []string
	for j := lo; j < hi; j = t.Next(j) {
		switch k := t.Kind(j); {
		case k == css.Whitespace:
		case k == css.Ident && typ == "" && len(syms) == 0:
			typ = asciiLower(t.Value(j))
			if !identWord("cyclic numeric alphabetic symbolic fixed", typ) {
				return "", false
			}
		case k == css.String, k == css.URL, k == css.Function && isImageFn(t.Value(j)):
			syms = append(syms, serializeTokens(t, j, t.Next(j)))
		default:
			return "", false
		}
	}
	if len(syms) == 0 || (typ == "alphabetic" || typ == "numeric") && len(syms) < 2 {
		return "", false
	}
	out := "symbols("
	if typ != "" {
		out += typ + " "
	}
	return out + strings.Join(syms, " ") + ")", true
}
