package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

// recentSessions is how many sessions there are to go on with.
const recentSessions = 5

// start is what shows of a session in which nothing was said: where it works,
// and the sessions to go on with instead.
type start struct {
	branches agentsapi.Branches
	// chosen is which of the sessions the keyboard is on.
	chosen int
}

// read reads what the session id may begin with.
func (*start) read(c *Client, id agentsapi.SessionID) tea.Cmd {
	s, ok := c.projects.Session(id)
	if !ok || !desk.Blank(s) {
		return nil
	}
	return call(c, func(ctx context.Context) (agentsapi.Branches, error) { return c.cfg.Service.Branches(ctx, s.Workspace) }, func(b agentsapi.Branches, err error) tea.Cmd {
		switch {
		case err != nil:
			return c.failed("agents-read-failed", err)
		case id == c.session:
			c.start.branches = b
		}
		return nil
	})
}

func (c *Client) recent() []agentsapi.Session { return c.projects.Recent(c.session, recentSessions) }

func (s *start) pressed(c *Client, k tea.KeyPressMsg) tea.Cmd {
	recent := c.recent()
	switch k.String() {
	case "down":
		s.chosen = min(s.chosen+1, len(recent)-1)
	case "up":
		if s.chosen--; s.chosen < 0 {
			c.focus = onField
		}
	case "enter":
		if s.chosen < len(recent) {
			return c.open(recent[s.chosen].ID)
		}
	default:
		if k.Text != "" {
			return c.writes(k)
		}
	}
	return nil
}

// view are the lines of the page, over which the field stands from the line
// field on.
func (s *start) view(c *Client, foot []string) (page []string, field int) {
	t, wide := locale.T(), c.column()
	name := ""
	if c.seen != nil {
		name = c.projects.NameOf(c.seen.Session)
	}
	if name != "" {
		page = append(page, lipgloss.PlaceHorizontal(wide, lipgloss.Center, strong.Render(t.Get("agents-new-ask", i18n.Str("project", name)))))
	}
	page = append(page, "")
	field = len(page)
	page = append(page, foot...)
	page = append(page, "", indented(s.places(c, name)), "")
	recent := c.recent()
	if len(recent) > 0 {
		page = append(page, indented(quiet.Render(t.Get("agents-recent"))))
	}
	for i, one := range recent {
		page = append(page, c.sessionRow(one, c.focus == onList && i == s.chosen))
	}
	above := max(0, (c.size.Height-1-len(page))/2)
	return append(slices.Repeat([]string{""}, above), page...), above + field
}

// places say where the session works.
func (s *start) places(c *Client, name string) string {
	t := locale.T()
	if !s.branches.Copies || c.seen == nil {
		return quiet.Render(name)
	}
	place, from := t.Get("agents-place-project", i18n.Str("project", name)), s.branches.Current
	if to := c.seen.Session.Place; to.Copy {
		place = t.Get("agents-place-copy")
		if to.From != "" {
			from = to.From
		}
	}
	return quiet.Render(joined(place, plain(from)))
}

// about tells of a session in a list: its project, and what it is at or when it
// was worked in.
func (c *Client) about(s agentsapi.Session) string {
	when := shelllocale.Desktop().RecentShort(s.Updated.In(c.cfg.Zone), c.cfg.Now())
	if state, ok := desk.StateMessages[c.projects.StateOf(s)]; ok {
		when = locale.T().Get(state)
	}
	return joined(c.projects.NameOf(s), when)
}

func (c *Client) sessionRow(s agentsapi.Session, chosen bool) string {
	wide := c.inside()
	end := quiet.Render(c.about(s))
	title := short(oneLine(desk.Title(s)), wide-lipgloss.Width(end)-len(between))
	if chosen {
		title = strong.Render(title)
	}
	return listed(spread(title, end, wide), chosen)
}

// column is how wide the page is, and inside what is in a frame on it.
func (c *Client) column() int { return max(1, min(widest, c.size.Width-2)) }
func (c *Client) inside() int { return max(1, c.column()-2*side) }

// View implements tea.Model.
func (c *Client) View() tea.View {
	v := tea.View{AltScreen: true, ReportFocus: true}
	if c.size.Width == 0 {
		return v
	}
	foot, fieldAt := c.foot()
	var page []string
	var at int
	if c.fresh() && c.ask == nil && c.chooser == nil {
		page, at = c.start.view(c, foot)
	} else {
		page = c.talk.view(c.size.Height - 1 - len(foot))
		at = len(page)
		page = append(page, foot...)
	}
	rows := c.size.Height - 1
	if over := len(page) - rows; over > 0 {
		cut := 0
		if at > 0 && !c.fresh() {
			cut = over
		}
		page = page[cut : cut+max(0, rows)]
		at -= cut
	}
	page = append(page, slices.Repeat([]string{""}, max(0, rows-len(page)))...)
	page = append(page, indented(c.hints()))
	left := strings.Repeat(" ", max(0, c.size.Width-c.column())/2)
	for i, line := range page {
		page[i] = short(left+line, c.size.Width)
	}
	v.SetContent(i18n.Unisolated(strings.Join(page[:min(len(page), c.size.Height)], "\n")))
	if c.seen != nil {
		v.WindowTitle = oneLine(desk.Title(c.seen.Session))
	}
	if cursor := c.cursor(); cursor != nil && fieldAt >= 0 {
		cursor.X += len(left) + side
		cursor.Y += at + fieldAt
		if cursor.Y >= 0 && cursor.Y < rows {
			v.Cursor = cursor
		}
	}
	return v
}

