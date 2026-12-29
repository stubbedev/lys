// Package panes lays a window out as a sidebar, the list of what is chosen in
// it, and the page of what is chosen in that: side by side, the sidebar over
// the other two, or one at a time, by the window's width.
package panes

import (
	"cmp"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
)

// The widths of the panes at scale 1: those they open with, and the least they
// have.
const (
	sidebarW      = 220
	leastSidebarW = 150
	listW         = 300
	leastListW    = 200
	leastPageW    = 360
)

// layout is how the panes are laid out for a width.
type layout int

const (
	// wideLayout has all three side by side, middleLayout the sidebar over the
	// other two, and narrowLayout the list or the page, whichever the window is
	// turned to.
	wideLayout layout = iota
	middleLayout
	narrowLayout
)

// Shown is what a window with room for one pane is turned to.
type Shown uint8

// The panes there are to turn to.
const (
	List Shown = iota
	Page
)

// Names are the messages the panes are named by.
type Names struct {
	SidebarWidth, SidebarShow, SidebarHide string
	ListWidth, ListShow, ListHide          string
}

// Config is what Panes are made of.
type Config struct {
	widgets.Metrics
	Text  *i18n.Loader
	Names Names

	Side, List, Page *widget.Box
	// SideButton and AloneButton show and hide the sidebar and the list by
	// their keys, and BackButton goes back from the page.
	SideButton, AloneButton, BackButton *widget.Button
	SideKeys, AloneKeys                 []keymap.Chord

	// Remembered is how the panes were left, and Change remembers them anew.
	Remembered func() Remembered
	Change     func(func(*Remembered))
	// FocusSide, FocusList and FocusPage put the keyboard in a pane.
	FocusSide, FocusList, FocusPage func()
	// Narrowed tells whether there is room for one pane alone.
	Narrowed func(bool)
}

// Panes are the three panes of a window.
type Panes struct {
	cfg      Config
	adaptive *widget.Adaptive
	overlay  *widget.Box
	scrim    *widgets.Scrim
	// overlaid is whether the sidebar shows over the others.
	overlaid bool
	turned   Shown
}

func (p *Panes) divider(start, end widget.Widget, size func(*Remembered) *int, initial int, name string) *widget.Paned {
	cfg, remembered := p.cfg, p.cfg.Remembered()
	d := widget.NewPaned(widget.Row, start, end)
	d.SetAccessibleName(cfg.Text.Get(name))
	d.SetPosition(cfg.Px(cmp.Or(*size(&remembered), initial)))
	d.OnMoved = func() { cfg.Change(func(r *Remembered) { *size(r) = cfg.Unscaled(d.Position()) }) }
	return d
}

// New lays out the panes of cfg.
func New(cfg Config) *Panes {
	p := &Panes{cfg: cfg}
	side, list, page := cfg.Side, cfg.List, cfg.Page
	side.AddClass("sidebar-pane")
	side.SetSizeRequest(cfg.Px(leastSidebarW), 0)
	list.SetSizeRequest(cfg.Px(leastListW), 0)
	floor := widget.NewBox(widget.Column, 0, 0)
	floor.SetSizeRequest(cfg.Px(leastPageW), 0)
	floor.Append(page, true)
	beside := func(end widget.Widget) *widget.Paned {
		return p.divider(list, end, func(r *Remembered) *int { return &r.ListWidth }, listW, cfg.Names.ListWidth)
	}
	p.overlay = widget.NewBox(widget.Column, 0, 0)
	p.overlay.AddClass("sidebar-pane-overlay")
	p.overlay.SetSizeRequest(cfg.Px(sidebarW), 0)
	p.overlay.Append(side, true)
	p.scrim = widgets.NewScrim("sidebar-pane-scrim", p.CloseSidebar)
	over := func(under widget.Widget) *widget.Overlay {
		o := widget.NewOverlay()
		o.Append(under)
		o.Append(p.scrim)
		o.AppendAligned(p.overlay, widget.AlignStart, widget.AlignFill)
		return o
	}
	p.adaptive = widget.NewAdaptive(p.choose, []widget.Widget{
		wideLayout:   p.divider(side, beside(floor), func(r *Remembered) *int { return &r.SidebarWidth }, sidebarW, cfg.Names.SidebarWidth),
		middleLayout: over(beside(floor)),
		narrowLayout: over(widget.NewBox(widget.Row, 0, 0).Append(list, true).Append(page, true)),
	}, side, list, page, floor, p.overlay, p.scrim)
	p.adaptive.SetMinimumWidth(cfg.Px(leastListW))
	p.show(wideLayout)
	return p
}

// Root is the panes as they are laid out.
func (p *Panes) Root() widget.Widget { return p.adaptive }

func (p *Panes) showing() layout { return layout(p.adaptive.Showing()) }

