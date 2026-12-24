package header

import "strings"

// FirstToken is the token a structured header value starts with, less the
// comments around it.
func FirstToken(v string) string {
	v = strings.TrimSpace(withoutComments(v))
	if end := strings.IndexAny(v, "; \t"); end >= 0 {
		return v[:end]
	}
	return v
}

// withoutComments is v less its comments (RFC 5322 section 3.2.2), which
// may nest; a parenthesis in a quoted string begins none.
func withoutComments(v string) string {
	if !strings.Contains(v, "(") {
		return v
	}
	var b strings.Builder
	depth, quoted := 0, false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c == '\\' && i+1 < len(v) && (quoted || depth > 0):
			if depth == 0 {
				b.WriteString(v[i : i+2])
			}
			i++
			continue
		case c == '"' && depth == 0:
			quoted = !quoted
		case c == '(' && !quoted:
			depth++
			continue
		case c == ')' && depth > 0:
			depth--
			continue
		}
		if depth == 0 {
			b.WriteByte(c)
		}
	}
	return b.String()
}
