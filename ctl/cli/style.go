package cli

import (
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/text/grapheme"
)

// style is the parameters of an SGR sequence. The palette is the
// terminal's own sixteen colours and its default text, which its theme
// keeps readable on its background, light or dark.
type style string

const (
	plain   style = ""
	heading style = "1"
	muted   style = "2"
	good    style = "32"
	warn    style = "33"
	bad     style = "31"
	accent  style = "35"
	failure style = "1;31"
)

var toneStyles = [...]style{op.Plain: plain, op.Muted: muted, op.Good: good, op.Warn: warn, op.Bad: bad, op.Active: accent}

func (s Screen) paint(as style, text string) string {
	if !s.Color || as == plain || text == "" {
		return text
	}
	return "\x1b[" + string(as) + "m" + text + "\x1b[0m"
}

// cells is how many cells s takes.
func cells(s string) int {
	n := 0
	for _, size := range grapheme.Cells(s) {
		n += size
	}
	return n
}

const ellipsis = "…"

// fit is s cut to width cells, ending in an ellipsis when it was longer.
func fit(s string, width int) string {
	used, kept := 0, 0
	for cluster, size := range grapheme.Cells(s) {
		used += size
		if used < width {
			kept += len(cluster)
		}
	}
	if used <= width {
		return s
	}
	return s[:kept] + ellipsis
}

// pad is text painted and filled up to width cells, on its left for a
// number.
func (s Screen) pad(as style, text string, width int, number bool) string {
	gap := strings.Repeat(" ", max(width-cells(text), 0))
	if number {
		return gap + s.paint(as, text)
	}
	return s.paint(as, text) + gap
}

// wrap is text broken into lines of at most width cells, keeping its own
// line breaks.
func wrap(text string, width int) []string {
	var lines []string
	for paragraph := range strings.SplitSeq(text, "\n") {
		line, used := "", 0
		for word := range strings.FieldsSeq(paragraph) {
			size := cells(word)
			if used > 0 && used+1+size > width {
				lines = append(lines, line)
				line, used = "", 0
			}
			if used > 0 {
				line += " "
				used++
			}
			line += word
			used += size
		}
		lines = append(lines, line)
	}
	return lines
}