// choose lays width out: a layout roomier than the one there is asks for more
// than it needs, so that a width near where that changes keeps what it has.
func (p *Panes) choose(showing, width int) int {
	l := narrowLayout
	for _, may := range []struct {
		layout layout
		need   int
	}{{wideLayout, sidebarW + listW + leastPageW}, {middleLayout, leastListW + leastPageW}} {
		need := p.cfg.Px(may.need)
		if may.layout < layout(showing) {
			need += p.cfg.Space(tokens.SpaceXL)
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

// SidebarShows reports the sidebar on show.
func (p *Panes) SidebarShows() bool {
	if p.showing() == wideLayout {
		r := p.cfg.Remembered()
		return r.Sidebar == PaneShown && r.List == PaneShown
	}
	return p.overlaid
}

// ListShows reports the list on show.
func (p *Panes) ListShows() bool {
	if p.showing() == narrowLayout {
		return p.turned == List
	}
	return p.cfg.Remembered().List == PaneShown
}

// PageShows reports the page on show.
func (p *Panes) PageShows() bool { return p.showing() != narrowLayout || p.turned == Page }

func (p *Panes) show(l layout) {
	cfg, r, narrow := p.cfg, p.cfg.Remembered(), l == narrowLayout
	list := r.List == PaneShown
	cfg.Side.SetVisible(l != wideLayout || list && r.Sidebar == PaneShown)
	cfg.List.SetVisible(narrow && p.turned == List || !narrow && list)
	cfg.Page.SetVisible(!narrow || p.turned == Page)
	cfg.BackButton.SetVisible(narrow)
	cfg.AloneButton.SetVisible(!narrow)
	p.overlay.SetVisible(p.overlaid)
	p.scrim.SetVisible(p.overlaid)
	cfg.Narrowed(narrow)
	p.name(cfg.SideButton, cfg.SideKeys, p.overlaid || l == wideLayout && r.Sidebar == PaneShown, cfg.Names.SidebarHide, cfg.Names.SidebarShow)
	p.name(cfg.AloneButton, cfg.AloneKeys, list, cfg.Names.ListHide, cfg.Names.ListShow)
}

// name has a button say what it does next.
func (p *Panes) name(b *widget.Button, keys []keymap.Chord, on bool, hide, show string) {
	message := show
	if on {
		message = hide
	}
	b.SetAccessibleName(p.cfg.Text.Get(message))
	b.SetTooltip(keymap.Tip(p.cfg.Text.Get(message), keys))
}

func (p *Panes) lay() {
	p.show(p.showing())
	p.adaptive.InvalidateLayout()
}

// leave moves the keyboard on from a pane that is gone.
func (p *Panes) leave(focused widget.Widget) {
	if focused == nil || widget.DescendsFrom(focused, p.cfg.Page) {
		return
	}
	if p.ListShows() {
		p.cfg.FocusList()
		return
	}
	p.cfg.FocusPage()
}

// ToggleSidebar shows or hides the sidebar, over the others where there is no
// room beside them.
func (p *Panes) ToggleSidebar(focused widget.Widget) {
	if p.showing() != wideLayout {
		if p.overlaid {
			p.CloseSidebar()
			return
		}
		p.overlaid = true
		p.lay()
		p.cfg.FocusSide()
		return
	}
	p.cfg.Change(func(r *Remembered) {
		if r.List == PaneHidden {
			r.List, r.Sidebar = PaneShown, PaneShown
			return
		}
		r.Sidebar = PaneHidden - r.Sidebar
	})
	p.lay()
	p.leave(focused)
}

// ToggleList leaves the page alone in the window, or not.
func (p *Panes) ToggleList(focused widget.Widget) {
	if p.showing() == narrowLayout {
		return
	}
	p.overlaid = false
	p.cfg.Change(func(r *Remembered) { r.List = PaneHidden - r.List })
	p.lay()
	p.leave(focused)
}

// ShowList brings the list into sight.
func (p *Panes) ShowList() {
	if p.ListShows() {
		return
	}
	if p.showing() == narrowLayout {
		p.turned = List
	} else {
		p.cfg.Change(func(r *Remembered) { r.List = PaneShown })
	}
	p.lay()
}

// TurnTo has a window with room for one pane show s.
func (p *Panes) TurnTo(s Shown) {
	p.turned, p.overlaid = s, false
	p.lay()
}

// Back goes from the page to the list where there is room for one of them.
func (p *Panes) Back() {
	if p.showing() == narrowLayout && p.turned == Page {
		p.TurnTo(List)
		p.cfg.FocusList()
	}
}

// CloseSidebar closes a sidebar that is over the others.
func (p *Panes) CloseSidebar() {
	if !p.overlaid {
		return
	}
	p.overlaid = false
	p.lay()
	p.leave(p.cfg.Side)
}

// Cycle moves the keyboard from the sidebar to the list, to the page unless it
// is vacant, and round.
func (p *Panes) Cycle(focused widget.Widget, vacant bool) {
	in := func(pane *widget.Box) bool { return focused != nil && widget.DescendsFrom(focused, pane) }
	switch {
	case in(p.cfg.List) && !vacant && p.PageShows():
		p.cfg.FocusPage()
	case in(p.cfg.Page) && p.SidebarShows():
		p.cfg.FocusSide()
	case p.ListShows():
		p.cfg.FocusList()
	default:
		p.cfg.FocusPage()
	}
}
