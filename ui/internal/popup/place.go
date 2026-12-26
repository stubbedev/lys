package popup

import (
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/xdg"
	"github.com/stubbedev/lys/ui/widget"
)

// placement is one xdg_positioner setup: the anchor rect, which point
// of it the popup hangs from, the direction it grows, how the
// compositor may adjust it against the output, and the offset that
// keeps the shadow gutter outside the content's alignment.
type placement struct {
	rect             render.Rect
	anchor, gravity  uint32
	adjust           uint32
	offsetX, offsetY int32
}

// placementFor maps the content's Config (contentConfig) onto the
// positioner. A point (menus) is
// a 1x1 rect the popup grows down and right of, sliding on both axes
// and flipping up. A rect (popovers, tooltips) opens on the Gravity
// side centered on the anchor along the other axis, as GtkPopover
// places itself (a bottom popover's rect anchor south, surface anchor
// north), and may flip across the anchor on that axis and slide along
// the other, so a bar's dropdown that has no room below the screen
// edge opens above the bar instead of over it; with room on neither
// side it shrinks on that axis (GtkPopover's resize), its content
// giving way, rather than leave the output. Only the content is
// placed (contentConfig), so the opening axis needs an offset only for
// the Gap. AlignStart
// hangs the popup from the anchor's start corner instead, growing away
// from it along the other axis, so the content's start edge lines up
// with the anchor's; AlignEnd hangs it from the end corner, growing
// back.
func placementFor(cfg Config) placement {
	const (
		slideX  = xdg.PositionerConstraintAdjustmentSlideX
		slideY  = xdg.PositionerConstraintAdjustmentSlideY
		flipX   = xdg.PositionerConstraintAdjustmentFlipX
		flipY   = xdg.PositionerConstraintAdjustmentFlipY
		resizeX = xdg.PositionerConstraintAdjustmentResizeX
		resizeY = xdg.PositionerConstraintAdjustmentResizeY
	)
	if cfg.AnchorRect.Empty() {
		return placement{
			rect:    render.Rect{X: cfg.X - cfg.ParentMargin, Y: cfg.Y - cfg.ParentMargin, W: 1, H: 1},
			anchor:  xdg.PositionerAnchorTopLeft,
			gravity: xdg.PositionerGravityBottomRight,
			adjust:  slideX | slideY | flipY,
		}
	}
	p := placement{rect: cfg.AnchorRect}
	p.rect.X -= cfg.ParentMargin
	p.rect.Y -= cfg.ParentMargin
	p.anchor, p.gravity = edges(cfg.Gravity, cfg.Align)
	vertical := false
	switch cfg.Gravity {
	case GravityTop, GravityBottom:
		p.adjust, vertical = slideX|flipY|resizeY, true
	default:
		p.adjust = slideY | flipX | resizeX
	}
	var rest int32
	p.rect, rest = gutterRect(p.rect, -cfg.Gap, vertical)
	switch cfg.Gravity {
	case GravityTop:
		p.offsetY = rest
	case GravityRight:
		p.offsetX = -rest
	case GravityLeft:
		p.offsetX = rest
	default:
		p.offsetY = -rest
	}
	if cfg.Hold == HoldNone {
		return p
	}
	if vertical {
		p.offsetX = intconv.Clamp[int32](heldStart(cfg.Hold, cfg.HoldAt, cfg.Width) - crossStart(cfg.Align, p.rect.X, p.rect.W, cfg.Width))
		p.adjust &^= slideX
	} else {
		p.offsetY = intconv.Clamp[int32](heldStart(cfg.Hold, cfg.HoldAt, cfg.Height) - crossStart(cfg.Align, p.rect.Y, p.rect.H, cfg.Height))
		p.adjust &^= slideY
	}
	return p
}

// contentConfig is cfg for the content inside the gutter: the size and
// held edge of the window geometry, with no gutter left to offset.
func contentConfig(cfg Config) Config {
	g := max(0, cfg.Gutter)
	cfg.Width, cfg.Height = max(1, cfg.Width-2*g), max(1, cfg.Height-2*g)
	switch cfg.Hold {
	case HoldStart:
		cfg.HoldAt += g
	case HoldEnd:
		cfg.HoldAt -= g
	}
	cfg.Gutter = 0
	return cfg
}

