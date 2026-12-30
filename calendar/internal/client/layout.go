package client

import (
	"cmp"

	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
)

type layout int

const (
	// wideLayout has the sidebar beside the views, narrowLayout over them.
	wideLayout layout = iota
	narrowLayout
)

// panes lays the sidebar and the views out by the window's width.
type panes struct {
	c        *Client
	adaptive *widget.Adaptive
	content  *widget.Box
	overlay  *widget.Box
	scrim    *widgets.Scrim
	// overlaid is whether the sidebar shows over the views.
	overlaid bool
}

func newPanes(c *Client) *panes {
	cfg := c.cfg
	p := &panes{c: c}
	p.content = widget.NewBox(widget.Column, 0, 0)
	p.content.AddClass("calendar-content")
	p.content.SetSizeRequest(cfg.Px(leastViewW), 0)
	p.content.Append(c.bar.root, false)
	p.content.Append(c.views.root, true)
	p.content.Append(c.status.root, false)
	p.overlay = widget.NewBox(widget.Column, 0, 0)
	p.overlay.AddClass("calendar-sidebar-overlay")
	p.overlay.SetSizeRequest(cfg.Px(sidebarW), 0)
	p.overlay.Append(c.side.root, true)
	p.scrim = widgets.NewScrim("calendar-sidebar-scrim", p.close)
	wide := widget.NewPaned(widget.Row, c.side.root, p.content)
	wide.SetAccessibleName(locale.T().Get("calendar-sidebar-width"))
	wide.SetPosition(cfg.Px(cmp.Or(c.remembered.Value().SidebarWidth, sidebarW)))
	wide.OnMoved = func() {
		c.remembered.Change(func(r *Remembered) { r.SidebarWidth = cfg.Unscaled(wide.Position()) })
	}
	narrow := widget.NewOverlay()
	narrow.Append(p.content)
	narrow.Append(p.scrim)
	narrow.AppendAligned(p.overlay, widget.AlignStart, widget.AlignFill)
	p.adaptive = widget.NewAdaptive(p.choose, []widget.Widget{wideLayout: wide, narrowLayout: narrow}, c.side.root, p.content)
	p.adaptive.SetMinimumWidth(cfg.Px(leastViewW))
	p.show(wideLayout)
	return p
}

func (p *panes) showing() layout { return layout(p.adaptive.Showing()) }

// choose lays width out: the sidebar gives way before the buttons of the
// toolbar do. A width near where that changes keeps the layout it has.
func (p *panes) choose(showing, width int) int {
	cfg := p.c.cfg
	divider := cfg.Space(tokens.SpaceSM)
	need := cfg.Px(sidebarW) + divider + p.c.bar.whole()
	if layout(showing) == narrowLayout {
		need += cfg.Space(tokens.SpaceXL)
	}
	l := wideLayout
	if width < need {
		l = narrowLayout
	} else {
		p.overlaid = false
	}
	p.show(l)
	return int(l)
}

func (p *panes) sidebarShows() bool {
	if p.showing() == narrowLayout {
		return p.overlaid
	}
	return p.c.remembered.Value().Sidebar == SidebarShown
}

func (p *panes) show(l layout) {
	beside := p.c.remembered.Value().Sidebar == SidebarShown
	p.c.side.root.SetVisible(l == narrowLayout || beside)
	p.overlay.SetVisible(p.overlaid)
	p.scrim.SetVisible(p.overlaid)
	message := "calendar-sidebar-show"
	if l == narrowLayout && p.overlaid || l == wideLayout && beside {
		message = "calendar-sidebar-hide"
	}
	p.c.bar.side.SetAccessibleName(locale.T().Get(message))
	p.c.bar.side.SetTooltip(keymap.Tip(locale.T().Get(message), sidebarKeys))
}

// toggle shows or hides the sidebar; the keyboard leaves one it was in.
func (p *panes) toggle(focused widget.Widget) {
	if p.showing() == narrowLayout {
		if p.overlaid {
			p.close()
			return
		}
		p.overlaid = true
		p.show(narrowLayout)
		p.c.focus(p.c.side.month)
		return
	}
	p.c.remembered.Change(func(r *Remembered) { r.Sidebar = SidebarHidden - r.Sidebar })
	if !p.sidebarShows() && focused != nil && widget.DescendsFrom(focused, p.c.side.root) {
		p.c.focus(p.c.views.shown.focus())
	}
	p.show(wideLayout)
	p.adaptive.InvalidateLayout()
}

// close closes a sidebar that is over the views.
func (p *panes) close() {
	if !p.overlaid {
		return
	}
	p.overlaid = false
	p.show(p.showing())
	p.c.focus(p.c.views.shown.focus())
}
