package client

import (
	"cmp"

	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
)

// layout is how the window lays its panes out for its width.
type layout int

const (
	// wideLayout has the sidebar beside the session, and narrowLayout over it.
	wideLayout layout = iota
	narrowLayout
)

type panes struct {
	c        *Client
	adaptive *widget.Adaptive
	overlay  *widget.Box
	scrim    *widgets.Scrim
	// overlaid is whether the sidebar shows over the session.
	overlaid bool
}

func newPanes(c *Client) *panes {
	cfg := c.cfg
	p := &panes{c: c}
	side, page := c.side.root, c.page.root
	beside := widget.NewPaned(widget.Row, side, page)
	beside.SetAccessibleName(locale.T().Get("agents-sidebar-width"))
	beside.SetPosition(cfg.Px(cmp.Or(c.remembered.Value().SidebarWidth, sidebarW)))
	beside.OnMoved = func() {
		c.remembered.Change(func(r *Remembered) { r.SidebarWidth = cfg.Unscaled(beside.Position()) })
	}
	p.overlay = widget.NewBox(widget.Column, 0, 0)
	p.overlay.AddClass("agents-sidebar-overlay")
	p.overlay.SetSizeRequest(cfg.Px(sidebarW), 0)
	p.overlay.Append(side, true)
	p.scrim = widgets.NewScrim("agents-sidebar-scrim", p.close)
	over := widget.NewOverlay()
	over.Append(widget.NewBox(widget.Row, 0, 0).Append(page, true))
	over.Append(p.scrim)
	over.AppendAligned(p.overlay, widget.AlignStart, widget.AlignFill)
	p.adaptive = widget.NewAdaptive(p.choose, []widget.Widget{wideLayout: beside, narrowLayout: over}, side, page, p.overlay, p.scrim)
	p.adaptive.SetMinimumWidth(cfg.Px(leastSidebarW))
	p.show(wideLayout)
	return p
}

func (p *panes) showing() layout { return layout(p.adaptive.Showing()) }

// choose lays width out: a layout roomier than the one there is asks for more
// than it needs, so that a width near where that changes keeps what it has.
func (p *panes) choose(showing, width int) int {
	cfg := p.c.cfg
	need := cfg.Px(sidebarW + leastPageW)
	if layout(showing) == narrowLayout {
		need += cfg.Space(tokens.SpaceXL)
	}
	l := narrowLayout
	if width >= need {
		l, p.overlaid = wideLayout, false
	}
	p.show(l)
	return int(l)
}

func (p *panes) sidebarShows() bool {
	if p.showing() == wideLayout {
		return !p.c.remembered.Value().SidebarHidden
	}
	return p.overlaid
}

func (p *panes) show(l layout) {
	c := p.c
	shows := l == wideLayout && !c.remembered.Value().SidebarHidden
	c.side.root.SetVisible(shows || l == narrowLayout)
	c.page.side.SetVisible(!shows)
	p.overlay.SetVisible(p.overlaid)
	p.scrim.SetVisible(p.overlaid)
	for b, message := range map[*widget.Button]string{c.side.hide: "agents-sidebar-hide", c.page.side: "agents-sidebar-show"} {
		b.SetAccessibleName(locale.T().Get(message))
		b.SetTooltip(keymap.Tip(locale.T().Get(message), sidebarKeys))
	}
}

func (p *panes) lay() {
	p.show(p.showing())
	p.adaptive.InvalidateLayout()
}

func (p *panes) showSidebar() {
	if !p.sidebarShows() {
		p.toggle(nil)
	}
}

// toggle shows or hides the sidebar, over the session where there is no room
// beside it.
func (p *panes) toggle(focused widget.Widget) {
	if p.overlaid {
		p.close()
		return
	}
	if p.showing() == narrowLayout {
		p.overlaid = true
		p.lay()
		p.c.focus(p.c.side.list)
		return
	}
	p.c.remembered.Change(func(r *Remembered) { r.SidebarHidden = !r.SidebarHidden })
	p.lay()
	if focused != nil && widget.DescendsFrom(focused, p.c.side.root) {
		p.c.page.takeKeyboard()
	}
}

// close closes a sidebar that is over the session.
func (p *panes) close() {
	if !p.overlaid {
		return
	}
	p.overlaid = false
	p.lay()
	p.c.page.takeKeyboard()
}