// gutterRect is the anchor rect r the content opens the Gap off: r
// grown on the opening axis by the Gap (g is its negation) on both
// sides, so a compositor flipping the popup across the anchor keeps
// the content the Gap away on the other side too, which an offset,
// which a flip leaves as it is, would not. rest is what is left of g
// to the offset.
func gutterRect(r render.Rect, g int, vertical bool) (render.Rect, int32) {
	at, span := &r.X, &r.W
	if vertical {
		at, span = &r.Y, &r.H
	}
	shrink := min(g, (*span-1)/2)
	*at += shrink
	*span -= 2 * shrink
	return r, intconv.Clamp[int32](g - shrink)
}

// Align is where a rect-anchored popup sits along its anchor across
// the opening axis.
type Align uint8

const (
	// AlignCenter centres the popup on its anchor, as GtkPopover does.
	AlignCenter Align = iota
	// AlignStart lines the content's start edge up with the anchor's:
	// the left edge of a popup opening up or down, the top edge of one
	// opening sideways, as a combobox's list hangs under its face.
	AlignStart
	// AlignEnd lines the content's end edge up with the anchor's: the
	// right edge of a popup opening up or down, the bottom edge of one
	// opening sideways.
	AlignEnd
)

// edges is the anchor point and the growth direction of a popup
// opening along gravity, aligned by align across it.
func edges(gravity Gravity, align Align) (anchor, grow uint32) {
	start, end := align == AlignStart, align == AlignEnd
	switch {
	case gravity == GravityTop && end:
		return xdg.PositionerAnchorTopRight, xdg.PositionerGravityTopLeft
	case gravity == GravityRight && end:
		return xdg.PositionerAnchorBottomRight, xdg.PositionerGravityTopRight
	case gravity == GravityLeft && end:
		return xdg.PositionerAnchorBottomLeft, xdg.PositionerGravityTopLeft
	case end:
		return xdg.PositionerAnchorBottomRight, xdg.PositionerGravityBottomLeft
	case gravity == GravityTop && start:
		return xdg.PositionerAnchorTopLeft, xdg.PositionerGravityTopRight
	case gravity == GravityTop:
		return xdg.PositionerAnchorTop, xdg.PositionerGravityTop
	case gravity == GravityRight && start:
		return xdg.PositionerAnchorTopRight, xdg.PositionerGravityBottomRight
	case gravity == GravityRight:
		return xdg.PositionerAnchorRight, xdg.PositionerGravityRight
	case gravity == GravityLeft && start:
		return xdg.PositionerAnchorTopLeft, xdg.PositionerGravityBottomLeft
	case gravity == GravityLeft:
		return xdg.PositionerAnchorLeft, xdg.PositionerGravityLeft
	case start:
		return xdg.PositionerAnchorBottomLeft, xdg.PositionerGravityBottomRight
	}
	return xdg.PositionerAnchorBottom, xdg.PositionerGravityBottom
}

// crossStart is where a popup extent long starts along the cross axis
// before any offset, hung from an anchor spanning at to at+span.
func crossStart(align Align, at, span, extent int) int {
	switch align {
	case AlignStart:
		return at
	case AlignEnd:
		return at + span - extent
	}
	return at + span/2 - extent/2
}

// Placement is where a popup's surface stands by what it opened from, in
// the surface's own coordinates.
type Placement struct {
	Anchor render.Rect
	Side   Gravity
	Align  Align
}

// placementOf is the placement of a popup placed by cfg whose surface
// the compositor put at x, y of its parent's, on side of its anchor. A
// point grows its popup down and right of it.
func placementOf(cfg Config, side Gravity, x, y int) Placement {
	if cfg.AnchorRect.Empty() {
		return Placement{Anchor: render.Rect{X: cfg.X - x, Y: cfg.Y - y, W: 1, H: 1}, Side: GravityBottom, Align: AlignStart}
	}
	return Placement{Anchor: cfg.AnchorRect.Shifted(-x, -y), Side: side, Align: cfg.Align}
}

