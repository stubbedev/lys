package client

import (
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// page is the session that is shown, or what there is to do without one.
type page struct {
	c       *Client
	root    *widget.Box
	side    *widget.Button
	title   *widget.Label
	project *widget.Label
	says    pageSays
	talk    *conversation
	trash   *trash
	empty   *widget.Box
	next    *widget.Button
}

// pageSays is what a page without a session says.
type pageSays uint8

const (
	pageSaysNothing pageSays = iota
	pageSaysNoProjects
	pageSaysNoSession
)

func newPage(c *Client) *page {
	cfg := c.cfg
	p := &page{c: c, side: c.iconButton(sidebarAction), talk: newConversation(c), trash: newTrash(c)}
	p.title = widget.NewLabel(cfg.Face(styling.Title), "", 0)
	p.title.AddClass("agents-title", "pane-title")
	p.title.SetEllipsize(widget.EllipsizeEnd)
	p.project = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	p.project.AddClass("agents-place", css.Caption, css.DimLabel)
	bar := c.toolbar()
	bar.AppendAligned(p.side, false, widget.AlignCenter)
	bar.AppendAligned(p.title, true, widget.AlignCenter)
	bar.AppendAligned(p.project, false, widget.AlignCenter)
	p.empty = widget.NewBox(widget.Column, 0, 0)
	p.empty.SetVisible(false)
	p.root = widget.NewBox(widget.Column, 0, 0)
	p.root.AddClass("agents-page")
	p.root.Append(bar, false)
	p.root.Append(p.empty, true)
	p.root.Append(p.talk.root, true)
	p.root.Append(p.trash.root, true)
	return p
}

// show shows a session, "" for none.
func (p *page) show(id agentsapi.SessionID) {
	p.talk.show(id)
	p.refresh()
}

// session is the session that is shown. It may be older than those that the
// sidebar lists.
func (p *page) session() (agentsapi.Session, bool) {
	if s, ok := p.c.projects.session(p.c.open()); ok {
		return s, true
	}
	if shown := p.talk.shown; shown != nil {
		return shown.Session, true
	}
	return agentsapi.Session{}, false
}

// refresh shows what the window knows of the session now.
func (p *page) refresh() {
	projects := &p.c.projects
	s, ok := p.session()
	title, project := "", ""
	if ok {
		title = titleOf(s)
		if in := projects.of(s.Workspace); in != nil {
			project = projects.name(in)
		}
	}
	if p.c.trash {
		title = locale.T().Get(trashMessage)
	}
	p.trash.show(p.c.trash)
	p.title.SetText(title)
	p.project.SetText(project)
	name := locale.T().Get("agents-title")
	if title != "" {
		name = title + " – " + name
	}
	p.c.cfg.Host.SetTitle(name)
	switch {
	case p.c.open() != "" || p.c.trash || !p.c.read:
		p.say(pageSaysNothing)
	case len(projects.all) == 0:
		p.say(pageSaysNoProjects)
	default:
		p.say(pageSaysNoSession)
	}
}

func (p *page) say(now pageSays) {
	if now == p.says {
		return
	}
	p.says, p.next = now, nil
	p.empty.Clear()
	p.empty.SetVisible(now != pageSaysNothing)
	t, face := locale.T(), p.c.cfg.Face(styling.Body)
	var state *widget.StatusPage
	var name string
	var do func()
	switch now {
	case pageSaysNothing:
		return
	case pageSaysNoProjects:
		name, do = openProjectName, p.c.chooseProject
		state = widgets.EmptyState(face, symbolic.FolderOpen, t.Get("agents-no-project-open"), t.Get("agents-no-project-open-detail"))
	case pageSaysNoSession:
		name, do = newName, p.c.Begin
		state = widgets.EmptyState(face, symbolic.SquarePen, t.Get("agents-none-open"), t.Get("agents-none-open-detail", i18n.Str("key", newKeys[0].Label())))
	}
	p.next = widget.NewButton(widget.NewLabel(face, t.Get(name), 0), 0, 0)
	p.next.AddClass(css.SuggestedAction)
	p.next.OnClick = do
	state.SetChild(p.next)
	p.empty.Append(state, true)
}

// takeKeyboard has the keyboard in the session, or on what there is to do
// without one.
func (p *page) takeKeyboard() {
	if p.next != nil {
		p.c.focus(p.next)
		return
	}
	if p.c.trash && p.trash.first != nil {
		p.c.focus(p.trash.first)
		return
	}
	if p.c.open() == "" {
		p.c.focus(p.c.side.List)
		return
	}
	p.talk.takeKeyboard()
}
