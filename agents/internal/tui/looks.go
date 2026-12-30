package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// The looks take the colors of the terminal, so that they go with its theme.
var (
	accent = lipgloss.Blue
	quiet  = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	strong = lipgloss.NewStyle().Bold(true)
	marked = lipgloss.NewStyle().Foreground(accent)
	wrong  = lipgloss.NewStyle().Foreground(lipgloss.Red)
	frame  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.BrightBlack).Padding(0, inset)
)

func indented(line string) string { return strings.Repeat(" ", side) + line }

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
