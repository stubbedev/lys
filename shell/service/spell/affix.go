package spell

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// affix is one PFX or SFX rule: its class, whether it combines with
// affixes of the other kind, what it strips from the root and adds in
// its place, the continuation classes the affixed form takes, and the
// condition the root must meet.
type affix struct {
	flag       flag
	cross      bool
	strip, add string
	cont       flagSet
	cond       condition
}

// suffixRoot is the root w is s's suffix rule applied to, the suffix
// starting at byte i; false when that root is empty or misses the
// condition.
func (s *affix) suffixRoot(w string, i int) (string, bool) {
	root := w[:i] + s.strip
	if w[:i] == "" || root == "" || !s.cond.matchEnd(root) {
		return "", false
	}
	return root, true
}

// prefixRoot is the root w is p's prefix rule applied to, the prefix
// ending at byte i; false when that root is empty or misses the
// condition.
func (p *affix) prefixRoot(w string, i int) (string, bool) {
	root := p.strip + w[i:]
	if w[i:] == "" || root == "" || !p.cond.matchStart(root) {
		return "", false
	}
	return root, true
}

// condition is a rule's condition: one unit per character it matches.
type condition []condUnit

// condUnit matches one character: any, one of runes, or, negated, none
// of them.
type condUnit struct {
	any    bool
	negate bool
	runes  string
}

// matches reports whether r meets u.
func (u condUnit) matches(r rune) bool {
	if u.any {
		return true
	}
	return strings.ContainsRune(u.runes, r) != u.negate
}

// parseCondition reads a condition: `.` for none, else literal
// characters, `.` for any one, and `[...]` or `[^...]` sets.
func parseCondition(s string) (condition, error) {
	if s == "." {
		return nil, nil
	}
	var out condition
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '.':
			out = append(out, condUnit{any: true})
			i += size
		case '[':
			end := strings.IndexByte(s[i:], ']')
			if end < 0 {
				return nil, fmt.Errorf("condition %q: [ without ]", s)
			}
			set := s[i+1 : i+end]
			u := condUnit{runes: set}
			if rest, ok := strings.CutPrefix(set, "^"); ok {
				u = condUnit{negate: true, runes: rest}
			}
			out = append(out, u)
			i += end + 1
		case ']':
			return nil, fmt.Errorf("condition %q: ] without [", s)
		default:
			out = append(out, condUnit{runes: string(r)})
			i += size
		}
	}
	return out, nil
}

// matchEnd reports whether the last characters of w meet c.
func (c condition) matchEnd(w string) bool {
	for _, u := range slices.Backward(c) {
		r, size := utf8.DecodeLastRuneInString(w)
		if size == 0 || !u.matches(r) {
			return false
		}
		w = w[:len(w)-size]
	}
	return true
}

// matchStart reports whether the first characters of w meet c.
func (c condition) matchStart(w string) bool {
	for _, u := range c {
		r, size := utf8.DecodeRuneInString(w)
		if size == 0 || !u.matches(r) {
			return false
		}
		w = w[size:]
	}
	return true
}

// atRuneStart reports whether byte i of s starts a character or is its
// end.
func atRuneStart(s string, i int) bool {
	return i == len(s) || utf8.RuneStart(s[i])
}

// casing is how a word is capitalised.
type casing uint8

// The casings Hunspell tells apart.
const (
	// noCaps has no capital letter.
	noCaps casing = iota
	// initialCap has a capital first letter alone: "Paris".
	initialCap
	// allCaps has capitals and no small letter: "NASA".
	allCaps
	// mixedCaps is any other: "iPhone", "McDonald".
	mixedCaps
)

// caseOf is how w is capitalised.
func caseOf(w string) casing {
	upper, lower := 0, 0
	firstUpper := false
	for i, r := range w {
		switch {
		case unicode.IsUpper(r):
			upper++
			if i == 0 {
				firstUpper = true
			}
		case unicode.IsLower(r):
			lower++
		}
	}
	switch {
	case upper == 0:
		return noCaps
	case upper == 1 && firstUpper:
		return initialCap
	case lower == 0:
		return allCaps
	}
	return mixedCaps
}

// capitalize is w with its first letter a capital.
func capitalize(w string) string {
	r, size := utf8.DecodeRuneInString(w)
	if size == 0 {
		return w
	}
	return string(unicode.ToUpper(r)) + w[size:]
}
