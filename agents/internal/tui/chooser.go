package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/lib/text"
)

// aroundRows is how many lines of the page are for something else than the rows
// of a chooser, and fewestRows how many show in the lowest terminal.
const aroundRows, fewestRows = 12, 3

// row is something to choose.
type row struct {
	label, detail string
	do            func() tea.Cmd
}

// chooser is a list that is open where the field stands.
type chooser struct {
	title string
	// says is what the user is to know before they choose.
	says []string
	rows []row
	// finds is that what is typed looks for rows, and takes that it can be taken
	// as it is typed, nil for one where it cannot.
	finds bool
	takes func(typed string) tea.Cmd
	query string
	// at is the marked one of the rows that fit.
	at int
}

func (s *chooser) fitting() []row {
	if !s.finds || s.query == "" {
		return s.rows
	}
	return text.FuzzyBest(s.rows, s.query, len(s.rows), func(r row) string { return r.label })
}

func (s *chooser) pressed(c *Client, k tea.KeyPressMsg) tea.Cmd {
	rows := s.fitting()
	switch k.String() {
	case "esc", actionsKey:
		c.chooser = nil
	case "up":
		s.at = max(0, s.at-1)
	case "down":
		s.at = max(0, min(s.at+1, len(rows)-1))
	case "enter":
		switch {
		case s.at < len(rows):
			c.chooser = nil
			return rows[s.at].do()
		case s.takes != nil && strings.TrimSpace(s.query) != "":
			c.chooser = nil
			return s.takes(strings.TrimSpace(s.query))
		}
	case "backspace":
		if typed := []rune(s.query); len(typed) > 0 {
			s.query, s.at = string(typed[:len(typed)-1]), 0
		}
	default:
		if s.finds || s.takes != nil {
			s.query += k.Text
			s.at = 0
		}
	}
	return nil
}

// typing is the line in which something is looked for, with what is found of it
// at its end.
func typing(query, says string, wide int) string {
	return spread(marked.Render(mark)+short(plain(query), wide-lipgloss.Width(mark)-lipgloss.Width(says)-len(between))+selected.Render(" "), quiet.Render(says), wide)
}

func (s *chooser) view(c *Client) string {
	wide := c.inside()
	lines := painted(strong, wrapped(plain(s.title), wide))
	for _, says := range s.says {
		lines = append(lines, wrapped(plain(says), wide)...)
	}
	lines = append(lines, "")
	if s.finds || s.takes != nil {
		lines = append(lines, typing(s.query, "", wide), "")
	}
	rows := s.fitting()
	shows := max(fewestRows, c.size.Height-aroundRows-len(lines))
	from := max(0, min(s.at-shows/2, len(rows)-shows))
	for i, r := range rows[from:min(len(rows), from+shows)] {
		room := wide - lipgloss.Width(mark)
		label := short(oneLine(r.label), room)
		detail := ""
		if left := room - lipgloss.Width(label) - len(between); left > 0 {
			detail = quiet.Render(short(oneLine(r.detail), left))
		}
		sign := strings.Repeat(" ", lipgloss.Width(mark))
		if from+i == s.at {
			sign, label = marked.Render(mark), strong.Render(label)
		}
		lines = append(lines, sign+spread(label, detail, room))
	}
	if len(rows) == 0 && s.takes == nil {
		lines = append(lines, quiet.Render(locale.T().Get("agents-nothing-found")))
	}
	return framed(strings.Join(lines, "\n"), true, c.column())
}

// confirm asks before something that cannot be undone, or that means much. What
// leaves all as it is stands first.
func (c *Client) confirm(title string, says []string, keep string, rows ...row) tea.Cmd {
	stays := row{label: locale.T().Get(keep), do: func() tea.Cmd { return nil }}
	c.chooser = &chooser{title: title, says: says, rows: append([]row{stays}, rows...)}
	return nil
}
