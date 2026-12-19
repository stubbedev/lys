package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

type ringedPart struct {
	*DrawingArea
	part render.Rect
}

func (r ringedPart) FocusRing() (render.Rect, render.Corners) { return r.part, render.Corners{} }

func TestAFocusRingerPutsItsRingAroundThePartItNames(t *testing.T) {
	grow := render.UniformInsets(atScale(FocusRingWidth))
	plain := NewDrawingArea(0, 0)
	plain.Arrange(render.Rect{X: 10, Y: 10, W: 100, H: 40})
	if got, want := FocusRingRect(plain), grow.Grow(plain.Bounds()); got != want {
		t.Errorf("a plain widget's ring covers %v, want its box grown, %v", got, want)
	}
	part := render.Rect{X: 20, Y: 15, W: 30, H: 10}
	ringed := ringedPart{DrawingArea: NewDrawingArea(0, 0), part: part}
	ringed.Arrange(render.Rect{X: 10, Y: 10, W: 100, H: 40})
	if got, want := FocusRingRect(ringed), grow.Grow(part); got != want {
		t.Errorf("a focus ringer's ring covers %v, want the part it names grown, %v", got, want)
	}
}
