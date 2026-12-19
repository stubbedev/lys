// Package entities holds the named character references of the HTML
// standard.
package entities

//go:generate go run gen/main.go

type entry struct {
	name string
	repl string
}

// Lookup returns the characters that the reference name stands for. name is
// given without the leading ampersand and includes the semicolon when the
// reference has one.
func Lookup(name []byte) (string, bool) {
	lo, hi := 0, len(table)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		n := table[m].name
		switch {
		case string(name) == n:
			return table[m].repl, true
		case string(name) < n:
			hi = m
		default:
			lo = m + 1
		}
	}
	return "", false
}

// Match finds the reference at the start of s, which follows an ampersand,
// following the tokenizer's rule of the longest name in the table. It
// returns the number of bytes of s the reference consumes, the characters it
// stands for and whether it ends in a semicolon. A zero length means no
// reference matches.
func Match(s []byte) (n int, repl string, semicolon bool) {
	run := 0
	for run < len(s) && run < MaxLen && isAlnum(s[run]) {
		run++
	}
	if run < len(s) && s[run] == ';' && run+1 <= MaxLen {
		if r, ok := Lookup(s[:run+1]); ok {
			return run + 1, r, true
		}
	}
	// Legacy references that need no semicolon, longest first.
	for l := run; l >= 2; l-- {
		if r, ok := Lookup(s[:l]); ok {
			return l, r, false
		}
	}
	return 0, "", false
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
