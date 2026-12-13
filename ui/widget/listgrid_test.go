package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// boxRows builds every row afresh as a Box, the way an app's list of
// file rows does.
type boxRows struct{ face render.Font }

func (m boxRows) Len() int { return 400 }
func (m boxRows) Row(i int) *Box {
	return NewBox(Row, 4, 2).Append(NewLabel(TextFace{Font: m.face, Px: 14}, fmt.Sprintf("file %d", i), 0), false)
}

func TestAListStepBringingInNewRowsMovesItsPixels(t *testing.T) {
	face := entryFace(t)
	for _, step := range []struct {
		name string
		do   func(l *List)
	}{
		{"wheel", func(l *List) { l.ScrollBy(0, 1) }},
		{"touchpad", func(l *List) { l.ScrollPixels(0, 7.3) }},
	} {
		for _, num := range []int{120, 180} {
			l := NewList[*Box](boxRows{face: face}, 24)
			moves, painted := movedFrame(t, l, 400, 300, num, func() { step.do(l) })
			if len(moves) != 1 {
				t.Errorf("%s at scale %d/120: moves %+v, want the step copied", step.name, num, moves)
				continue
			}
			if dy := moves[0].DY; dy*num%120 != 0 {
				t.Errorf("%s at scale %d/120: moved %d logical px, between device pixels", step.name, num, dy)
			}
			if full := 400 * 300 * num * num / 120 / 120; painted*2 > full {
				t.Errorf("%s at scale %d/120: repainted %d of %d device px, want the strip it exposed and the rows that came in", step.name, num, painted, full)
			}
		}
	}
}

func TestListOffsetsKeepToTheDeviceGrid(t *testing.T) {
	l := NewList[*Box](boxRows{face: entryFace(t)}, 24)
	SetDeviceScale(l, render.DeviceScale{Num: 180, Denom: 120})
	r := render.Rect{W: 400, H: 300}
	SizeWithin(l, Size{W: r.W, H: r.H})
	l.Arrange(r)
	moved := 0.0
	for range 25 {
		l.ScrollPixels(0, 1)
		moved++
		if l.offY%2 != 0 {
			t.Fatalf("offset %d at scale 1.5 is between device pixels", l.offY)
		}
		if float64(l.offY) > moved || moved-float64(l.offY) >= 2 {
			t.Fatalf("after %v px of motion the offset is %d: the remainder must carry", moved, l.offY)
		}
	}
	l.setOffset(1 << 20)
	if want := l.scrollMax(); l.offY != want || l.offY%2 != 0 {
		t.Errorf("scrolled to the end at %d, want the scrolled extent's end %d on the device grid", l.offY, want)
	}
	SetDeviceScale(l, render.DeviceScale{Num: 120, Denom: 120})
	l.setOffset(37)
	if l.offY != 37 {
		t.Errorf("SetOffset(37) at scale 1 landed on %d", l.offY)
	}
}
