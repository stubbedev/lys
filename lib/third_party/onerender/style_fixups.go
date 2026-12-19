package onerender

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// fixCtx is what the resolved-value fixups know about the element.
type fixCtx struct {
	styles *onehtml.Styles
	n      onehtml.Node
	cs     *onehtml.ComputedStyle
	// used is set for a value a script would read, not one an animation
	// interpolates from (currentcolor stays a keyword there).
	used bool
}

// fixupResolved returns the resolved value of name given the cascade's value v.
func fixupResolved(name, v string, c fixCtx) string {
	if r, ok := fixupMore(name, v, c); ok {
		return r
	}
	return v
}

// validPageName reports whether v is auto or a custom identifier (CSS Page 3
// section 7.1: the page property takes <custom-ident> | auto).
func validPageName(v string) bool {
	if v == "" || v[0] == '"' || v[0] == '\'' || strings.ContainsAny(v, " \t(") {
		return false
	}
	return true
}

func isGridIdent(s string) bool {
	s = trimSpace(s)
	if s == "" || s == "auto" || strings.Contains(s, " ") {
		return false
	}
	c := s[0]
	if c == '-' && len(s) > 1 && (s[1] >= '0' && s[1] <= '9' || s[1] == '.') {
		return false
	}
	return c == '_' || c == '-' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// splitTopCommas splits on commas outside parentheses.
func splitTopCommas(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth <= 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}