// cursor is where in its frame is written, nil where nothing is.
func (c *Client) cursor() *tea.Cursor {
	switch {
	case c.chooser != nil || c.finder != nil:
		return nil
	case c.focus == onField:
		return c.field.area.Cursor()
	case c.focus == onAsk && c.ask.entry != nil:
		return c.ask.entry.Cursor()
	case c.focus == onAsk && c.ask.hidden != nil:
		return c.ask.hidden.Cursor()
	}
	return nil
}

// foot is what stands under what was said, or under the greeting, and the line
// in it from which on something is written, -1 for none.
func (c *Client) foot() (lines []string, at int) {
	t, wide := locale.T(), c.inside()
	at = -1
	add := func(more ...string) { lines = append(lines, more...) }
	switch {
	case c.projects.Away:
		add(indented(quiet.Render(short(t.Get("agents-lost"), wide))))
	case !c.fresh():
		add(indented(quiet.Render(short(plain(c.seen.Pulse(c.cfg.Now())), wide))))
	}
	if c.seen != nil && c.seen.Session.Goal != nil && c.ask == nil {
		goal := *c.seen.Session.Goal
		add(indented(short(plain(oneLine(desk.GoalLine(goal))), wide)))
		for _, line := range wrapped(plain(desk.GoalStands(goal)), wide) {
			add(indented(quiet.Render(line)))
		}
		add("")
	}
	if c.seen != nil && len(c.seen.Queue) > 0 && c.ask == nil {
		message := "agents-queued"
		if c.seen.Turn == nil {
			message = "agents-queued-still"
		}
		add(indented(quiet.Render(short(t.Get(message), wide))))
		for _, q := range c.seen.Queue {
			add(indented(short(plain(desk.QueuedLine(q)), wide)))
		}
		add("")
	}
	block := func(text string) { add(strings.Split(text, "\n")...) }
	switch {
	case c.chooser != nil:
		block(c.chooser.view(c))
	case c.finder != nil:
		block(c.finder.view(c))
	default:
		if c.ask != nil {
			text, entry := c.ask.view(c)
			if c.focus == onAsk && entry >= 0 {
				at = len(lines) + 1 + entry
			}
			block(text)
		}
		if c.ask == nil || c.focus == onField || !c.field.draft().Empty() {
			add(c.field.offered()...)
			if c.focus == onField {
				at = len(lines) + 1
			}
			block(c.field.view())
		}
	}
	switch {
	case c.problem != "":
		for _, line := range wrapped(plain(c.problem), wide) {
			add(indented(wrong.Render(line)))
		}
	case c.notice != "":
		add(indented(short(plain(c.notice), wide)))
	}
	return lines, at
}

// hint is a key and what it does.
type hint struct{ key, message string }

func (h hint) said() string {
	if h.key == "" {
		return ""
	}
	return h.key + " " + quiet.Render(locale.T().Get(h.message))
}

// hints are what the keys do where the keyboard is, as many as there is room
// for beside the one that leads to all the others.
func (c *Client) hints() string {
	more, quit := hint{"Ctrl+P", "agents-more-actions"}, hint{"Ctrl+C", "agents-close"}
	pairs := []hint{{"Enter", "agents-send"}}
	if !c.field.draft().Empty() {
		quit.message = "agents-clear"
		pairs, quit = append(pairs, quit), hint{}
	}
	if c.ask != nil {
		pairs = append(pairs, hint{"Tab", "agents-to-ask"})
	}
	pairs = append(pairs, hint{"Shift+Enter", "agents-new-line"})
	works := c.seen != nil && c.seen.Works()
	switch {
	case c.chooser != nil:
		pairs, more = []hint{{"Enter", "agents-choose"}, {"Esc", "agents-cancel"}}, hint{}
	case c.finder != nil:
		pairs = c.finder.hints(c)
	case c.focus == onAsk:
		pairs = append(c.ask.hints(), hint{"Tab", "agents-keys-write"})
	case c.focus == onNothing:
		pairs = []hint{{"Tab", "agents-keys-write"}}
	case c.focus == onList && c.fresh():
		pairs = []hint{{"Enter", "agents-open"}, {"Tab", "agents-keys-write"}}
	case c.focus == onList:
		pairs = append(c.talk.hints(), hint{"Tab", "agents-keys-write"})
	case len(c.field.offers) > 0:
		pairs = []hint{{"Enter", "agents-choose"}, {"Esc", "agents-close"}}
	case c.fresh():
		if c.listed() > 0 {
			pairs = append(pairs, hint{"Tab", "agents-recent"})
		}
	default:
		if works {
			pairs = append(pairs, hint{"Esc", "agents-stop"})
		}
		if len(c.seen.Queue) > 0 {
			pairs = append(pairs, hint{"Up", "agents-take-back"})
		}
		if c.ask == nil {
			pairs = append(pairs, hint{"Tab", "agents-conversation"})
		}
	}
	if c.undo != nil && c.notice != "" {
		pairs = append([]hint{{"Ctrl+Z", "agents-undo"}}, pairs...)
	}
	line := ""
	room := c.inside() - lipgloss.Width(more.said()) - len(between)
	for _, h := range pairs {
		next := joined(line, h.said())
		if lipgloss.Width(next) > room {
			break
		}
		line = next
	}
	line = joined(line, more.said())
	if all := joined(line, quit.said()); lipgloss.Width(all) <= c.inside() {
		return all
	}
	return line
}
