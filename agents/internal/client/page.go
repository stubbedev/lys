package client

import (
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// page is the session that is shown, or what there is to do without one.
type page struct {
	c    *Client
	root *widget.Box
	body *widget.Box
	side *widget.Button
	// where is the project and the title of the session, each a button.
	where   *widget.Box
	project *widget.Button
	title   *widget.Button
	// copy is the copy that the session works in, by its branch.
	copy   *widget.Button
	branch *widget.Label
	// named are the words of the two.
	named   struct{ project, title *widget.Label }
	changed *changed
	more    *widget.Button
	says    pageSays
	talk    *conversation
	trash   *trash
	empty   *widget.Box
	next    *widget.Button
}

// besideW is the widest page, in pixels at scale 1, without room for the changes
// beside the conversation.
const besideW = 640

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
	t := locale.T()
	p.named.project, p.named.title = c.label(styling.Body, "", css.DimLabel), c.label(styling.Body, "")
	p.named.title.SetEllipsize(widget.EllipsizeEnd)
	inside := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	inside.AppendAligned(cfg.Icon(symbolic.Folder), false, widget.AlignCenter)
	inside.AppendAligned(p.named.project, false, widget.AlignCenter)
	crumb := func(content widget.Widget, do func(at *widget.Button)) *widget.Button {
		b := widget.NewButton(content, 0, 0)
		b.AddClass("agents-crumb", css.Ghost, css.Small)
		b.SetFocusOnClick(false)
		b.OnClick = func() { do(b) }
		return b
	}
	p.project = crumb(inside, func(at *widget.Button) {
		widget.OpenMenu(at, at, cfg.Face(styling.Body), keymap.Items(t, c, at, projectActions...), widget.MenuOptions{Gap: widget.PopoverGap()})
	})
	p.title = crumb(p.named.title, func(*widget.Button) { c.rename() })
	p.branch = c.label(styling.Caption, "", css.Caption, css.DimLabel)
	copied := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	copied.AppendAligned(cfg.Icon(symbolic.GitBranch), false, widget.AlignCenter)
	copied.AppendAligned(p.branch, false, widget.AlignCenter)
	p.copy = crumb(copied, func(at *widget.Button) {
		widget.OpenMenu(at, at, cfg.Face(styling.Body), keymap.Items(t, c, at, copyActions...), widget.MenuOptions{Gap: widget.PopoverGap()})
	})
	p.where = widget.NewBox(widget.Row, 0, 0)
	p.where.AppendAligned(p.project, false, widget.AlignCenter)
	p.where.AppendAligned(c.label(styling.Body, "/", css.DimLabel), false, widget.AlignCenter)
	p.where.AppendAligned(p.title, false, widget.AlignCenter)
	p.where.AppendAligned(p.copy, false, widget.AlignCenter)
	p.changed = newChanged(c)
	p.more = keymap.MenuButton(cfg.Metrics, symbolic.Ellipsis, t.Get("agents-more-actions"), keymap.ItemsAt(t, c, sessionActions...))
	bar := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), cfg.Space(tokens.SpaceSM))
	bar.AddClass(css.Toolbar)
	bar.AppendAligned(p.side, false, widget.AlignCenter)
	bar.AppendAligned(p.where, false, widget.AlignCenter)
	bar.Append(widget.NewBox(widget.Row, 0, 0), true)
	bar.AppendAligned(p.changed.button, false, widget.AlignCenter)
	bar.AppendAligned(p.more, false, widget.AlignCenter)
	p.empty = widget.NewBox(widget.Column, 0, 0)
	p.empty.SetVisible(false)
	main := widget.NewBox(widget.Column, 0, 0)
	main.Append(bar, false)
	main.Append(p.empty, true)
	main.Append(p.talk.root, true)
	main.Append(p.trash.root, true)
	p.body = widget.NewBox(widget.Row, 0, 0)
	p.body.AddClass("agents-page")
	p.body.Append(main, true)
	p.body.Append(p.changed.panel, false)
	p.changed.beside = main
	bin := widget.NewBreakpointBin(p.body)
	bin.Add(widget.Breakpoint{Max: cfg.Px(besideW), Apply: func() { p.aside(true) }, Unapply: func() { p.aside(false) }})
	p.root = widget.NewBox(widget.Column, 0, 0).Append(bin, true)
	return p
}

// aside has the panel of the changes alone in the page where there is no room
// beside the conversation.
func (p *page) aside(alone bool) {
	p.body.Remove(p.changed.panel)
	p.body.Append(p.changed.panel, alone)
	p.changed.alone = alone
	p.branch.SetVisible(!alone)
	p.changed.place()
}

// show shows a session, "" for none.
func (p *page) show(id agentsapi.SessionID) {
	p.talk.show(id)
	p.refresh()
}

// session is the session that is shown. It may be older than those that the
// sidebar lists.
func (p *page) session() (agentsapi.Session, bool) {
	if s, ok := p.c.projects.Session(p.c.open()); ok {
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
		title = desk.Title(s)
		if in := projects.Of(s.Workspace); in != nil {
			project = projects.Name(in)
		}
	}
	if p.c.trash {
		title = locale.T().Get(trashMessage)
	}
	p.trash.show(p.c.trash)
	p.named.title.SetText(title)
	p.named.project.SetText(project)
	p.where.SetVisible(title != "")
	p.project.SetVisible(project != "")
	p.project.SetAccessibleName(project)
	p.title.SetAccessibleName(title)
	p.title.SetTooltip(renameAction.Tooltip(locale.T()))
	p.more.SetVisible(ok)
	p.copy.SetVisible(s.Worktree != nil)
	if w := s.Worktree; w != nil {
		p.branch.SetText(w.Branch)
		p.copy.SetAccessibleName(locale.T().Get("agents-copy-on", i18n.Str("branch", w.Branch)))
		p.copy.SetTooltip(xdg.CollapseHome(w.Path, p.c.cfg.Home))
	}
	p.changed.become(p.talk.shown)
	if ok {
		if p.talk.fresh.head.Visible() {
			p.talk.fresh.refresh(s)
		}
		p.talk.composer.invite()
	}
	name := locale.T().Get("agents-title")
	if title != "" {
		name = title + " – " + name
	}
	p.c.cfg.Host.SetTitle(name)
	switch {
	case p.c.open() != "" || p.c.trash || !p.c.read:
		p.say(pageSaysNothing)
	case len(projects.All) == 0:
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
	var name, icon string
	var do func()
	switch now {
	case pageSaysNothing:
		return
	case pageSaysNoProjects:
		name, icon, do = openProjectName, symbolic.FolderOpen, p.c.chooseProject
		state = widgets.EmptyState(face, icon, t.Get("agents-no-project-open"), t.Get("agents-no-project-open-detail"))
	case pageSaysNoSession:
		name, icon, do = newName, symbolic.SquarePen, p.c.Begin
		state = widgets.EmptyState(face, icon, t.Get("agents-none-open"), t.Get("agents-none-open-detail", i18n.Str("key", newKeys[0].Label())))
	}
	p.next, _ = p.c.answerButton(icon, t.Get(name), do, css.SuggestedAction)
	below := widget.NewBox(widget.Column, p.c.cfg.Space(tokens.SpaceLG), 0)
	below.AppendAligned(p.next, false, widget.AlignCenter)
	if list := p.c.projectList(); list != nil {
		below.AppendAligned(list, false, widget.AlignCenter)
	}
	state.SetChild(below)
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
