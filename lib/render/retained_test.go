package render

import "testing"

// recordedFrame is what a recording of src drawn at the origin hands its
// player.
func recordedFrame(t *testing.T, src *RetainedCanvas) RetainedFrame {
	t.Helper()
	r := src.Rect()
	rec := NewRecorder(r.W, r.H, DeviceScale{Num: 1, Denom: 1})
	rec.DrawRetained(src, 0, 0)
	l := rec.Recording()
	defer l.End()
	if len(l.args) != 1 || l.args[0].kind != opRetained {
		t.Fatalf("drawing a retained canvas recorded %d calls, want one", len(l.args))
	}
	return l.args[0].retained
}

// A retained canvas tells each recorded frame what changed since the
// one before it: the first frame all of it, an unchanged frame nothing,
// and after draws the union of their clips.
func TestARetainedCanvasRecordsWhatChangedSinceTheLastFrame(t *testing.T) {
	src := NewRetainedCanvas(40, 30, DeviceScale{Num: 1, Denom: 1})
	first := recordedFrame(t, src)
	if first.Dirty != src.Rect() || first.ID == 0 {
		t.Fatalf("the first frame of a new canvas is dirty in %v with identity %d, want all of %v and an identity", first.Dirty, first.ID, src.Rect())
	}
	same := recordedFrame(t, src)
	if same.Version != first.Version || same.DirtySince != first.Version || !same.Dirty.Empty() || same.ID != first.ID {
		t.Errorf("an unchanged canvas recorded version %d dirty %v since %d, want version %d, nothing since it", same.Version, same.Dirty, same.DirtySince, first.Version)
	}
	red := RGB(200, 30, 30)
	src.Draw(Rect{X: 4, Y: 5, W: 6, H: 7}, func(cv *Canvas) { cv.FillRect(cv.Rect(), red) })
	src.Draw(Rect{X: 20, Y: 2, W: 3, H: 3}, func(cv *Canvas) { cv.FillRect(cv.Rect(), red) })
	drawn := recordedFrame(t, src)
	if want := (Rect{X: 4, Y: 2, W: 19, H: 10}); drawn.Version == same.Version || drawn.DirtySince != same.Version || drawn.Dirty != want {
		t.Errorf("two draws recorded version %d dirty %v since %d, want a new version dirty %v since %d", drawn.Version, drawn.Dirty, drawn.DirtySince, want, same.Version)
	}
	if got := drawn.Canvas().get(3, 5); got != 0 {
		t.Errorf("a draw painted %v outside its clip", got)
	}
	if got := drawn.Canvas().get(4, 5); got != red {
		t.Errorf("a draw left %v inside its clip, want %v", got, red)
	}
}

// Draw clips to a logical rect at the canvas's scale.
func TestARetainedCanvasDrawClipsAtItsScale(t *testing.T) {
	src := NewRetainedCanvas(60, 45, DeviceScale{Num: 3, Denom: 2})
	recordedFrame(t, src)
	src.Draw(Rect{X: 2, Y: 2, W: 4, H: 4}, func(cv *Canvas) { cv.FillRect(Rect{W: 40, H: 30}, RGB(1, 2, 3)) })
	if got, want := recordedFrame(t, src).Dirty, MapRect(Rect{X: 2, Y: 2, W: 4, H: 4}, DeviceScale{Num: 3, Denom: 2}); got != want {
		t.Errorf("a draw at 3/2 is dirty in %v, want %v", got, want)
	}
}

// Resizing keeps the pixels both sizes share, clears the rest and
// dirties the whole new canvas.
func TestResizingARetainedCanvasKeepsTheOverlap(t *testing.T) {
	src := NewRetainedCanvas(10, 10, DeviceScale{Num: 1, Denom: 1})
	red := RGB(200, 30, 30)
	src.Draw(src.Rect(), func(cv *Canvas) { cv.FillRect(cv.Rect(), red) })
	recordedFrame(t, src)
	src.Resize(16, 8)
	f := recordedFrame(t, src)
	if f.Dirty != (Rect{W: 16, H: 8}) {
		t.Errorf("a resized canvas is dirty in %v, want all of it", f.Dirty)
	}
	if got := f.Canvas().get(9, 7); got != red {
		t.Errorf("the kept pixel (9, 7) is %v, want %v", got, red)
	}
	if got := f.Canvas().get(12, 3); got != 0 {
		t.Errorf("the new pixel (12, 3) is %v, want transparent", got)
	}
}

// A recording shows raster pixels only as a retained canvas, which
// knows when they change: a bare raster canvas panics.
func TestARecordingRefusesABareRasterCanvas(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("recording DrawCanvasDevice of a raster canvas did not panic")
		}
	}()
	rec := NewRecorder(10, 10, DeviceScale{Num: 1, Denom: 1})
	defer rec.Recording().End()
	rec.DrawCanvasDevice(New(make([]byte, Stride(4)*4), Stride(4), 4, 4), 0, 0)
}
