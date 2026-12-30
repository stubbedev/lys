package bar

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// dropdownWidths are the built-in widths of the sized dropdowns at scale
// 1; the height of one is its content's. A dropdown absent here (the
// background apps) keeps its natural size.
var dropdownWidths = map[config.Dropdown]float64{
	config.DropdownAgents:        382,
	config.DropdownAudio:         382,
	config.DropdownBattery:       382,
	config.DropdownBitwarden:     382,
	config.DropdownBluetooth:     382,
	config.DropdownBrightness:    320,
	config.DropdownCalendar:      340,
	config.DropdownControlCenter: 382,
	config.DropdownDashboard:     380,
	config.DropdownMail:          382,
	config.DropdownMedia:         380,
	config.DropdownNetwork:       382,
	config.DropdownNotification:  425,
	config.DropdownRecorder:      360,
	config.DropdownTodos:         360,
	config.DropdownTreeman:       440,
	config.DropdownWeather:       395,
}

// dropdownDims resolves a dropdown's panel size in logical pixels: the
// width is the base at the global scale, which an override scales
// further or replaces with pixels; the height is a pixel override's,
// the height its lists scroll at, else -1, its content's. ok is false
// for a dropdown with no width of its own.
func dropdownDims(name config.Dropdown, cfg *config.Config) (w, h int, ok bool) {
	base, ok := dropdownWidths[name]
	if !ok {
		return 0, 0, false
	}
	size, _ := cfg.Dropdowns.Size(name)
	return config.ResolveDimension(size.Width, base, float64(cfg.Styling.Scale)), config.ResolveContentHeight(size.Height), true
}

// panelBox gives a dropdown its panel: the configured width and the
// height of its content, so the content's own padding is the card's
// inset on every side, and a page switch resizes the popover, which
// lys-ui springs to the new size. The height is measured at the width
// the panel is laid out at, so text wrapping at a narrower one never
// leaves the card taller than what it shows. A configured height caps
// the panel: content taller than it gives the difference up from its
// scrolls (down to its minimum height), and only content that cannot
// scroll grows the panel past it. The monitor caps it outright.
type panelBox struct {
	widget.Base
	child widget.Widget
	// width floors the panel's width, as GTK's popover width request
	// does; <= 0 leaves it to the content.
	width int
	// height is the configured height the scrolls give way to; <= 0
	// lets the content grow to the monitor.
	height int
	// maxH caps the card (the monitor less 100); <= 0 leaves it to the host.
	maxH int
	// cappedRoom is the room the wrapping labels were last capped to.
	cappedRoom int
	walk       pageWalk
}

func newPanelBox(child widget.Widget, width, height int) *panelBox {
	p := &panelBox{child: child, width: width, height: height}
	p.SetPaintsOnlyChildren(true)
	return p
}

// setSize gives the panel a new width and configured height, as
// newPanelBox takes them, and lays it out again.
func (p *panelBox) setSize(width, height int) {
	if p.width == width && p.height == height {
		return
	}
	p.width, p.height = width, height
	p.InvalidateLayout()
}

// dropdownMinSize is the smallest a dropdown is dragged to.
var dropdownMinSize = widget.Size{W: 200, H: 120}

// resize lets the user resize name's panel, inside card, by
// dragging its popover's free edge, on a monitor mon large, when the
// dropdown has a size in the config: the panel takes each card size as
// its width and, less the card's border, the height its lists scroll
// at, and the size a drag ends at is saved as both, so the dropdown
// opens again as large as it was left. nil for a dropdown without one.
func (panel *panelBox) resize(name config.Dropdown, card widget.Boundser, mon widget.Size, ctx ModuleContext) *app.PopoverResize {
	if _, ok := ctx.Config.Dropdowns.Size(name); !ok {
		return nil
	}
	inPanel := func(s widget.Size) widget.Size {
		return widget.Size{W: s.W, H: s.H - (card.Bounds().H - panel.Bounds().H)}
	}
	return &app.PopoverResize{
		Min: dropdownMinSize,
		Max: widget.Size{W: max(mon.W, dropdownMinSize.W), H: max(mon.H-panelMonitorMargin, dropdownMinSize.H)},
		Resizing: func(s widget.Size) {
			p := inPanel(s)
			panel.setSize(p.W, p.H)
		},
		Resized: func(s widget.Size) { saveDropdownSize(ctx, name, inPanel(s)) },
	}
}

// saveDropdownSize writes size as name's dropdown width and height, in
// pixels, as one value: a dropdown's size is set whole. A failed save
// shows in a toast, and the dropdown keeps the size until the shell
// reloads its config.
func saveDropdownSize(ctx ModuleContext, name config.Dropdown, size widget.Size) {
	value := map[string]any{
		"width":  config.Px(float32(size.W)).String(),
		"height": config.PixelLength(size.H).MarshalConfig(),
	}
	ctx.changeConfig(config.Set(name.SizePath(), value), func(err error) {
		if err == nil {
			return
		}
		toastFailure(ctx.Toast, "bar: dropdown "+string(name), shelllocale.T("bar-dropdown-size-not-saved"), err)
	})
}

// The margins below the monitor height: the
// card's, and the scrolled content's within it.
const (
	panelMonitorMargin = 100
	panelScrollMargin  = 80
)

