package client

import (
	"cmp"

	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// layout is how the window lays its panes out for its width.
type layout int

const (
	// wideLayout has the sidebar, the list and the note side by side,
	// middleLayout the sidebar over the other two, and narrowLayout the list or
	// the note, whichever shown it is turned to.
	wideLayout layout = iota
	middleLayout
	narrowLayout
)

// shown is what a narrow window is turned to.
type shown uint8

const (
	listPage shown = iota
	notePage
)

type panes struct {
	c        *Client
	adaptive *widget.Adaptive
	overlay  *widget.Box
	scrim    *widgets.Scrim
	// overlaid is whether the sidebar shows over the list.
	overlaid bool
	turned   shown
}

func (p *panes) divider(start, end widget.Widget, size func(*Remembered) *int, initial int, name string) *widget.Paned {
	cfg, remembered := p.c.cfg, p.c.remembered.Value()
	d := widget.NewPaned(widget.Row, start, end)
	d.SetAccessibleName(locale.T().Get(name))
	d.SetPosition(cfg.Px(cmp.Or(*size(&remembered), initial)))
	d.OnMoved = func() { p.c.remembered.Change(func(r *Remembered) { *size(r) = cfg.Unscaled(d.Position()) }) }
	return d
}

func newPanes(c *Client) *panes {
	cfg := c.cfg
	p := &panes{c: c}
	side, list, note := c.side.root, c.list.root, c.page.root
	floor := widget.NewBox(widget.Column, 0, 0)
	floor.SetSizeRequest(cfg.Px(leastPageW), 0)
	floor.Append(note, true)
	listWidth := func(r *Remembered) *int { return &r.ListWidth }
	beside := func(end widget.Widget) *widget.Paned {
		return p.divider(list, end, listWidth, listW, "notes-list-width")
	}
	p.overlay = widget.NewBox(widget.Column, 0, 0)
	p.overlay.AddClass("notes-sidebar-overlay")
	p.overlay.SetSizeRequest(cfg.Px(sidebarW), 0)
	p.overlay.Append(side, true)
	p.scrim = widgets.NewScrim("notes-sidebar-scrim", p.close)
	over := func(under widget.Widget) *widget.Overlay {
		o := widget.NewOverlay()
		o.Append(under)
		o.Append(p.scrim)
		o.AppendAligned(p.overlay, widget.AlignStart, widget.AlignFill)
		return o
	}
	p.adaptive = widget.NewAdaptive(p.choose, []widget.Widget{
		wideLayout:   p.divider(side, beside(floor), func(r *Remembered) *int { return &r.SidebarWidth }, sidebarW, "notes-sidebar-width"),
		middleLayout: over(beside(floor)),
		narrowLayout: over(widget.NewBox(widget.Row, 0, 0).Append(list, true).Append(note, true)),
	}, side, list, note, floor, p.overlay, p.scrim)
	p.adaptive.SetMinimumWidth(cfg.Px(leastListW))
	p.show(wideLayout)
	return p
}

func (p *panes) showing() layout { return layout(p.adaptive.Showing()) }

// choose lays width out: a layout roomier than the one there is asks for more
// than it needs, so that a width near where that changes keeps what it has.
func (p *panes) choose(showing, width int) int {
	cfg := p.c.cfg
	l := narrowLayout
	for _, may := range []struct {
		layout layout
		need   int
	}{{wideLayout, sidebarW + listW + leastPageW}, {middleLayout, leastListW + leastPageW}} {
		need := cfg.Px(may.need)
		if may.layout < layout(showing) {
			need += cfg.Space(tokens.SpaceXL)
		}
		if width >= need {
			l = may.layout
			break
		}
	}
	if l == wideLayout {
		p.overlaid = false
	}
	p.show(l)
	return int(l)
}

func (p *panes) sidebarShows() bool {
	if p.showing() == wideLayout {
		r := p.c.remembered.Value()
		return r.Sidebar == PaneShown && r.List == PaneShown
	}
	return p.overlaid
}

func (p *panes) listShows() bool {
	if p.showing() == narrowLayout {
		return p.turned == listPage
	}
	return p.c.remembered.Value().List == PaneShown
}

func (p *panes) pageShows() bool { return p.showing() != narrowLayout || p.turned == notePage }

func (p *panes) show(l layout) {
	c, r, narrow := p.c, p.c.remembered.Value(), l == narrowLayout
	list := r.List == PaneShown
	c.side.root.SetVisible(l != wideLayout || list && r.Sidebar == PaneShown)
	c.list.root.SetVisible(narrow && p.turned == listPage || !narrow && list)
	c.page.root.SetVisible(!narrow || p.turned == notePage)
	c.page.back.SetVisible(narrow)
	c.page.alone.SetVisible(!narrow)
	p.overlay.SetVisible(p.overlaid)
	p.scrim.SetVisible(p.overlaid)
	c.list.list.SetSingleClickActivate(narrow)
	p.name(c.list.side, sidebarKeys, p.overlaid || l == wideLayout && r.Sidebar == PaneShown, "notes-sidebar-hide", "notes-sidebar-show")
	p.name(c.page.alone, aloneKeys, list, "notes-list-hide", "notes-list-show")
}

// name has a button say what it does next.
func (*panes) name(b *widget.Button, keys []keymap.Chord, on bool, hide, show string) {
	message := show
	if on {
		message = hide
	}
	b.SetAccessibleName(locale.T().Get(message))
	b.SetTooltip(keymap.Tip(locale.T().Get(message), keys))
}

func (p *panes) lay() {
	p.show(p.showing())
	p.adaptive.InvalidateLayout()
}

// leave moves the keyboard on from a pane that is gone.
func (p *panes) leave(focused widget.Widget) {
	if focused == nil || widget.DescendsFrom(focused, p.c.page.root) {
		return
	}
	if p.listShows() {
		p.c.focus(p.c.list.list)
		return
	}
	p.c.focusNote()
}

// toggleSidebar shows or hides the sidebar, over the others where there is no
// room beside them.
func (p *panes) toggleSidebar(focused widget.Widget) {
	if p.showing() != wideLayout {
		if p.overlaid {
			p.close()
			return
		}
		p.overlaid = true
		p.lay()
		p.c.focus(p.c.side.list)
		return
	}
	p.c.remembered.Change(func(r *Remembered) {
		if r.List == PaneHidden {
			r.List, r.Sidebar = PaneShown, PaneShown
			return
		}
		r.Sidebar = PaneHidden - r.Sidebar
	})
	p.lay()
	p.leave(focused)
}

// toggleList leaves the note alone in the window, or not.
func (p *panes) toggleList(focused widget.Widget) {
	if p.showing() == narrowLayout {
		return
	}
	p.overlaid = false
	p.c.remembered.Change(func(r *Remembered) { r.List = PaneHidden - r.List })
	p.lay()
	p.leave(focused)
}

// showList brings the list into sight.
func (p *panes) showList() {
	if p.listShows() {
		return
	}
	if p.showing() == narrowLayout {
		p.turned = listPage
	} else {
		p.c.remembered.Change(func(r *Remembered) { r.List = PaneShown })
	}
	p.lay()
}

// turnTo has a narrow window show s.
func (p *panes) turnTo(s shown) {
	p.turned, p.overlaid = s, false
	p.lay()
}

// back goes from the note to the list in a narrow window.
func (p *panes) back() {
	if p.showing() == narrowLayout && p.turned == notePage {
		p.turnTo(listPage)
		p.c.focus(p.c.list.list)
	}
}

// close closes a sidebar that is over the others.
func (p *panes) close() {
	if !p.overlaid {
		return
	}
	p.overlaid = false
	p.lay()
	p.leave(p.c.side.list)
}
