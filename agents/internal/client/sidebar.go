package client

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// rowKind is what a row of the sidebar is.
type rowKind uint8

const (
	rowSession rowKind = iota
	// rowMore lists more sessions of its project, and rowBegin begins the first
	// one.
	rowMore
	rowBegin
)

type sideRow struct {
	kind    rowKind
	project agentsapi.WorkspaceID
	// heading is what the project is called.
	heading string
	session agentsapi.SessionID
	title   string
	// when is the time it changed last, told where nothing else is.
	when  string
	state agentsapi.State
}

// stateLooks are the message and the class of the states worth a word.
var stateLooks = map[agentsapi.State]struct{ message, class string }{
	agentsapi.StateWorks:  {"agents-works", "agents-works"},
	agentsapi.StateWaits:  {"agents-waits", "agents-waits"},
	agentsapi.StateFailed: {"agents-failed", "agents-failed"},
}

// status is what the row says at its end, and the class of it.
func (r sideRow) status() (text, class string) {
	if look, ok := stateLooks[r.state]; ok {
		return locale.T().Get(look.message), look.class
	}
	return r.when, css.DimLabel
}

type sidebar struct {
	c      *Client
	root   *widget.Box
	list   *widget.ListBox
	rows   []sideRow
	scroll *widget.Scroll
	empty  *widget.Box
	// says is what empty does.
	says   says
	hide   *widget.Button
	search *widget.SearchEntry
	lost   *widget.Label

	// words are those that are searched for, "" for none, and found the
	// sessions that have them, nil until there was an answer.
	words string
	found []agentsapi.Session
	// gen counts the searches, so that an answer to one that was left is
	// dropped.
	gen int
	// telling is set while the list is told what is selected, rather than tells
	// it.
	telling bool
}

func newSidebar(c *Client) *sidebar {
	cfg, t := c.cfg, locale.T()
	s := &sidebar{c: c, list: widget.NewListBox()}
	s.list.RemoveClass(css.BoxedList)
	s.list.SetSeparators(false)
	s.list.AddClass("agents-sessions")
	s.list.SetAccessibleName(t.Get("agents-sessions"))
	s.list.SetSelectionMode(widget.SelectionSingle)
	s.list.SetHeaderFunc(s.header)
	s.list.OnSelectionChanged = func(rows []int) {
		if s.telling || len(rows) == 0 || rows[0] >= len(s.rows) {
			return
		}
		if r := s.rows[rows[0]]; r.kind == rowSession {
			c.Open(r.session)
		}
	}
	s.list.OnActivate = s.activate
	s.scroll = widget.NewScroll(sessionList{widget.NewBox(widget.Column, 0, 0).Append(s.list, true)})
	s.scroll.VerticalOnly, s.scroll.FillX, s.scroll.FillY, s.scroll.ShowBars, s.scroll.Overlay = true, true, true, true, true
	s.empty = widget.NewBox(widget.Column, 0, 0)

	s.hide = c.iconButton(sidebarAction)
	title := widget.NewLabel(cfg.Face(styling.Title), t.Get("agents-title"), 0)
	title.AddClass("agents-title")
	title.SetEllipsize(widget.EllipsizeEnd)
	bar := c.toolbar()
	bar.AppendAligned(title, true, widget.AlignCenter)
	bar.AppendAligned(c.iconButton(projectAction), false, widget.AlignCenter)
	bar.AppendAligned(s.hide, false, widget.AlignCenter)

	begin := widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), newAction.Title(t), 0), 0, 0)
	begin.AddClass(css.Secondary)
	begin.SetTooltip(newAction.Tooltip(t))
	begin.SetFocusOnClick(false)
	begin.OnClick = c.Begin
	s.search = widget.NewSearchEntry(cfg.Face(styling.Body), t.Get("agents-search"))
	s.search.SetAccessibleName(t.Get("agents-search"))
	s.search.SetTooltip(searchAction.Tooltip(t))
	s.search.OnSearchChanged = s.find
	top := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), 0)
	pad := cfg.Space(tokens.SpaceSM)
	top.SetPadding(render.Insets{Top: pad, Right: pad, Bottom: pad, Left: pad})
	top.Append(begin, false)
	top.Append(&searchField{Box: widget.NewBox(widget.Row, 0, 0).Append(s.search, true), s: s}, false)

	s.lost = widget.NewLabel(cfg.Face(styling.Caption), t.Get("agents-lost"), 0)
	s.lost.SetWrap(true)
	s.lost.AddClass("agents-lost", css.Caption, css.DimLabel)
	s.root = widget.NewBox(widget.Column, 0, 0)
	s.root.AddClass("agents-sidebar")
	s.root.SetSizeRequest(cfg.Px(leastSidebarW), 0)
	s.root.Append(bar, false)
	s.root.Append(top, false)
	s.root.Append(s.scroll, true)
	s.root.Append(s.empty, true)
	s.root.Append(s.lost, false)
	s.settle()
	return s
}