// Within is where content of size stands in room, the surface's content
// area: where the compositor would place a surface of the content's own
// size. It is against the anchor on the side the popup opened, along it as
// Align says, and off that only by as much as the room ends there, which
// for a surface the output's edge slid is the edge itself.
func (p Placement) Within(room render.Rect, size widget.Size) render.Rect {
	along := func(at, span, extent, start, room int) int {
		return max(start, min(crossStart(p.Align, at, span, extent), start+room-extent))
	}
	out := render.Rect{X: room.X, Y: room.Y, W: size.W, H: size.H}
	switch p.Side {
	case GravityTop, GravityBottom:
		out.X = along(p.Anchor.X, p.Anchor.W, size.W, room.X, room.W)
	default:
		out.Y = along(p.Anchor.Y, p.Anchor.H, size.H, room.Y, room.H)
	}
	switch p.Side {
	case GravityTop:
		out.Y += room.H - size.H
	case GravityLeft:
		out.X += room.W - size.W
	}
	return out
}

// Hold is the edge across a rect-anchored popup's opening axis that a
// resize keeps in place. A centred popup grows and shrinks on both
// sides at once without a hold. A held
// popup never slides along that axis: the compositor would move the
// held edge.
type Hold uint8

const (
	// HoldNone places the popup by its Align.
	HoldNone Hold = iota
	// HoldStart keeps the left edge of a popup opening up or down, the
	// top edge of one opening sideways.
	HoldStart
	// HoldEnd keeps the right edge, or the bottom one.
	HoldEnd
)

// heldStart is where a popup extent long starts along the cross axis
// when hold keeps its edge at at.
func heldStart(hold Hold, at, extent int) int {
	if hold == HoldEnd {
		return at - extent
	}
	return at
}

// holdAt is the cross-axis coordinate of the edge hold keeps, for a
// popup placed at x, y and w by h that opens along gravity.
func holdAt(hold Hold, gravity Gravity, x, y, w, h int) int {
	start, extent := y, h
	if _, vertical := opposite(gravity); vertical {
		start, extent = x, w
	}
	if hold == HoldEnd {
		return start + extent
	}
	return start
}

// sideOf is the side of its anchor a popup placed at x, y and w by h
// sits on: the gravity's, or the opposite one after a flip. A point
// anchored popup keeps its gravity.
func sideOf(cfg Config, x, y, w, h int) Gravity {
	if cfg.AnchorRect.Empty() {
		return cfg.Gravity
	}
	r := cfg.AnchorRect
	if _, vertical := opposite(cfg.Gravity); vertical {
		if 2*(y+cfg.ParentMargin)+h < 2*r.Y+r.H {
			return GravityTop
		}
		return GravityBottom
	}
	if 2*(x+cfg.ParentMargin)+w < 2*r.X+r.W {
		return GravityLeft
	}
	return GravityRight
}

// repositionSince is the xdg_wm_base version that places an open popup
// anew.
const repositionSince = 3

// place sizes a positioner to the popup's content and applies the
// placement. The compositor places and constrains the window geometry,
// which is the content (setGeometry): the gutter around it never
// counts against the room beside the anchor, and only the output's
// edge can cut it. A popup at a rect is placed anew when the output
// changes, where an xdg_wm_base of version wmBase can.
func place(pos *xdg.Positioner, cfg Config, wmBase uint32) error {
	content := contentConfig(cfg)
	if err := pos.SetSize(intconv.Clamp[int32](content.Width), intconv.Clamp[int32](content.Height)); err != nil {
		return err
	}
	p := placementFor(content)
	r := p.rect
	if err := pos.SetAnchorRect(intconv.Clamp[int32](r.X), intconv.Clamp[int32](r.Y), intconv.Clamp[int32](r.W), intconv.Clamp[int32](r.H)); err != nil {
		return err
	}
	if err := pos.SetAnchor(p.anchor); err != nil {
		return err
	}
	if err := pos.SetGravity(p.gravity); err != nil {
		return err
	}
	if err := pos.SetConstraintAdjustment(p.adjust); err != nil {
		return err
	}
	if p.offsetX != 0 || p.offsetY != 0 {
		if err := pos.SetOffset(p.offsetX, p.offsetY); err != nil {
			return err
		}
	}
	if cfg.AnchorRect.Empty() || wmBase < repositionSince {
		return nil
	}
	return pos.SetReactive()
}
