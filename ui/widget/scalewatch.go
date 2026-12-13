package widget

import "github.com/stubbedev/lys/lib/render"

// ScaleWatch is an invisible widget that tells the application the
// device scale its tree presents at, as an Icon learns it to decode
// ahead of its paint: OnScale runs on the loop with the scale each time
// SetDeviceScale gives the tree a new one, and when the watch is
// arranged into a tree whose scale is known.
type ScaleWatch struct {
	node
	seen    uint32
	onScale func(render.DeviceScale)
}

var _ scalePreparer = (*ScaleWatch)(nil)

// NewScaleWatch returns a watch calling onScale on every new scale.
func NewScaleWatch(onScale func(render.DeviceScale)) *ScaleWatch {
	return &ScaleWatch{onScale: onScale}
}

// Measure wants no space.
func (s *ScaleWatch) Measure(Axis, int) Sizes {
	return FixedSizes(0)
}

// Arrange records r and reports the tree's scale if it is known.
func (s *ScaleWatch) Arrange(r render.Rect) {
	s.node.Arrange(r)
	if root := styleRootOf(&s.node); root.deviceScale() != 0 {
		s.prepare(root.deviceScale())
	}
}

// Paint paints nothing.
func (s *ScaleWatch) Paint(*render.Canvas) {}

// HitTest returns nil: the watch is not interactive.
func (s *ScaleWatch) HitTest(Point) Widget { return nil }

func (s *ScaleWatch) prepare(frac uint32) {
	if frac == s.seen {
		return
	}
	s.seen = frac
	s.onScale(render.DeviceScale{Num: int(frac), Denom: iconScaleDenom})
}
