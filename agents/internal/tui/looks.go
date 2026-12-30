package tui

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stubbedev/lys/desktop/i18n"
)

const (
	// widest is how many columns the page takes, side how far what it holds
	// stands in from the edge of the field: a border and inset.
	widest  = 88
	inset   = 2
	side    = 1 + inset
	between = "   "
	mark    = "› "
	// bar stands before what the user said and what is quoted.
	bar = "│ "
	tab = "    "
)

// The looks take the colors of the terminal, so that they go with its theme,
// and none is all that tells something.
var (
	accent   = lipgloss.Blue
	quiet    = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	strong   = lipgloss.NewStyle().Bold(true)
	marked   = lipgloss.NewStyle().Foreground(accent)
	wrong    = lipgloss.NewStyle().Foreground(lipgloss.Red)
	added    = lipgloss.NewStyle().Foreground(lipgloss.Green)
	removed  = lipgloss.NewStyle().Foreground(lipgloss.Red)
	selected = lipgloss.NewStyle().Reverse(true)
	frame    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.BrightBlack).Padding(0, inset)
)

// framed is text in a frame of wide columns, which stands out where the
// keyboard is.
func framed(text string, stands bool, wide int) string {
	edge := frame
	if stands {
		edge = edge.BorderForeground(accent)
	}
	return edge.Width(wide).Render(text)
}

func indented(line string) string { return strings.Repeat(" ", side) + line }

// listed is a line of a list that is indented, with a mark before the chosen
// one.
func listed(line string, chosen bool) string {
	if !chosen {
		return indented(line)
	}
	return strings.Repeat(" ", side-lipgloss.Width(mark)) + marked.Render(mark) + line
}

// spread has start and end at the ends of a line of wide columns.
func spread(start, end string, wide int) string {
	return start + strings.Repeat(" ", max(1, wide-lipgloss.Width(start)-lipgloss.Width(end))) + end
}

// joined are the words there are, apart from each other.
func joined(words ...string) string {
	var some []string
	for _, w := range words {
		if w != "" {
			some = append(some, w)
		}
	}
	return strings.Join(some, between)
}

// short is text in no more than wide columns.
func short(text string, wide int) string { return ansi.Truncate(text, max(1, wide), "…") }

// wrapped are the lines of text, none wider than wide columns.
func wrapped(text string, wide int) []string {
	return strings.Split(lipgloss.Wrap(text, max(1, wide), ""), "\n")
}

// plain is text that somebody else wrote as a terminal may be given it: what
// would steer the terminal shows as a sign instead.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r < ' ':
			return '␀' + r
		case r == 0x7f:
			return '␡'
		case unicode.Is(unicode.Cc, r), unicode.Is(unicode.Bidi_Control, r):
			return unicode.ReplacementChar
		}
		return r
	}, strings.ReplaceAll(strings.ReplaceAll(i18n.Unisolated(text), "\r\n", "\n"), "\t", tab))
}

// output is what a program wrote for a terminal, without its colors.
func output(text string) string { return plain(ansi.Strip(text)) }

// oneLine is text in one line.
func oneLine(text string) string { return plain(strings.Join(strings.Fields(text), " ")) }
