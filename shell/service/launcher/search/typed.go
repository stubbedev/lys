package search

import (
	"strings"
)

// typedArg is what follows prefix, a word and its space ("vol "), at the
// start of query, trimmed; false when query does not start with it, case
// aside. A bare word, without its space, is the prefix with nothing after
// it. It allocates nothing: every keystroke asks it.
func typedArg(query, prefix string) (string, bool) {
	query = strings.TrimSpace(query)
	word := strings.TrimSuffix(prefix, " ")
	if strings.EqualFold(query, word) {
		return "", true
	}
	if len(query) <= len(prefix) || !strings.EqualFold(query[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(query[len(prefix):]), true
}

// maxTypedDigits bounds a typed number, well inside a uint32.
const maxTypedDigits = 9

// typedUint is text as decimal digits, false for anything else or a
// number past maxTypedDigits digits. It allocates nothing.
func typedUint(text string) (uint32, bool) {
	if text == "" || len(text) > maxTypedDigits {
		return 0, false
	}
	var n uint32
	for i := range len(text) {
		d := text[i]
		if d < '0' || d > '9' {
			return 0, false
		}
		n = n*10 + uint32(d-'0')
	}
	return n, true
}

// typedPercent is text as a whole percentage, 0 to 100, a % after it
// allowed.
func typedPercent(text string) (uint8, bool) {
	n, ok := typedUint(strings.TrimSpace(strings.TrimSuffix(text, "%")))
	if !ok || n > 100 {
		return 0, false
	}
	return uint8(n), true
}
