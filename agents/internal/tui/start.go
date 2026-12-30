// Package tui is the client of the agents in a terminal.
package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/agents/internal/desk"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

const (
	callTimeout = 30 * time.Second
	// widest is how many columns the page takes, side how far what it holds
	// stands in from the edge of the field: a border and inset. The field grows
	// to tallest rows.
	widest  = 88
	inset   = 2
	side    = 1 + inset
	tallest = 10
	// recentSessions is how many sessions there are to go on with.
	recentSessions = 5
	between        = "   "
	mark           = "› "
)

// Service is what the first screen asks (agentsapi.Service).
type Service interface {
	Workspaces(ctx context.Context, req agentsapi.None) ([]agentsapi.Workspace, error)
	OpenWorkspace(ctx context.Context, req agentsapi.OpenWorkspace) (agentsapi.Workspace, error)
	Sessions(ctx context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error)
	CreateSession(ctx context.Context, req agentsapi.NewSession) (agentsapi.Session, error)
	Branches(ctx context.Context, id agentsapi.WorkspaceID) (agentsapi.Branches, error)
}

// Config is what the client works with.
type Config struct {
	Service Service
	// Dir is the folder of the project, and Environ what its commands get.
	Dir     string
	Environ func() []string
	Zone    *time.Location
	Now     func() time.Time
}

// Sent is a prompt for a session that begins with it, and Opened a session to
// go on with. The first screen ends with one of them.
type (
	Sent struct {
		Session agentsapi.SessionID
		Text    string
	}
	Opened struct{ Session agentsapi.SessionID }
)

// began is what the first screen reads.
type began struct {
	workspaces []agentsapi.Workspace
	sessions   []agentsapi.Session
	session    agentsapi.Session
	branches   agentsapi.Branches
	err        error
}

// Start is the first screen: a session in which nothing was said, and those to
// go on with.
type Start struct {
	cfg      Config
	field    textarea.Model
	projects desk.Projects
	session  agentsapi.Session
	branches agentsapi.Branches
	recent   []agentsapi.Session
	// chosen is which of recent has the keyboard, -1 for the field.
	chosen int
	failed error
	size   tea.WindowSizeMsg
}

// NewStart is the first screen for the project in cfg.Dir.
func NewStart(cfg Config) Start {
	field := textarea.New()
	field.Prompt, field.ShowLineNumbers = "", false
	field.DynamicHeight, field.MinHeight, field.MaxHeight = true, 2, tallest
	field.MaxContentHeight = 1 << 16
	field.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "ctrl+j"))
	field.SetVirtualCursor(false)
	plain := textarea.StyleState{Placeholder: quiet, Selection: lipgloss.NewStyle().Reverse(true)}
	field.SetStyles(textarea.Styles{Focused: plain, Blurred: plain})
	field.Focus()
	return Start{cfg: cfg, field: field, chosen: -1}
}

// Init implements tea.Model.
func (m Start) Init() tea.Cmd {
	cfg := m.cfg
	return func() tea.Msg {
		ctx, stop := context.WithTimeout(context.Background(), callTimeout)
		defer stop()
		return read(ctx, cfg)
	}
}

func read(ctx context.Context, cfg Config) (b began) {
	fail := func(err error) began { return began{err: err} }
	in, err := cfg.Service.OpenWorkspace(ctx, agentsapi.OpenWorkspace{Root: cfg.Dir, Env: cfg.Environ()})
	if err != nil {
		return fail(err)
	}
	if b.workspaces, err = cfg.Service.Workspaces(ctx, agentsapi.None{}); err != nil {
		return fail(err)
	}
	if b.sessions, err = cfg.Service.Sessions(ctx, agentsapi.ListSessions{Limit: desk.ReadSessions}); err != nil {
		return fail(err)
	}
	if b.branches, err = cfg.Service.Branches(ctx, in.ID); err != nil {
		return fail(err)
	}
	if i := slices.IndexFunc(b.sessions, func(s agentsapi.Session) bool { return s.Workspace == in.ID && desk.Blank(s) }); i >= 0 {
		b.session = b.sessions[i]
		return b
	}
	if b.session, err = cfg.Service.CreateSession(ctx, agentsapi.NewSession{Workspace: in.ID}); err != nil {
		return fail(err)
	}
	return b
}

// Update implements tea.Model.
func (m Start) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.size = msg
		m.field.SetWidth(m.column() - 2*side)
		return m, nil
	case began:
		if m.failed = msg.err; msg.err != nil {
			return m, nil
		}
		m.projects.Become(msg.workspaces, msg.sessions, len(msg.sessions) < desk.ReadSessions)
		m.session, m.branches = msg.session, msg.branches
		m.recent = m.projects.Recent(m.session.ID, recentSessions)
		m.field.Placeholder = locale.T().Get("agents-field-new", i18n.Str("project", m.project(m.session)))
		return m, nil
	case tea.KeyPressMsg:
		var done bool
		if m, cmd, done = m.pressed(msg); done {
			return m, cmd
		}
	}
	m.field, cmd = m.field.Update(msg)
	return m, cmd
}

