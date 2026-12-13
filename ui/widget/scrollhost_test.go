package widget

import (
	"bytes"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// movedFrame lays root out and paints it whole at w x h logical pixels
// and device scale num/120, runs change, and draws the next frame as a
// window draws it: each move at a whole device step copied in place,
// any other owed whole, and the owed rects repainted. It fails unless
// that frame matches root painted whole afresh, and returns the moves
// and the device pixels it repainted, each once however many owed
// rects hold it, as a window paints their disjoint region.
func movedFrame(t *testing.T, root Widget, w, h, num int, change func()) ([]ScrollMove, int) {
	t.Helper()
	f := movedFrames(t, root, w, h, num, change)[0]
	return f.moves, f.painted
}

// movedFrameStat is what one frame movedFrames drew moved and repainted.
type movedFrameStat struct {
	moves   []ScrollMove
	painted int
}

// movedFrames is movedFrame drawing one frame after each change in
// turn, each matching root painted whole afresh, and returns each
// frame's moves and the device pixels it repainted.
func movedFrames(t *testing.T, root Widget, w, h, num int, changes ...func()) []movedFrameStat {
	t.Helper()
	dw, dh := w*num/120, h*num/120
	stride := render.Stride(dw)
	bg := Current().Bg
	paint := func(cv *render.Canvas, regions []render.Rect) {
		for _, region := range regions {
			prev := cv.PushClipDevice(region)
			cv.ClearDevice(region, bg)
			cv.BeginOverlays()
			root.Paint(cv)
			cv.FlushOverlays()
			cv.PopClip(prev)
		}
	}
	layout := func() {
		SetDeviceScale(root, render.DeviceScale{Num: num, Denom: 120})
		for range 2 {
			SizeWithin(root, Size{W: w, H: h})
			root.Arrange(render.Rect{W: w, H: h})
		}
	}
	full := []render.Rect{{W: dw, H: dh}}
	buf := make([]byte, stride*dh)
	cv := render.NewScaled(buf, stride, dw, dh, render.DeviceScale{Num: num, Denom: 120})
	var damage DamageCollector
	layout()
	damage.CollectFrame(root)
	paint(cv, full)

	want := make([]byte, stride*dh)
	stats := make([]movedFrameStat, 0, len(changes))
	for _, change := range changes {
		change()
		layout()
		rects, frameMoves, _ := damage.CollectFrame(root)
		moves := append([]ScrollMove(nil), frameMoves...)
		var owed []render.Rect
		for _, m := range moves {
			view := render.MapRect(m.View, render.DeviceScale{Num: num, Denom: 120})
			if m.DX*num%120 != 0 || m.DY*num%120 != 0 {
				owed = append(owed, view)
				continue
			}
			moveDevice(buf, stride, view, m.DX*num/120, m.DY*num/120)
		}
		for _, r := range rects {
			if d := render.MapRect(r, render.DeviceScale{Num: num, Denom: 120}).Intersect(full[0]); !d.Empty() {
				owed = append(owed, d)
			}
		}
		paint(cv, owed)
		stats = append(stats, movedFrameStat{moves: moves, painted: coveredArea(owed, dw, dh)})

		clear(want)
		paint(render.NewScaled(want, stride, dw, dh, render.DeviceScale{Num: num, Denom: 120}), full)
		if !bytes.Equal(buf, want) {
			for i := range buf {
				if buf[i] != want[i] {
					px := i / 4
					t.Fatalf("the moved frame differs from a whole repaint first at device (%d, %d); moves %+v, owed %+v", px%dw, px/dw, moves, owed)
				}
			}
		}
	}
	return stats
}

// coveredArea is how many of a w x h frame's pixels the rects cover.
func coveredArea(rects []render.Rect, w, h int) int {
	covered := make([]bool, w*h)
	n := 0
	for _, r := range rects {
		r = r.Intersect(render.Rect{W: w, H: h})
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				if !covered[y*w+x] {
					covered[y*w+x] = true
					n++
				}
			}
		}
	}
	return n
}

// moveDevice copies area's pixels in buf by dx, dy, dropping what falls
// outside area, as a window's buffer copy does.
func moveDevice(buf []byte, stride int, area render.Rect, dx, dy int) {
	to := render.Rect{X: area.X + dx, Y: area.Y + dy, W: area.W, H: area.H}.Intersect(area)
	if to.Empty() {
		return
	}
	for i := range to.H {
		y := to.Y + i
		if dy > 0 {
			y = to.Y + to.H - 1 - i
		}
		at := y*stride + to.X*4
		from := (y-dy)*stride + (to.X-dx)*4
		copy(buf[at:at+to.W*4], buf[from:from+to.W*4])
	}
}

