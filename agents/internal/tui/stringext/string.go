package stringext

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func Capitalize(text string) string {
	return cases.Title(language.English, cases.Compact).String(text)
}

// NormalizeSpace normalizes whitespace in the given content string.
// It replaces Windows-style line endings with Unix-style line endings,
// converts tabs to four spaces, and trims leading and trailing newlines.
// Per-line indentation is preserved: trimming spaces would eat the first
// line's leading whitespace and corrupt indentation in code previews.
func NormalizeSpace(content string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\t", "    ")
	content = strings.Trim(content, "\n")
	return content
}

// xmlEscaper replaces the five characters that are not valid unescaped in
// XML text content or attribute values.
var (
	xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;")
)

// EscapeXML escapes s for safe inclusion in generated XML, e.g. the
// <available_skills>/<available_subagents> prompt blocks.
func EscapeXML(s string) string {
	return xmlEscaper.Replace(s)
}

// Truncate shortens s to at most maxRunes runes, replacing the tail
// with marker when it has to cut. The marker counts toward maxRunes, so
// the result never exceeds it. Runes are never split, so the result is
// always valid UTF-8 when s is.
func Truncate(s string, maxRunes int, marker string) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	keep := max(maxRunes-utf8.RuneCountInString(marker), 0)
	i := 0
	for range keep {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s[:i] + marker
}

// RuneBoundaryBefore returns the largest index at most n that starts a rune
// in s (or ends it), clamped to [0, len(s)]. s[:RuneBoundaryBefore(s, n)]
// is the longest prefix of at most n bytes that splits no rune.
func RuneBoundaryBefore(s string, n int) int {
	n = min(max(n, 0), len(s))
	for n > 0 && n < len(s) && !utf8.RuneStart(s[n]) {
		n--
	}
	return n
}

// TruncateBytes cuts s to at most maxBytes bytes without splitting a rune.
func TruncateBytes(s string, maxBytes int) string {
	return s[:RuneBoundaryBefore(s, maxBytes)]
}
