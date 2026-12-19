package style

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// cssWide is a CSS-wide keyword (CSS Cascade 5 §7).
type cssWide uint8

const (
	wideNone cssWide = iota
	wideInitial
	wideInherit
	wideUnset
	wideRevert
	wideRevertLayer
)

func wideFromIdent(s string) cssWide {
	switch asciiLower(s) {
	case "initial":
		return wideInitial
	case "inherit":
		return wideInherit
	case "unset":
		return wideUnset
	case "revert":
		return wideRevert
	case "revert-layer":
		return wideRevertLayer
	}
	return wideNone
}

// value is a token range with its CSS-wide keyword, if the whole value is one.
type value struct {
	t      *css.Tokens
	lo, hi int
	kw     cssWide
}

func newValue(t *css.Tokens, lo, hi int) value {
	lo, hi = t.TrimWS(lo, hi)
	v := value{t: t, lo: lo, hi: hi}
	if hi == lo+1 && t.Kind(lo) == css.Ident {
		v.kw = wideFromIdent(t.Value(lo))
	}
	return v
}

// textValue tokenizes text as a value. Used for synthesized values (initial
// values, substitution results, shorthand pieces).
func textValue(s string) (value, bool) {
	t, err := css.Tokenize(s, nil)
	if err != nil {
		return value{}, false
	}
	return newValue(t, 0, len(t.Toks)), true
}

func (v value) cursor() *cur { return &cur{t: v.t, i: v.lo, hi: v.hi} }

func (v value) text() string { return v.t.Text(v.lo, v.hi) }

func (v value) empty() bool { return v.hi <= v.lo }

// serializeTokens writes a token range the way untyped values are reported:
// whitespace runs collapsed to one space, commas followed by one space,
// strings in double quotes, url() with a quoted argument, comments dropped
// (inserting an empty comment only where two tokens would otherwise fuse).
// It is linear in the range.
func serializeTokens(t *css.Tokens, lo, hi int) string {
	var b strings.Builder
	lo, hi = t.TrimWS(lo, hi)
	prevEnd := int32(-1)
	space := false // a space is owed before the next token
	for i := lo; i < hi; i++ {
		tok := &t.Toks[i]
		switch tok.Kind {
		case css.Whitespace:
			space = b.Len() > 0
			prevEnd = tok.End
			continue
		case css.Comma:
			b.WriteString(", ")
			space = false
			for i+1 < hi && t.Kind(i+1) == css.Whitespace {
				i++
			}
			prevEnd = tok.End
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		} else if prevEnd >= 0 && tok.Start > prevEnd && b.Len() > 0 && !strings.HasSuffix(b.String(), " ") {
			b.WriteString("/**/") // a comment sat between two tokens: keep them apart
		}
		switch tok.Kind {
		case css.String:
			b.WriteString(css.SerializeString(t.Value(i)))
		case css.URL:
			b.WriteString("url(" + css.SerializeString(t.Value(i)) + ")")
		default:
			b.WriteString(t.Raw(i))
		}
		prevEnd = tok.End
	}
	return strings.TrimRight(b.String(), " ")
}
