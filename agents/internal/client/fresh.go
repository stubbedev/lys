package client

import (
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/agents/internal/desk"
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

// recentSessions is how many sessions a new one offers to go on with, and
// offeredProjects how many projects a window without a session.
const (
	recentSessions  = 3
	offeredProjects = 5
)

// fresh is what stands around the field while nothing was said in a session: a
// question over it, and the project, whether in a copy of it, and the latest
// sessions under it.
type fresh struct {
	c          *Client
	head, foot *widget.Box
	asks       *widget.Label
	project    *widget.Button
	name       *widget.Label
	place      *place
	recent     *widget.Box
	// listed are the sessions that recent has.
	listed []agentsapi.Session
}

func newFresh(c *Client) *fresh {
	cfg := c.cfg
	f := &fresh{c: c, asks: c.paragraph(styling.Title, "", css.Title2), name: c.label(styling.Caption, "", css.Caption)}
	f.asks.SetAlignment(render.AlignCenter)
	f.head = widget.NewBox(widget.Column, 0, 0)
	side := cfg.Space(tokens.SpaceLG)
	f.head.SetPadding(render.Insets{Left: side, Right: side, Bottom: cfg.Space(tokens.SpaceMD)})
	f.head.Append(widget.NewBox(widget.Column, 0, 0), true)
	f.head.Append(f.asks, false)

	inside := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	inside.AppendAligned(cfg.Icon(symbolic.Folder), false, widget.AlignCenter)
	inside.AppendAligned(f.name, false, widget.AlignCenter)
	inside.AppendAligned(cfg.Icon(symbolic.ChevronDown), false, widget.AlignCenter)
	f.project = widget.NewButton(inside, 0, 0)
	f.project.AddClass("agents-chip", css.Ghost, css.Small)
	f.project.SetFocusOnClick(false)
	f.project.OnClick = func() {
		widget.OpenMenu(f.project, f.project, cfg.Face(styling.Body), f.projects(), widget.MenuOptions{Gap: widget.PopoverGap()})
	}
	f.recent = widget.NewBox(widget.Column, 0, 0)
	under := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceLG), 0)
	f.place = newPlace(c)
	where := widget.NewWrapBox(cfg.Space(tokens.SpaceXS), 0, widget.JustifyStart)
	where.Append(f.project)
	where.Append(f.place.root)
	under.Append(where, false)
	under.Append(f.recent, false)
	f.foot = widget.NewBox(widget.Column, 0, 0)
	f.foot.SetPadding(render.Insets{Left: side, Right: side})
	f.foot.Append(widget.NewClamp(cfg.Px(readingW), under), false)
	f.show(false)
	return f
}

// show shows them, or not.
func (f *fresh) show(on bool) {
	f.head.SetVisible(on)
	f.foot.SetVisible(on)
}

// refresh tells of the project of the session s, and of the sessions there are
// now.
func (f *fresh) refresh(s agentsapi.Session) {
	in := f.c.projects.Of(s.Workspace)
	if in == nil {
		return
	}
	t, name := locale.T(), f.c.projects.Name(in)
	f.asks.SetText(t.Get("agents-new-ask", i18n.Str("project", name)))
	f.name.SetText(name)
	f.project.SetAccessibleName(t.Get("agents-new-project", i18n.Str("project", name)))
	f.project.SetTooltip(in.Root)
	f.place.refresh(s, name)
	latest := f.c.projects.Recent(s.ID, recentSessions)
	if slices.EqualFunc(latest, f.listed, func(a, b agentsapi.Session) bool {
		return a.ID == b.ID && a.Title == b.Title && a.Updated.Equal(b.Updated)
	}) {
		return
	}
	f.listed = latest
	f.recent.Clear()
	if len(latest) == 0 {
		return
	}
	heading := f.c.label(styling.Caption, t.Get("agents-recent"), css.Caption, css.DimLabel, "agents-recent")
	f.recent.Append(heading, false)
	for _, one := range latest {
		f.recent.Append(f.row(one), false)
	}
}

// row goes on with a session.
func (f *fresh) row(one agentsapi.Session) widget.Widget {
	c := f.c
	project := ""
	if in := c.projects.Of(one.Workspace); in != nil {
		project = c.projects.Name(in)
	}
	when := shelllocale.Desktop().RecentShort(one.Updated.In(c.cfg.Zone), c.cfg.now())
	title := c.label(styling.Body, desk.Title(one))
	title.SetEllipsize(widget.EllipsizeEnd)
	line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceMD), 0)
	line.AppendAligned(title, true, widget.AlignCenter)
	line.AppendAligned(c.label(styling.Caption, project, css.Caption, css.DimLabel), false, widget.AlignCenter)
	line.AppendAligned(c.label(styling.Caption, when, css.Caption, css.DimLabel, css.Numeric), false, widget.AlignCenter)
	b := widget.NewButton(line, 0, 0)
	b.AddClass("agents-place", css.Ghost)
	b.SetAccessibleName(desk.Title(one) + ", " + project + ", " + when)
	b.OnClick = func() { c.turnTo(one.ID) }
	return b
}

// projects are those to begin in instead, with what is written going along.
func (f *fresh) projects() []widget.MenuItem {
	var items []widget.MenuItem
	for _, p := range f.c.projects.All {
		items = append(items, widget.MenuItem{Label: f.c.projects.Name(p), OnClick: func() {
			f.c.page.talk.composer.moves = true
			f.c.begin(p.ID)
		}})
	}
	return append(items, widget.MenuSeparator(), widget.MenuItem{Label: projectAction.Title(locale.T()), OnClick: f.c.chooseProject})
}

// projectList is buttons that begin a session in the projects there are, those
// worked in last first; nil without any.
func (c *Client) projectList() widget.Widget {
	if len(c.projects.All) == 0 {
		return nil
	}
	list := widget.NewBox(widget.Column, 0, 0)
	for _, p := range c.projects.LatestFirst(offeredProjects) {
		name := c.projects.Name(p)
		line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceSM), 0)
		line.AppendAligned(c.cfg.Icon(symbolic.Folder), false, widget.AlignCenter)
		line.AppendAligned(c.label(styling.Body, name), true, widget.AlignCenter)
		b := widget.NewButton(line, 0, 0)
		b.AddClass("agents-place", css.Ghost)
		b.SetAccessibleName(locale.T().Get("agents-new-in", i18n.Str("project", name)))
		b.SetTooltip(p.Root)
		b.OnClick = func() { c.begin(p.ID) }
		list.Append(b, false)
	}
	return widgets.Center(list)
}