// sessionList leaves the keys with Alt to the window, whose shortcuts go from
// session to session wherever the keyboard is.
type sessionList struct{ *widget.Box }

// InterceptKey implements widget.KeyInterceptor.
func (sessionList) InterceptKey(_ widget.Widget, _ widget.KeyAction, mods widget.Mods) bool {
	return mods&widget.ModAlt != 0
}

// searchField goes from the search to what it found by the keys that would.
type searchField struct {
	*widget.Box
	s *sidebar
}

// InterceptKey implements widget.KeyInterceptor.
func (f *searchField) InterceptKey(_ widget.Widget, a widget.KeyAction, _ widget.Mods) bool {
	if a != widget.KeyDown && a != widget.KeyEnter {
		return false
	}
	if len(f.s.rows) > 0 {
		if f.s.list.Selected() < 0 {
			f.s.list.Select(0)
		}
		f.s.c.focus(f.s.list)
	}
	return true
}

// header is the project of the rows from r on.
func (s *sidebar) header(r *widget.ListBoxRow) widget.Widget {
	i := r.Index()
	if i < 0 || i >= len(s.rows) || i > 0 && s.rows[i-1].project == s.rows[i].project {
		return nil
	}
	cfg, row := s.c.cfg, s.rows[i]
	name := widget.NewLabel(cfg.Face(styling.Caption), row.heading, 0)
	name.SetEllipsize(widget.EllipsizeEnd)
	name.AddClass(css.CaptionHeading, css.DimLabel)
	line := widget.NewBox(widget.Row, 0, 0)
	line.AddClass("agents-project")
	line.AppendAligned(name, true, widget.AlignCenter)
	if p := s.c.projects.of(row.project); p != nil {
		name.SetTooltip(p.Root)
		begin := widget.NewButton(cfg.Icon(symbolic.Plus), 0, 0)
		begin.AddClass(css.Ghost, css.Icon, css.Small)
		what := locale.T().Get("agents-new-in", i18n.Str("project", row.heading))
		begin.SetTooltip(what)
		begin.SetAccessibleName(what)
		begin.SetFocusOnClick(false)
		begin.OnClick = func() { s.c.begin(row.project) }
		line.AppendAligned(begin, false, widget.AlignCenter)
	}
	return line
}

func titleOf(s agentsapi.Session) string {
	if s.Title == "" {
		return locale.T().Get("agents-untitled")
	}
	return s.Title
}

func (s *sidebar) sessionRow(in *project, one agentsapi.Session) sideRow {
	projects := &s.c.projects
	return sideRow{
		project: in.ID, heading: projects.name(in), session: one.ID, title: titleOf(one), state: projects.activity.Of(one),
		when: shelllocale.Desktop().Recent(one.Updated.In(s.c.cfg.Zone), s.c.cfg.now()),
	}
}

func (s *sidebar) wanted() []sideRow {
	projects := &s.c.projects
	var rows []sideRow
	if s.words != "" {
		for _, p := range projects.all {
			for _, one := range s.found {
				if one.Workspace != p.ID {
					continue
				}
				if now, ok := projects.session(one.ID); ok {
					one = now
				}
				rows = append(rows, s.sessionRow(p, one))
			}
		}
		return rows
	}
	for _, p := range projects.all {
		for _, one := range p.listed() {
			rows = append(rows, s.sessionRow(p, one))
		}
		switch {
		case len(p.sessions) == 0 && !p.more:
			rows = append(rows, sideRow{kind: rowBegin, project: p.ID, heading: projects.name(p), title: locale.T().Get("agents-first")})
		case p.unlisted():
			rows = append(rows, sideRow{kind: rowMore, project: p.ID, heading: projects.name(p), title: locale.T().Get("agents-more")})
		}
	}
	return rows
}

