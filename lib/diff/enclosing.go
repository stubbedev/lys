package diff

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Enclosing is what the hunk's first change stands in, as a reader would
// name the place: the line opening the function, the type or the like that
// begins at the margin, or the heading over it. It is "" where the text
// tells of neither.
func (d *Diff) Enclosing(h Hunk) string {
	c := h.Changes[0]
	lines, at := d.New, c.New.From
	if c.New.Empty() {
		lines, at = d.Old, c.Old.From
	}
	if s := opening(lines, at); s != "" {
		return s
	}
	return headingOver(lines, at)
}

// opening is the line at the margin that opens the block line at stands
// in, or opens itself, without what opens the block.
func opening(lines []string, at int) string {
	for i := at; i >= 0; i-- {
		first, _ := utf8.DecodeRuneInString(lines[i])
		switch {
		case strings.TrimSpace(lines[i]) == "" || unicode.IsSpace(first):
			continue
		case !opens(lines, i):
			return ""
		case first == ')':
			continue
		case first == '_' || unicode.IsLetter(first):
			return strings.TrimRight(strings.TrimSpace(lines[i]), "{:( \t")
		}
		return ""
	}
	return ""
}

// opens reports whether what follows line i stands deeper than it.
func opens(lines []string, i int) bool {
	for _, l := range lines[i+1:] {
		if strings.TrimSpace(l) != "" {
			return indentOf(l) > indentOf(lines[i])
		}
	}
	return false
}

// headingMark begins a heading of Markdown, once for each level.
const headingMark = "#"

// headingOver is the text of the heading nearest over line at, or on it: a
// line of heading marks and text between blank ones, which a comment
// seldom is.
func headingOver(lines []string, at int) string {
	blank := func(i int) bool { return i < 0 || i >= len(lines) || strings.TrimSpace(lines[i]) == "" }
	for i := min(at, len(lines)-1); i >= 0; i-- {
		text := strings.TrimLeft(lines[i], headingMark)
		if len(text) < len(lines[i]) && strings.HasPrefix(text, " ") && blank(i-1) && blank(i+1) {
			return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text), headingMark))
		}
	}
	return ""
}