// clamp sizes the card for a monitor monH tall: it caps at the
// monitor less its margin, and every scroll the content holds now asks
// for its content's natural height up to the card cap less the
// scrolled margin, so a list sizes
// the card instead of scrolling inside a fixed one.
func (p *panelBox) clamp(monH int) {
	p.maxH = monH - panelMonitorMargin
	scrollMax := p.maxH - panelScrollMargin
	p.walk.each(p.child, func(w widget.Widget) {
		if s, ok := w.(*widget.Scroll); ok {
			s.PropagateNaturalHeight = true
			s.SetMaxContentHeight(scrollMax)
		}
	})
}

// capWrapping gives every wrapping label in the panel's content, every
// page included, the max-width-chars that holds its natural width to
// the panel's width less the content's insets, so wrapped text asks for
// no more than the panel's width (GTK apps cap a wrapping label's
// natural width the same way). It walks the content again only when
// that room changed or the content's layout is pending, as a label
// joining or a stylesheet loading leaves it: a measure over content
// laid out as it stands walks nothing. A panel with no width leaves its
// labels uncapped.
func (p *panelBox) capWrapping() {
	if p.width <= 0 {
		return
	}
	room := p.width - 2*dropdownInset()
	if room == p.cappedRoom && !widget.LayoutPending(p.child) {
		return
	}
	p.cappedRoom = room
	p.walk.each(p.child, func(w widget.Widget) {
		if l, ok := w.(wrappingText); ok && l.Wrap() {
			l.SetMaxWidthChars(l.CharsWithin(room))
		}
	})
}

// wrappingText is text that may wrap, capped at a width in characters:
// a label or a rich label.
type wrappingText interface {
	Wrap() bool
	CharsWithin(px int) int
	SetMaxWidthChars(n int)
}

// pagedWidget lists every page it holds, not only the visible one.
type pagedWidget interface {
	Order() []string
	Page(name string) widget.Widget
}

// pageWalk walks a dropdown's content in no order to rely on, its
// buffer kept from walk to walk: a content whose layout changes every
// frame of a reveal is walked every frame.
type pageWalk struct{ pending []widget.Widget }

// each visits w and everything under it, every page of a stack included
// (a lys-ui Stack lists only its visible page).
func (p *pageWalk) each(w widget.Widget, visit func(widget.Widget)) {
	p.pending = append(p.pending[:0], w)
	for len(p.pending) > 0 {
		last := len(p.pending) - 1
		next := p.pending[last]
		p.pending[last] = nil
		p.pending = p.pending[:last]
		visit(next)
		switch c := next.(type) {
		case pagedWidget:
			for _, name := range c.Order() {
				p.pending = append(p.pending, c.Page(name))
			}
		case widget.ChildAppender:
			p.pending = c.AppendChildren(p.pending)
		case interface{ Children() []widget.Widget }:
			p.pending = append(p.pending, c.Children()...)
		}
	}
}

// walkPages is one walk of w's pages.
func walkPages(w widget.Widget, visit func(widget.Widget)) { new(pageWalk).each(w, visit) }

// Measure sizes the panel as GTK sizes a popover: across, its width
// request or its content's natural width, whichever is wider, so
// content that cannot narrow (a long device name) widens it, while
// wrapping text, its natural width capped to fit the width (capWrapping),
// wraps inside it; down, the content's natural height at the width given, down to
// the configured height as far as its scrolls give way, and never past
// maxH.
func (p *panelBox) Measure(axis widget.Axis, forSize int) widget.Sizes {
	widget.SetParents(p, p.child)
	if axis == widget.Row {
		p.capWrapping()
		req := p.child.Measure(widget.Row, widget.Unknown)
		return widget.Sizes{Min: req.Min, Nat: max(p.width, req.Nat)}
	}
	req := p.child.Measure(widget.Column, forSize)
	h := req.Nat
	if p.height > 0 {
		h = max(min(req.Nat, p.height), req.Min)
	}
	if p.maxH > 0 {
		h = min(h, p.maxH)
	}
	return widget.FixedSizes(h)
}

func (p *panelBox) Arrange(r render.Rect) {
	p.ArrangeSelf(r)
	widget.SetParents(p, p.child)
	widget.ArrangeOwn(p.child, r)
}

func (p *panelBox) Paint(cv *render.Canvas) { widget.PaintChild(cv, p.child) }

// Children exposes the content to the tree walks.
func (p *panelBox) Children() []widget.Widget { return p.AppendChildren(nil) }

// AppendChildren appends the children onto buf, the buffered tree walks' form.
func (p *panelBox) AppendChildren(buf []widget.Widget) []widget.Widget { return append(buf, p.child) }

// HitTest is the content's.
func (p *panelBox) HitTest(pt widget.Point) widget.Widget { return p.child.HitTest(pt) }

// dropdownCloser forwards to the content, so a sized dropdown still
// stops following its service when its instance is released.
func (p *panelBox) dropdownClosed() { closeContent(p.child) }

// dropdownFocus forwards the content's initial focus.
func (p *panelBox) dropdownFocus() widget.Widget { return contentFocus(p.child) }

// dropdownHidden forwards each close of the popover to the content.
func (p *panelBox) dropdownHidden() { hideContent(p.child) }

// dropdownOpened forwards each open to the content.
func (p *panelBox) dropdownOpened() { openContent(p.child) }

// attachPopover forwards the popover handle to content that acts on
// its popover.
func (p *panelBox) attachPopover(h popoverHandle) { attachContent(p.child, h) }