// refresh shows the projects and their sessions as they are now.
func (s *sidebar) refresh() {
	s.lost.SetVisible(s.c.lost != nil && s.c.read)
	rows := s.wanted()
	if !slices.Equal(rows, s.rows) {
		s.telling = true
		for i := range slices.Backward(s.rows) {
			s.list.RemoveAt(i)
		}
		s.rows = rows
		for _, r := range rows {
			s.list.Append(s.row(r))
		}
		s.list.InvalidateHeaders()
		s.telling = false
		s.mark()
	}
	s.settle()
}

// mark shows which session is shown.
func (s *sidebar) mark() {
	at := slices.IndexFunc(s.rows, func(r sideRow) bool { return r.kind == rowSession && r.session == s.c.open() })
	if at == s.list.Selected() {
		return
	}
	s.telling = true
	defer func() { s.telling = false }()
	if at < 0 {
		s.list.UnselectAll()
		return
	}
	s.list.Select(at)
}

func (s *sidebar) row(r sideRow) widget.Widget {
	cfg := s.c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("agents-session")
	pad, side := cfg.Space(tokens.SpaceXS), cfg.Space(tokens.SpaceSM)
	line.SetPadding(render.Insets{Top: pad, Bottom: pad, Left: side, Right: side})
	title := widget.NewLabel(cfg.Face(styling.Body), r.title, 0)
	title.SetEllipsize(widget.EllipsizeEnd)
	line.AppendAligned(title, true, widget.AlignCenter)
	if r.kind != rowSession {
		title.AddClass(css.DimLabel)
		line.SetAccessibleName(r.title + ", " + r.heading)
		return line
	}
	text, class := r.status()
	status := widget.NewLabel(cfg.Face(styling.Caption), text, 0)
	status.AddClass(css.Caption, css.Numeric, class)
	line.AppendAligned(status, false, widget.AlignCenter)
	line.SetAccessibleName(strings.Join([]string{r.title, text, r.heading}, ", "))
	return line
}

func (s *sidebar) activate(i int) {
	if i >= len(s.rows) {
		return
	}
	switch r := s.rows[i]; r.kind {
	case rowSession:
		s.c.turnTo(r.session)
	case rowMore:
		s.c.more(r.project)
	case rowBegin:
		s.c.begin(r.project)
	}
}

// step shows the session so many rows on.
func (s *sidebar) step(by int) {
	for i := s.list.Selected() + by; i >= 0 && i < len(s.rows); i += by {
		if s.rows[i].kind == rowSession {
			s.list.Select(i)
			return
		}
	}
}

func (s *sidebar) find(words string) {
	if words = strings.TrimSpace(words); words == s.words {
		return
	}
	s.words, s.found = words, nil
	s.gen++
	if words == "" {
		s.refresh()
		return
	}
	gen := s.gen
	ask(s.c, func(ctx context.Context) ([]agentsapi.Session, error) {
		return s.c.cfg.Service.Sessions(ctx, agentsapi.ListSessions{Title: words, Limit: foundSessions})
	}, func(found []agentsapi.Session, err error) {
		if gen != s.gen {
			return
		}
		if err != nil {
			s.c.failed("agents-read-failed", err, func() {
				s.words = ""
				s.find(words)
			})
			return
		}
		s.found = append([]agentsapi.Session{}, found...)
		s.refresh()
	})
}

func (s *sidebar) clearSearch() {
	s.search.SetText("")
	s.find("")
}

// says is what stands where no session is listed.
type says uint8

const (
	saysNothing says = iota
	saysNoProjects
	saysNothingFound
	saysLost
)

func (s *sidebar) state() says {
	switch {
	case len(s.rows) > 0:
	case s.words != "":
		if s.found != nil {
			return saysNothingFound
		}
	case s.c.read:
		return saysNoProjects
	case s.c.lost != nil:
		return saysLost
	}
	return saysNothing
}

func (s *sidebar) settle() {
	s.scroll.SetVisible(len(s.rows) > 0)
	s.empty.SetVisible(len(s.rows) == 0)
	now := s.state()
	if now == s.says {
		return
	}
	s.says = now
	s.empty.Clear()
	t, face := locale.T(), s.c.cfg.Face(styling.Body)
	switch now {
	case saysNothing:
	case saysNoProjects:
		s.empty.Append(widgets.EmptyState(face, symbolic.Folder, t.Get("agents-no-projects"), ""), true)
	case saysNothingFound:
		s.empty.Append(widgets.EmptyState(face, symbolic.Search, t.Get("agents-nothing-found"), t.Get("agents-nothing-found-detail")), true)
	case saysLost:
		s.empty.Append(widgets.EmptyState(face, symbolic.Folder, t.Get("agents-read-failed"), t.Get("agents-lost")), true)
	}
}
