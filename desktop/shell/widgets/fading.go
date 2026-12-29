package widgets

import (
	"github.com/stubbedev/lys/ui/widget"
)

// fadePx is how tall the edges are over which content fades, in pixels at
// scale 1.
const fadePx = 28

// fade is an edge that takes no pointer.
type fade struct{ *widget.Box }

// HitTest implements widget.Widget.
func (fade) HitTest(widget.Point) widget.Widget { return nil }

// NewFading has content, which scrolls in s, fade out into the ground of the
// window at an edge that there is more of it past.
func NewFading(content widget.Widget, s *widget.Scroll, m Metrics) *widget.Overlay {
	edge := func(class string) fade {
		f := fade{widget.NewBox(widget.Row, 0, 0)}
		f.AddClass("fade", class)
		f.SetSizeRequest(0, m.Px(fadePx))
		return f
	}
	top, bottom := edge("top"), edge("bottom")
	s.WatchRange(func() {
		r := s.AxisRange(widget.Column)
		top.SetClass("more", r.Offset > 0)
		bottom.SetClass("more", r.Offset < r.Max())
	})
	return widget.NewOverlay().Append(content).
		AppendAligned(top, widget.AlignFill, widget.AlignStart).
		AppendAligned(bottom, widget.AlignFill, widget.AlignEnd)
}
