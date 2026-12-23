package client

import (
	"cmp"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const sidebarIcon = symbolic.PanelLeft

// layout is how the window lays its panes out for its width: wide,
// the list and the reader side by side; stacked, the reader under the
// list; narrow, stacked with the sidebar over the list rather than
// beside it.
type layout int

const (
	wideLayout layout = iota
	stackedLayout
	narrowLayout
)

// room is the least width each pane reads in, and the slack a roomier
// layout asks beyond the width that fits it.
type room struct{ sidebar, list, reader, slack int }

func (cfg Config) room() room {
	return room{sidebar: cfg.px(sidebarW), list: cfg.px(listW), reader: cfg.space(leastMeasure), slack: cfg.space(tokens.SpaceXL)}
}

// need is the least width l keeps each of its panes readable in, the
// sidebar beside them as s says.
func (r room) need(l layout, s Sidebar) int {
	switch l {
	case wideLayout:
		if s == SidebarShown {
			return r.sidebar + r.list + r.reader
		}
		return r.list + r.reader
	case stackedLayout:
		return r.sidebar + r.list
	default:
		return 0
	}
}

// fit is the roomiest layout width holds, for a window showing
// showing: one roomier than that asks the slack beyond its need, so a
// width at a threshold keeps the layout it has.
func (r room) fit(showing layout, width int, s Sidebar) layout {
	for l := range narrowLayout {
		need := r.need(l, s)
		if l < showing {
			need += r.slack
		}
		if width >= need {
			return l
		}
	}
	return narrowLayout
}

// panes lays the sidebar, the list and the reader out by the window's
// width, each layout keeping its own dividers.
type panes struct {
	c        *Client
	adaptive *widget.Adaptive
	// overlay holds the sidebar over the list in the narrow layout,
	// over scrim; overlaid is whether they show.
	overlay  *widget.Box
	scrim    *scrim
	overlaid bool
	room     room
	sidebar  Sidebar
}

// scrim covers the list behind the sidebar opened over it; a click on
// it closes the sidebar.
type scrim struct {
	*widget.Box
	click func()
}

func (s *scrim) HitTest(at widget.Point) widget.Widget {
	if s.Bounds().Contains(at.X, at.Y) {
		return s
	}
	return nil
}

func (s *scrim) ClickAt(widget.Point) { s.click() }

type divider struct {
	*widget.Paned
	moved func(at int)
}

func (p *panes) divider(axis widget.Axis, start, end widget.Widget, size func(*Panes) *int, initial int) *divider {
	cfg := p.c.cfg
	d := &divider{Paned: widget.NewPaned(axis, start, end)}
	d.SetPosition(cfg.px(cmp.Or(*size(&p.c.remembered.Panes), initial)))
	d.moved = func(at int) { p.c.keep(func(r *Remembered) { *size(&r.Panes) = cfg.unscaled(at) }) }
	return d
}

func (d *divider) HitTest(at widget.Point) widget.Widget {
	if hit := d.Paned.HitTest(at); hit != widget.Widget(d.Paned) {
		return hit
	}
	return d
}

func (d *divider) DragMove(at widget.Point) {
	d.Paned.DragMove(at)
	d.moved(d.Position())
}

func (d *divider) KeyAction(a widget.KeyAction, mods widget.Mods) {
	d.Paned.KeyAction(a, mods)
	d.moved(d.Position())
}

func newPanes(c *Client, sidebar Sidebar) *panes {
	cfg := c.cfg
	p := &panes{c: c, room: cfg.room(), sidebar: sidebar}
	side, list, read := c.side.root, c.messages.root, c.readerSlot
	floor := widget.NewBox(widget.Column, 0, 0)
	floor.SetSizeRequest(p.room.reader, 0)
	floor.Append(read, true)
	p.overlay = widget.NewBox(widget.Column, 0, 0)
	p.overlay.AddClass("mail-sidebar-overlay")
	p.overlay.SetSizeRequest(cfg.px(sidebarW), 0)
	p.overlay.Append(side, true)
	p.scrim = &scrim{Box: widget.NewBox(widget.Column, 0, 0), click: p.close}
	p.scrim.AddClass("mail-sidebar-scrim")
	beside := p.divider(widget.Row, list, floor, func(s *Panes) *int { return &s.WideList }, listW)
	above := p.divider(widget.Column, list, read, func(s *Panes) *int { return &s.StackedList }, stackedListH)
	narrowAbove := p.divider(widget.Column, list, read, func(s *Panes) *int { return &s.NarrowList }, stackedListH)
	wideSide := p.divider(widget.Row, side, beside, func(s *Panes) *int { return &s.WideSidebar }, sidebarW)
	stackedSide := p.divider(widget.Row, side, above, func(s *Panes) *int { return &s.StackedSidebar }, sidebarW)
	narrow := widget.NewOverlay()
	narrow.Append(narrowAbove)
	narrow.Append(p.scrim)
	narrow.AppendAligned(p.overlay, widget.AlignStart, widget.AlignFill)
	p.adaptive = widget.NewAdaptive(p.choose, []widget.Widget{
		wideLayout:    wideSide,
		stackedLayout: stackedSide,
		narrowLayout:  narrow,
	}, side, list, read)
	p.adaptive.SetMinimumWidth(cfg.px(listW / 2))
	p.show(wideLayout)
	return p
}

func (p *panes) showing() layout { return layout(p.adaptive.Showing()) }

func (p *panes) choose(showing, width int) int {
	l := p.room.fit(layout(showing), width, p.sidebar)
	if l != narrowLayout {
		p.overlaid = false
	}
	p.show(l)
	return int(l)
}

// sidebarShows reports whether the sidebar is on screen in l.
func (p *panes) sidebarShows(l layout) bool {
	if l == narrowLayout {
		return p.overlaid
	}
	return p.sidebar == SidebarShown
}

func (p *panes) show(l layout) {
	p.c.side.root.SetVisible(l == narrowLayout || p.sidebar == SidebarShown)
	p.overlay.SetVisible(p.overlaid)
	p.scrim.SetVisible(p.overlaid)
	key := "mail-sidebar-show"
	if p.sidebarShows(l) {
		key = "mail-sidebar-hide"
	}
	tip := shortcutTip(locale.T().Get(key), sidebarKeys)
	b := p.c.messages.sidebarToggle
	b.SetTooltip(tip)
	b.SetAccessibleName(tip)
}

// toggle shows or hides the sidebar: over the list in the narrow
// layout, beside it otherwise, where the choice is remembered; the
// keyboard leaves a sidebar it was in for the messages.
func (p *panes) toggle(focused widget.Widget) {
	l := p.showing()
	switch {
	case l == narrowLayout && p.overlaid:
		p.close()
		return
	case l == narrowLayout:
		p.open()
		return
	}
	p.sidebar = p.sidebar.flipped()
	p.c.keep(func(r *Remembered) { r.Sidebar = p.sidebar })
	if p.sidebar == SidebarHidden && focused != nil && widget.DescendsFrom(focused, p.c.side.root) {
		p.c.focus(p.c.messages.list)
	}
	p.show(l)
	p.adaptive.InvalidateLayout()
}

// open opens the sidebar over the list, the keyboard in it.
func (p *panes) open() {
	p.overlaid = true
	p.show(p.showing())
	p.c.focus(p.c.side.list)
}

// close closes the sidebar over the list, if it is open, the keyboard
// back in the messages.
func (p *panes) close() {
	if !p.overlaid {
		return
	}
	p.overlaid = false
	p.show(p.showing())
	p.c.focus(p.c.messages.list)
}
