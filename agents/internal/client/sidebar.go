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
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/places"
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
	// rowTrash is the place of the deleted sessions, of no project.
	rowTrash
)

// rowKey is what a row is about, with no session but for a rowSession.
type rowKey struct {
	kind    rowKind
	project agentsapi.WorkspaceID
	session agentsapi.SessionID
}

type sideRow = places.Row[rowKey]

var trashKey = rowKey{kind: rowTrash}

// stateLooks are what stands for a state that is worth telling, and the message
// that says it.
var stateLooks = map[agentsapi.State]struct {
	message string
	sign    places.Sign
	mark    string
}{
	agentsapi.StateWorks:  {message: "agents-works", sign: places.SignBusy},
	agentsapi.StateWaits:  {message: "agents-waits", sign: places.SignNews},
	agentsapi.StateFailed: {message: "agents-failed", mark: symbolic.AlertTriangle},
}

type sidebar struct {
	*places.Places[rowKey]
	c     *Client
	root  *widget.Box
	empty *widget.Box
	// says is what empty does.
	says   says
	search *widget.SearchEntry
	lost   *widget.Label

	// words are those that are searched for, "" for none, and found the
	// sessions that have them, nil until there was an answer.
	words string
	found []agentsapi.Session
	// gen counts the searches, so that an answer to one that was left is
	// dropped.
	gen int
	// renaming is the session whose title is written in the list, "" for none.
	renaming agentsapi.SessionID
}

func newSidebar(c *Client) *sidebar {
	cfg, t := c.cfg, locale.T()
	s := &sidebar{c: c}
	s.Places = places.New(places.Config[rowKey]{
		Metrics: cfg.Metrics, Name: t.Get("agents-sessions"),
		Show: func(k rowKey) {
			switch k.kind {
			case rowSession:
				c.Open(k.session)
			case rowTrash:
				c.openTrash()
			case rowMore, rowBegin:
			}
		},
		Activate: func() {
			if at := s.List.Selected(); at >= 0 {
				s.activate(s.Rows()[at].Key)
			}
		},
		Head: s.head, Edit: s.titleEntry,
		Menu: func(at widget.Widget) []widget.MenuItem {
			return keymap.Items(t, c, at, []action{newAction}, []action{renameAction, deleteAction, backAction, forthAction}, []action{allowedAction, reviewAction})
		},
		Takes: func(rowKey, []string) string { return "" },
	})
	s.List.SetSelectionMode(widget.SelectionSingle)
	s.empty = widget.NewBox(widget.Column, 0, 0)

	s.search = widget.NewSearchEntry(cfg.Face(styling.Body), t.Get("agents-search"))
	s.search.SetAccessibleName(t.Get("agents-search"))
	s.search.SetTooltip(searchAction.Tooltip(t))
	s.search.AddClass("agents-search")
	s.search.OnSearchChanged = s.find
	top := widget.NewBox(widget.Column, 0, 0)
	pad := cfg.Space(tokens.SpaceSM)
	top.SetPadding(render.Insets{Top: pad, Right: pad, Left: pad})
	top.Append(c.placeButton(newAction), false)
	top.Append(c.placeButton(projectAction), false)
	top.Append(&searchField{Box: widget.NewBox(widget.Row, 0, 0).Append(s.search, true), s: s}, false)

	s.lost = widget.NewLabel(cfg.Face(styling.Caption), t.Get("agents-lost"), 0)
	s.lost.SetWrap(true)
	s.lost.AddClass("agents-lost", css.Caption, css.DimLabel)
	s.root = widget.NewBox(widget.Column, 0, 0)
	s.root.Append(top, false)
	s.root.Append(sessionList{s.Root}, true)
	s.root.Append(s.empty, true)
	s.root.Append(s.lost, false)
	s.settle()
	return s
}

// placeButton does a over the places, looking like one of them, with its key at
// the end.
func (c *Client) placeButton(a action) *widget.Button {
	t := locale.T()
	line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(c.cfg.Icon(a.Icon), false, widget.AlignCenter)
	line.AppendAligned(c.label(styling.Body, a.Title(t)), true, widget.AlignCenter)
	line.AppendAligned(c.label(styling.Caption, a.Keys[0].Label(), css.Caption, "agents-key"), false, widget.AlignCenter)
	b := widget.NewButton(line, 0, 0)
	b.AddClass("agents-place", css.Ghost)
	b.SetAccessibleName(a.Title(t))
	b.SetTooltip(a.Tooltip(t))
	b.SetFocusOnClick(false)
	b.OnClick = func() { a.Run(c, b) }
	return b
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
	if len(f.s.Rows()) > 0 {
		if f.s.List.Selected() < 0 {
			f.s.List.Select(0)
		}
		f.s.c.focus(f.s.List)
	}
	return true
}

