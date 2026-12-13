package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestEntrySteadyArrangeShapesNothing(t *testing.T) {
	e := NewEntry(TextFace{Font: entryFace(t), Px: 14}, Current().Text)
	e.SetText("a line long enough to pan inside a narrow field")
	host := NewBox(Row, 0, 0).Append(e, true)
	frame(t, host, 120, 40)
	pan, panned := e.ScrollX(), e.panned
	host.Arrange(render.Rect{W: 120, H: 40})
	if e.panned != panned {
		t.Errorf("a steady arrange panned again: %+v -> %+v", panned, e.panned)
	}
	if e.ScrollX() != pan {
		t.Errorf("a steady arrange moved the pan %d -> %d", pan, e.ScrollX())
	}
	frame(t, host, 60, 40)
	if e.panned == panned {
		t.Error("a narrower field did not re-pan")
	}
	e.SetText("short")
	frame(t, host, 60, 40)
	if e.ScrollX() != 0 {
		t.Errorf("short text kept a pan of %d", e.ScrollX())
	}
}
