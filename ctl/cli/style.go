package cli

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"

	"github.com/stubbedev/lys/ctl/op"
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

// clean is text without what would act on a terminal rather than show on
// it: a window title or a mail's subject is somebody else's.
func clean(text string) string {
	if !strings.ContainsFunc(text, unprintable) && utf8.ValidString(text) {
		return text
	}
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unprintable(r):
			return -1
		default:
			return r
		}
	}, strings.ToValidUTF8(text, string(utf8.RuneError)))
}

func unprintable(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }

func cells(text string) int { return uniseg.StringWidth(text) }

const ellipsis = "…"

// fit is text cut to width cells, ending in an ellipsis when it was
// longer.
func fit(text string, width int) string {
	if cells(text) <= width {
		return text
	}
	rest, state, used := text, -1, 0
	for {
		var size int
		remaining := rest
		_, rest, size, state = uniseg.FirstGraphemeClusterInString(rest, state)
		if used+size > width-1 {
			return text[:len(text)-len(remaining)] + ellipsis
		}
		used += size
	}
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
