package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/stubbedev/lys/lib/highlight"
)

// codeLooks are the parts of code in the colors of the terminal. What has none
// stands as it is.
var codeLooks = map[string]lipgloss.Style{
	highlight.StyleComment:    quiet,
	highlight.StyleKeyword:    lipgloss.NewStyle().Foreground(lipgloss.Magenta),
	highlight.StyleStatement:  lipgloss.NewStyle().Foreground(lipgloss.Magenta),
	highlight.StylePreproc:    lipgloss.NewStyle().Foreground(lipgloss.Magenta),
	highlight.StyleType:       lipgloss.NewStyle().Foreground(lipgloss.Cyan),
	highlight.StyleString:     lipgloss.NewStyle().Foreground(lipgloss.Green),
	highlight.StyleEscape:     lipgloss.NewStyle().Foreground(lipgloss.Yellow),
	highlight.StyleConstant:   lipgloss.NewStyle().Foreground(lipgloss.Yellow),
	highlight.StyleIdentifier: lipgloss.NewStyle().Foreground(lipgloss.Blue),
	highlight.StyleInserted:   added,
	highlight.StyleDeleted:    removed,
	highlight.StyleError:      wrong,
	highlight.StyleHeading:    strong,
	highlight.StyleStrong:     strong,
	highlight.StyleEmphasis:   emphasis,
	highlight.StyleNetAddress: linked,
}

// colored is code in a language, "" for one that is to be told from the code.
func colored(code, language string) string {
	in, ok := highlight.Lookup(language)
	if !ok {
		in, ok = highlight.Detect("", code)
	}
	if !ok {
		return code
	}
	lines, state := strings.Split(code, "\n"), 0
	for i, line := range lines {
		runes := []rune(line)
		var spans []highlight.Span
		spans, state = in.Highlight(runes, state)
		var out strings.Builder
		at := 0
		for _, s := range spans {
			look, ok := highlight.Nearest(codeLooks, s.Class)
			if !ok {
				continue
			}
			out.WriteString(string(runes[at:s.Start]))
			out.WriteString(look.Render(string(runes[s.Start:s.End])))
			at = s.End
		}
		out.WriteString(string(runes[at:]))
		lines[i] = out.String()
	}
	return strings.Join(lines, "\n")
}
