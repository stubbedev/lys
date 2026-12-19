package selector

import (
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// String serializes the list as CSSOM "serialize a group of selectors" defines
// for selectorText: items joined by ", ", combinators surrounded by spaces,
// attribute values quoted, identifiers escaped, a universal selector left out
// where other simple selectors follow it. An item of a forgiving list that did
// not parse keeps its source text.
func (l *List) String() string { return string(l.AppendTo(nil)) }

// AppendTo appends the serialization of the list to dst.
func (l *List) AppendTo(dst []byte) []byte {
	for i := range l.Items {
		if i > 0 {
			dst = append(dst, ',', ' ')
		}
		dst = l.Items[i].AppendTo(dst)
	}
	return dst
}

// String serializes the complex selector.
func (c *Complex) String() string { return string(c.AppendTo(nil)) }

// AppendTo appends the serialization of the complex selector to dst.
func (c *Complex) AppendTo(dst []byte) []byte {
	if c.Invalid {
		return append(dst, c.Raw...)
	}
	for i := range c.Compounds {
		cmp := &c.Compounds[i]
		switch cmp.Comb {
		case CombDescendant:
			if i > 0 {
				dst = append(dst, ' ')
			}
		case CombChild:
			dst = appendComb(dst, i, '>')
		case CombNextSibling:
			dst = appendComb(dst, i, '+')
		case CombSubsequentSibling:
			dst = appendComb(dst, i, '~')
		case CombColumn:
			dst = appendComb(dst, i, '|', '|')
		}
		dst = cmp.appendTo(dst)
	}
	return dst
}

// appendComb writes a combinator with a space after it, and one before it unless
// it leads a relative selector.
func appendComb(dst []byte, i int, ch ...byte) []byte {
	if i > 0 {
		dst = append(dst, ' ')
	}
	dst = append(dst, ch...)
	return append(dst, ' ')
}

func (c *Compound) appendTo(dst []byte) []byte {
	for i := range c.Simples {
		s := &c.Simples[i]
		// A universal selector adds nothing next to other simple selectors,
		// unless it names a namespace.
		if s.Kind == KindUniversal && len(c.Simples) > 1 && (s.NSKind == NSDefault || s.NSKind == NSAny) {
			continue
		}
		dst = s.appendTo(dst)
	}
	return dst
}

func appendNS(dst []byte, s *Simple) []byte {
	switch s.NSKind {
	case NSAny:
		dst = append(dst, '*', '|')
	case NSNone:
		dst = append(dst, '|')
	case NSNamed:
		dst = css.AppendIdent(dst, s.Prefix)
		dst = append(dst, '|')
	}
	return dst
}

// String serializes the simple selector.
func (s *Simple) String() string { return string(s.appendTo(nil)) }

func (s *Simple) appendTo(dst []byte) []byte {
	switch s.Kind {
	case KindUniversal:
		// The parser has already folded "*|*" into "*" when no default
		// namespace was declared.
		dst = appendNS(dst, s)
		return append(dst, '*')
	case KindType:
		dst = appendNS(dst, s)
		return css.AppendIdent(dst, s.Name)
	case KindID:
		dst = append(dst, '#')
		return css.AppendIdent(dst, s.Name)
	case KindClass:
		dst = append(dst, '.')
		return css.AppendIdent(dst, s.Name)
	case KindNesting:
		return append(dst, '&')
	case KindAttribute:
		dst = append(dst, '[')
		if s.NSKind == NSAny || s.NSKind == NSNamed {
			dst = appendNS(dst, s)
		}
		dst = css.AppendIdent(dst, s.Name)
		if s.AttrOp != AttrExists {
			dst = append(dst, [...]string{"", "=", "~=", "|=", "^=", "$=", "*="}[s.AttrOp]...)
			dst = css.AppendString(dst, s.Value)
			switch s.Case {
			case CaseInsensitive:
				dst = append(dst, " i"...)
			case CaseSensitive:
				dst = append(dst, " s"...)
			}
		}
		return append(dst, ']')
	case KindPseudoClass:
		dst = append(dst, ':')
		dst = append(dst, s.Name...)
		return s.appendArgs(dst, classInfo[s.Class].arg)
	case KindPseudoElement:
		dst = append(dst, ':', ':')
		dst = append(dst, s.Name...)
		return s.appendArgs(dst, elementInfo[s.Element].arg)
	}
	return dst
}

func (s *Simple) appendArgs(dst []byte, kind argKind) []byte {
	switch kind {
	case argNth, argNthPlain:
		dst = append(dst, '(')
		dst = append(dst, css.SerializeANB(s.A, s.B)...)
		if s.Sub != nil {
			dst = append(dst, " of "...)
			dst = s.Sub.AppendTo(dst)
		}
		return append(dst, ')')
	case argLang:
		dst = append(dst, '(')
		for i, a := range s.Args {
			if i > 0 {
				dst = append(dst, ',', ' ')
			}
			switch {
			case a.Quoted:
				dst = css.AppendString(dst, a.Value)
			case containsByte(a.Value, '*'):
				// A wildcard range is written as is when it reads back as the
				// same tokens, and as a string when it holds anything else.
				if plainRange(a.Value) {
					dst = append(dst, a.Value...)
				} else {
					dst = css.AppendString(dst, a.Value)
				}
			default:
				dst = css.AppendIdent(dst, a.Value)
			}
		}
		return append(dst, ')')
	case argInts:
		if len(s.Args) == 0 {
			return dst
		}
		dst = append(dst, '(')
		for i, a := range s.Args {
			if i > 0 {
				dst = append(dst, ',', ' ')
			}
			dst = strconv.AppendInt(dst, int64(a.Int), 10)
		}
		return append(dst, ')')
	case argDir, argIdent, argIdentOrStar, argOptIdent, argScrollButton:
		if len(s.Args) == 0 {
			return dst
		}
		dst = append(dst, '(')
		if s.Args[0].Value == "*" {
			dst = append(dst, '*')
		} else {
			dst = css.AppendIdent(dst, s.Args[0].Value)
		}
		return append(dst, ')')
	case argIdents:
		dst = append(dst, '(')
		for i, a := range s.Args {
			if i > 0 {
				dst = append(dst, ' ')
			}
			dst = css.AppendIdent(dst, a.Value)
		}
		return append(dst, ')')
	case argNone:
		return dst
	}
	if s.Sub == nil {
		return dst
	}
	dst = append(dst, '(')
	dst = s.Sub.AppendTo(dst)
	return append(dst, ')')
}

func containsByte(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return true
		}
	}
	return false
}

// plainRange reports whether a :lang() range is made only of letters, digits,
// hyphens and wildcards, which need no quoting or escaping.
func plainRange(v string) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '*') {
			return false
		}
	}
	return true
}