// pageScroll is a settings page's shape: a clamped column of items in a
// scroll, shown in a stack under an overlay that floats a button over
// the page's top right corner.
func pageScroll(t *testing.T) (root Widget, sc *Scroll, stack *Stack, items []*Item) {
	t.Helper()
	col, items := itemColumn(t, 40)
	sc = NewScroll(NewClamp(500, col))
	sc.VerticalOnly = true
	stack = NewStack()
	stack.Add("page", sc)
	stack.Add("other", NewBox(Column, 0, 0))
	stack.Show("page")
	close := NewButton(NewLabel(TextFace{Font: entryFace(t), Px: 14}, "x", 0), 4, 4)
	return NewOverlay().Append(stack).AppendAligned(close, AlignEnd, AlignStart), sc, stack, items
}

func itemColumn(t *testing.T, rows int) (*Box, []*Item) {
	t.Helper()
	sc, items := itemScroll(t, rows)
	col, ok := sc.child.(*Box)
	if !ok {
		t.Fatalf("itemScroll's child is a %T", sc.child)
	}
	sc.SetChild(nil)
	return col, items
}

func TestAScrolledPageMovesUnderItsHosts(t *testing.T) {
	face := entryFace(t)
	for name, build := range map[string]func(t *testing.T) (Widget, *Scroll){
		"a stack under an overlay with a floating button": func(t *testing.T) (Widget, *Scroll) {
			root, sc, _, _ := pageScroll(t)
			return root, sc
		},
		"a sidebar beside it": func(t *testing.T) (Widget, *Scroll) {
			root, sc, _, _ := pageScroll(t)
			return NewSidebar(face, root), sc
		},
		"a label below repainting on the step": func(t *testing.T) (Widget, *Scroll) {
			root, sc, _, items := pageScroll(t)
			items[0].desc.Invalidate()
			return root, sc
		},
	} {
		t.Run(name, func(t *testing.T) {
			root, sc := build(t)
			moves, painted := movedFrame(t, root, 640, 360, 120, func() { sc.SetOffset(0, 30) })
			if len(moves) != 1 || moves[0].DY != -30 {
				t.Fatalf("moves %+v, want the page moved up by 30", moves)
			}
			if limit := 640 * 360 / 4; painted > limit {
				t.Errorf("repainted %d px, want the exposed strip and the button, at most %d", painted, limit)
			}
		})
	}
}

func TestAScrollStepMovesPastAnEmptyBox(t *testing.T) {
	col, _ := itemColumn(t, 30)
	col.InsertAt(3, NewBox(Column, 0, 0), false)
	sc := NewScroll(col)
	moves, _ := movedFrame(t, sc, 400, 300, 120, func() { sc.SetOffset(0, 20) })
	if len(moves) != 1 {
		t.Errorf("moves %+v, want the view moved past the empty box", moves)
	}
}

func TestAScrollRepaintsItsViewWhenItCannotMove(t *testing.T) {
	for name, tc := range map[string]struct {
		build  func(t *testing.T) (Widget, *Scroll, func())
		reason string
	}{
		"the stack switching pages": {func(t *testing.T) (Widget, *Scroll, func()) {
			root, sc, stack, _ := pageScroll(t)
			stack.SetTransition(StackCrossfade, time.Second)
			return root, sc, func() {
				stack.Show("other")
				stack.Show("page")
			}
		}, "a switch paints the page through a layer"},
		"a row changing its layout": {func(t *testing.T) (Widget, *Scroll, func()) {
			root, sc, _, items := pageScroll(t)
			return root, sc, func() { items[2].SetDescription("Short.") }
		}, "the column lays out again"},
		"content hanging paint past the clip": {func(t *testing.T) (Widget, *Scroll, func()) {
			root, sc, _, items := pageScroll(t)
			items[1].AddTrailing(&escaping{})
			return root, sc, func() {}
		}, "the copy would carry what the clip does not hold"},
	} {
		t.Run(name, func(t *testing.T) {
			root, sc, before := tc.build(t)
			moves, _ := movedFrame(t, root, 640, 360, 120, func() {
				before()
				sc.SetOffset(0, 30)
			})
			if len(moves) != 0 {
				t.Errorf("moved %+v, want the view repainted: %s", moves, tc.reason)
			}
		})
	}
}

// escaping paints a band on the frame's top layer, past any clip, as an
// open dropdown hangs its list.
type escaping struct{ Base }

func (e *escaping) Measure(Axis, int) Sizes { return FixedSizes(10) }

func (e *escaping) Paint(cv *render.Canvas) {
	b := e.Bounds()
	cv.Overlay(func(cv *render.Canvas) {
		cv.FillRect(render.Rect{X: b.X, Y: b.Y + b.H, W: 40, H: 200}, render.RGB(200, 0, 0))
	})
}

func (e *escaping) HitTest(Point) Widget { return nil }