// pressed does what a key is for on the page, false for one of the field.
func (m Start) pressed(k tea.KeyPressMsg) (Start, tea.Cmd, bool) {
	inField := m.chosen < 0
	switch k.String() {
	case "ctrl+c":
		return m, tea.Quit, true
	case "tab":
		if inField {
			return m.choose(0), nil, true
		}
		return m.choose(-1), nil, true
	case "down":
		if !inField || m.field.Line() == m.field.LineCount()-1 {
			return m.choose(min(m.chosen+1, len(m.recent)-1)), nil, true
		}
	case "up":
		if !inField {
			return m.choose(m.chosen - 1), nil, true
		}
	case "enter":
		if !inField {
			id := m.recent[m.chosen].ID
			return m, func() tea.Msg { return Opened{id} }, true
		}
		if sent := (Sent{m.session.ID, m.field.Value()}); strings.TrimSpace(sent.Text) != "" && sent.Session != "" {
			return m, func() tea.Msg { return sent }, true
		}
		return m, nil, true
	}
	if !inField && k.Text != "" {
		return m.choose(-1), nil, false
	}
	return m, nil, !inField
}

// choose gives the keyboard to one of the recent sessions, or to the field.
func (m Start) choose(i int) Start {
	if i >= len(m.recent) {
		return m
	}
	if m.chosen = i; i < 0 {
		m.field.Focus()
	} else {
		m.field.Blur()
	}
	return m
}

func (m Start) project(s agentsapi.Session) string {
	if in := m.projects.Of(s.Workspace); in != nil {
		return m.projects.Name(in)
	}
	return ""
}

func (m Start) column() int { return max(1, min(widest, m.size.Width-2)) }

// View implements tea.Model.
func (m Start) View() tea.View {
	if m.size.Width == 0 {
		return tea.View{AltScreen: true}
	}
	t, wide := locale.T(), m.column()
	left := strings.Repeat(" ", (m.size.Width-wide)/2)
	name := m.project(m.session)
	var page []string
	add := func(lines ...string) {
		for _, line := range lines {
			page = append(page, left+line)
		}
	}
	add(lipgloss.PlaceHorizontal(wide, lipgloss.Center, strong.Render(t.Get("agents-new-ask", i18n.Str("project", name)))), "")
	fieldAt := len(page) + 1
	add(strings.Split(m.framed(wide), "\n")...)
	if m.failed != nil {
		add(indented(wrong.Render(ansi.Truncate(m.failed.Error(), wide-2*side, "…"))))
	}
	add("", indented(m.places(name)), "")
	if len(m.recent) > 0 {
		add(indented(quiet.Render(t.Get("agents-recent"))))
	}
	for i, s := range m.recent {
		add(m.row(s, i == m.chosen, wide))
	}
	above := max(0, (m.size.Height-1-len(page))/2)
	page = append(slices.Repeat([]string{""}, above), page...)
	page = append(page, slices.Repeat([]string{""}, max(0, m.size.Height-1-len(page)))...)
	page = append(page[:max(0, m.size.Height-1)], left+indented(m.hints()))

	v := tea.NewView(strings.Join(page, "\n"))
	v.AltScreen, v.WindowTitle = true, name
	if at := m.field.Cursor(); at != nil {
		at.X += len(left) + side
		at.Y += above + fieldAt
		v.Cursor = at
	}
	return v
}

// framed is the field with what holds for the prompt below it, in a frame.
func (m Start) framed(wide int) string {
	t, inside := locale.T(), wide-2*side
	model := joined(m.session.Model.Name(), t.Get(desk.EffortMessages[m.session.Effort]))
	approvals := t.Get(desk.ApprovalMessages[m.session.Approvals])
	line := spread(quiet.Render(approvals), quiet.Render(model), inside)
	edge := frame
	if m.chosen < 0 {
		edge = edge.BorderForeground(accent)
	}
	return edge.Width(wide).Render(m.field.View() + "\n\n" + line)
}

// places say where the session works.
func (m Start) places(name string) string {
	t := locale.T()
	if !m.branches.Copies {
		return quiet.Render(name)
	}
	place := t.Get("agents-place-project", i18n.Str("project", name))
	from := m.branches.Current
	if m.session.Place.Copy {
		place = t.Get("agents-place-copy")
		if m.session.Place.From != "" {
			from = m.session.Place.From
		}
	}
	return quiet.Render(joined(place, from))
}

func (m Start) row(s agentsapi.Session, chosen bool, wide int) string {
	when := shelllocale.Desktop().RecentShort(s.Updated.In(m.cfg.Zone), m.cfg.Now())
	end := quiet.Render(joined(m.project(s), when))
	title := ansi.Truncate(desk.Title(s), max(1, wide-2*side-lipgloss.Width(end)-len(between)), "…")
	if !chosen {
		return indented(spread(title, end, wide-2*side))
	}
	return strings.Repeat(" ", side-lipgloss.Width(mark)) + marked.Render(mark) + spread(strong.Render(title), end, wide-2*side)
}

func (m Start) hints() string {
	t := locale.T()
	pairs := [][2]string{{"Enter", "agents-send"}, {"Shift+Enter", "agents-new-line"}, {"Tab", "agents-recent"}, {"Ctrl+C", "agents-close"}}
	if m.chosen >= 0 {
		pairs = [][2]string{{"Enter", "agents-open"}, {"Tab", "agents-keys-write"}, {"Ctrl+C", "agents-close"}}
	}
	hints := make([]string, len(pairs))
	for i, p := range pairs {
		hints[i] = p[0] + " " + quiet.Render(t.Get(p[1]))
	}
	return ansi.Truncate(strings.Join(hints, between), m.column()-2*side, "…")
}
