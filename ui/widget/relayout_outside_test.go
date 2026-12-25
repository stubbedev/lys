package widget_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// margined is an application's type around one of the kit's: its Measure
// adds what the Box it embeds knows nothing of.
type margined struct {
	*widget.Box
	extra int
}

func (m *margined) Measure(axis widget.Axis, forSize int) widget.Sizes {
	s := m.Box.Measure(axis, forSize)
	return widget.Sizes{Min: s.Min + m.extra, Nat: s.Nat + m.extra}
}

func TestAnApplicationsTypePassesItsChangeOn(t *testing.T) {
	m := &margined{Box: widget.NewBox(widget.Column, 0, 0)}
	m.Append(widget.NewSpacer(20, 20), false)
	beside := widget.NewSpacer(5, 5)
	row := widget.NewBox(widget.Row, 0, 0)
	row.Append(m, false)
	row.Append(beside, false)
	lay := func() { widget.ArrangeOwn(row, render.Rect{W: 200, H: 100}) }
	row.Measure(widget.Row, widget.Unknown)
	lay()
	lay()
	m.extra = 30
	m.InvalidateLayout()
	lay()
	if x := beside.Bounds().X; x != 50 {
		t.Errorf("the widget beside it is at x %d, want 50", x)
	}
	if got := row.Measure(widget.Row, widget.Unknown).Nat; got != 55 {
		t.Errorf("the row is %d wide, want 55", got)
	}
}
