package inspect

import (
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// The panel's measures, in logical pixels: the width it takes where there
// is room, the padding around its rows, its distance from the window's
// edges, and the smallest room it is of use in.
const (
	panelWidth   = 340
	panelPad     = 8
	panelMargin  = 8
	panelMinimum = 120
	// panelRows is how many rows a panel beside its window may take, which
	// nothing there bounds.
	panelRows = 40
)

// panelPriority places the panel's own style over every stylesheet's.
const panelPriority = math.MaxInt

var panelBg = render.RGBA(0x14, 0x16, 0x1a, 0xf0)

// Panel is the inspector's text as a tree of its own, in no window: no
// surface inspects it, and its inline style resets what a theme would
// give it.
type Panel struct {
	root *widget.Box
	size widget.Size
}

// NewPanel is an empty panel.
func NewPanel() *Panel {
	p := &Panel{root: widget.NewBox(widget.Column, 0, panelPad)}
	widget.SetStyleRoot(p.root)
	p.root.SetInlineStylePriority(fmt.Sprintf(
		"all: initial !important; padding: %dpx !important; background-color: %s !important;",
		panelPad, cssColor(panelBg)), panelPriority)
	return p
}

func cssColor(c render.Color) string {
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R(), c.G(), c.B(), c.A())
}

// Columns is how many characters a row of a panel in room holds.
func Columns(room widget.Size) int {
	return max(1, int(float64(room.W-2*panelPad)/face().Shape("0", labelSize).Advance()))
}

// Show puts the rows on the panel, as many as fit in room, the last of
// them saying how many did not, and returns the size it takes.
func (p *Panel) Show(rows []Row, room widget.Size) widget.Size {
	line := face().Shape("0", labelSize).LineHeight()
	if fit := max(1, (room.H-2*panelPad)/line); len(rows) > fit {
		more := Row{fmt.Sprintf("+%d more, ctrl+shift+d prints all", len(rows)-fit+1), dimColor}
		rows = append(rows[:fit-1:fit-1], more)
	}
	p.root.Clear()
	for _, r := range rows {
		l := widget.NewLabel(widget.TextFace{Font: face(), Px: labelSize}, r.Text, r.Color)
		l.SetEllipsize(widget.EllipsizeEnd)
		l.SetInlineStylePriority(fmt.Sprintf(
			"all: initial !important; color: %s !important; height: %dpx !important;", cssColor(r.Color), line), panelPriority)
		p.root.Append(l, false)
	}
	p.size = widget.Size{W: room.W, H: min(room.H, len(rows)*line+2*panelPad)}
	widget.ArrangeOwn(p.root, render.Rect{W: p.size.W, H: p.size.H})
	return p.size
}

// Paint draws the panel at the canvas's origin.
func (p *Panel) Paint(cv *render.Canvas) { widget.PaintRoot(cv, p.root) }

// Side is a side of a window.
type Side uint8

// The sides a panel may stand on beside a window too small to hold it.
const (
	SideBelow Side = iota
	SideAbove
	SideRight
	SideLeft
)

// Room is what a panel may take: within window where it is large enough
// to hold one, reported as inside, else beside it.
func Room(window widget.Size) (room widget.Size, inside bool) {
	room = widget.Size{W: min(panelWidth, window.W-2*panelMargin), H: window.H - 2*panelMargin}
	if room.W >= panelMinimum && room.H >= panelMinimum {
		return room, true
	}
	line := face().Shape("0", labelSize).LineHeight()
	return widget.Size{W: panelWidth, H: panelRows*line + 2*panelPad}, false
}

// Place is where a panel of size goes in the coordinates of window's
// surface: in the corner of it that covers least of avoid, or on side of
// a window too small to hold it.
func Place(window, size widget.Size, inside bool, side Side, avoid []render.Rect) render.Rect {
	if !inside {
		return beside(window, size, side)
	}
	left, top := panelMargin, panelMargin
	right, bottom := window.W-size.W-panelMargin, window.H-size.H-panelMargin
	var best render.Rect
	least := -1
	for _, at := range []widget.Point{{X: right, Y: top}, {X: right, Y: bottom}, {X: left, Y: bottom}, {X: left, Y: top}} {
		r := render.Rect{X: at.X, Y: at.Y, W: size.W, H: size.H}
		covers := 0
		for _, a := range avoid {
			over := r.Intersect(a)
			covers += over.W * over.H
		}
		if least < 0 || covers < least {
			best, least = r, covers
		}
	}
	return best
}

func beside(window, size widget.Size, side Side) render.Rect {
	r := render.Rect{W: size.W, H: size.H}
	switch side {
	case SideBelow:
		r.Y = window.H + panelMargin
	case SideAbove:
		r.Y = -size.H - panelMargin
	case SideRight:
		r.X = window.W + panelMargin
	case SideLeft:
		r.X = -size.W - panelMargin
	}
	return r
}