// head is the heading of a project, with a button for a session in it.
func (s *sidebar) head(first rowKey, line *widget.Box) widget.Widget {
	p := s.c.projects.of(first.project)
	if p == nil {
		return line
	}
	line.SetTooltip(p.Root)
	begin := widget.NewButton(s.c.cfg.Icon(symbolic.Plus), 0, 0)
	begin.AddClass(css.Ghost, css.Icon, css.Small)
	what := locale.T().Get("agents-new-in", i18n.Str("project", s.c.projects.name(p)))
	begin.SetTooltip(what)
	begin.SetAccessibleName(what)
	begin.SetFocusOnClick(false)
	begin.OnClick = func() { s.c.begin(p.ID) }
	line.AppendAligned(begin, false, widget.AlignCenter)
	line.InsertAligned(0, s.c.cfg.Icon(symbolic.Folder), false, widget.AlignCenter)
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
	r := sideRow{
		Key: rowKey{kind: rowSession, project: in.ID, session: one.ID}, Heading: projects.name(in), Title: titleOf(one),
		Under: true, Edits: one.ID == s.renaming, Said: projects.name(in),
	}
	if look, ok := stateLooks[projects.activity.Of(one)]; ok {
		r.Why, r.Sign, r.Mark = locale.T().Get(look.message), look.sign, look.mark
	} else {
		r.Count = shelllocale.Desktop().Recent(one.Updated.In(s.c.cfg.Zone), s.c.cfg.now())
		r.Said = r.Count + ", " + r.Said
	}
	return r
}

// deedRow is a row that does something about a project.
func (s *sidebar) deedRow(in *project, kind rowKind, title string) sideRow {
	name := s.c.projects.name(in)
	return sideRow{Key: rowKey{kind: kind, project: in.ID}, Heading: name, Said: name, Title: title, Quiet: true, Under: true}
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
			rows = append(rows, s.deedRow(p, rowBegin, locale.T().Get("agents-first")))
		case p.unlisted():
			rows = append(rows, s.deedRow(p, rowMore, locale.T().Get("agents-more")))
		}
	}
	if n := len(projects.deleted); n > 0 {
		rows = append(rows, sideRow{Key: trashKey, Icon: symbolic.Delete, Title: locale.T().Get(trashMessage), Count: locale.T().Integer(int64(n))})
	}
	return rows
}

// refresh shows the projects and their sessions as they are now, once no title
// is being written.
func (s *sidebar) refresh() {
	s.lost.SetVisible(s.c.lost != nil && s.c.read)
	if s.renaming == "" {
		s.list()
	}
}

func (s *sidebar) list() {
	if s.Become(s.wanted()) {
		s.mark()
	}
	s.settle()
}

// at is the row of a session, false for one that is not listed.
func (s *sidebar) at(id agentsapi.SessionID) (sideRow, bool) {
	rows := s.Rows()
	i := slices.IndexFunc(rows, func(r sideRow) bool { return r.Key.kind == rowSession && r.Key.session == id })
	if i < 0 {
		return sideRow{}, false
	}
	return rows[i], true
}

// mark shows which session is shown.
func (s *sidebar) mark() {
	if s.c.trash && s.Mark(trashKey) {
		return
	}
	if r, listed := s.at(s.c.open()); listed {
		s.Mark(r.Key)
	} else {
		s.Unmark()
	}
}

func (s *sidebar) activate(k rowKey) {
	switch k.kind {
	case rowSession:
		s.c.turnTo(k.session)
	case rowMore:
		s.c.more(k.project)
	case rowBegin:
		s.c.begin(k.project)
	case rowTrash:
		s.c.panes.CloseSidebar()
		s.c.page.takeKeyboard()
	}
}

// step shows the session so many rows on.
func (s *sidebar) step(by int) {
	rows := s.Rows()
	for i := s.List.Selected() + by; i >= 0 && i < len(rows); i += by {
		if rows[i].Key.kind == rowSession {
			s.List.Select(i)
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
	saysNothingFound
	saysLost
)

func (s *sidebar) state() says {
	switch {
	case len(s.Rows()) > 0:
	case s.words != "":
		if s.found != nil {
			return saysNothingFound
		}
	case !s.c.read && s.c.lost != nil:
		return saysLost
	}
	return saysNothing
}

func (s *sidebar) settle() {
	s.Root.SetVisible(len(s.Rows()) > 0)
	s.empty.SetVisible(len(s.Rows()) == 0)
	now := s.state()
	if now == s.says {
		return
	}
	s.says = now
	s.empty.Clear()
	t, face := locale.T(), s.c.cfg.Face(styling.Body)
	switch now {
	case saysNothing:
	case saysNothingFound:
		s.empty.Append(widgets.EmptyState(face, symbolic.Search, t.Get("agents-nothing-found"), t.Get("agents-nothing-found-detail")), true)
	case saysLost:
		s.empty.Append(widgets.EmptyState(face, symbolic.Folder, t.Get("agents-read-failed"), t.Get("agents-lost")), true)
	}
}
