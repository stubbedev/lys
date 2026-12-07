package harness

import (
	"errors"
	"image"
	"testing"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

func dockUnderThePointer(t *testing.T) (*inputRig, *testclient.Window) {
	t.Helper()
	h := Start(t, small)
	c := testclient.Connect(t, h.Socket())
	_, in := c.Seat()
	dock := c.Layer(testclient.LayerSpec{
		Layer:  cwlr.ZwlrLayerShellV1LayerTop,
		Anchor: cwlr.ZwlrLayerSurfaceV1AnchorBottom,
		Size:   image.Pt(40, 2),
	}, testclient.Fill(barColor[2], barColor[1], barColor[0]))
	in.Name(dock.Surface, "dock")
	dock.AwaitMapped("the dock to map")
	r := &inputRig{t: t, h: h, c: c, in: in}
	r.moveOn(0, 80, 99)
	r.expect("enter dock 20,1", "frame")
	return r, dock
}

func (r *inputRig) pointerRefreshes() uint64 {
	r.t.Helper()
	var n uint64
	r.h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		n = c.PointerRefreshes()
		return nil
	})
	return n
}

func (r *inputRig) setInputRegion(s *cw.WlSurface, rects ...image.Rectangle) {
	r.t.Helper()
	var g *cw.WlRegion
	if rects != nil {
		var err error
		if g, err = r.c.Compositor.CreateRegion(); err != nil {
			r.t.Fatal(err)
		}
		for _, b := range rects {
			if err := g.Add(int32(b.Min.X), int32(b.Min.Y), int32(b.Dx()), int32(b.Dy())); err != nil {
				r.t.Fatal(err)
			}
		}
	}
	if err := errors.Join(s.SetInputRegion(g), s.Commit()); err != nil {
		r.t.Fatal(err)
	}
}

func TestALayerRedrawingAtTheSameSizeLeavesThePointerAlone(t *testing.T) {
	t.Parallel()
	r, dock := dockUnderThePointer(t)
	frames, before := dock.Frames, r.pointerRefreshes()
	r.c.DispatchUntil("three redraws of the dock", func() bool { return dock.Frames >= frames+3 })
	r.c.Sync()
	if got := r.pointerRefreshes(); got != before {
		t.Fatalf("%d same-size redraws of the dock refreshed the pointer %d times, want none", dock.Frames-frames, got-before)
	}
	r.heardNothing("the pointer over a redrawing dock")

	if err := errors.Join(dock.Layer.SetSize(60, 30), dock.Surface.Commit(), r.c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	r.expect("motion 30,29", "frame")
	if got := r.pointerRefreshes(); got == before {
		t.Fatal("the dock grew under the pointer without a pointer refresh")
	}
}

func TestAnInputRegionChangeMovesPointerFocusAtOnce(t *testing.T) {
	t.Parallel()
	t.Run("toplevel", func(t *testing.T) {
		t.Parallel()
		r := startInput(t)
		r.expect("kb_enter win", "enter win 80,50", "frame")
		r.setInputRegion(r.w.Surface, image.Rect(0, 0, 40, 100))
		r.expect("leave win", "frame")
		r.setInputRegion(r.w.Surface, image.Rect(0, 0, 40, 100))
		r.heardNothing("the same input region again")
		r.setInputRegion(r.w.Surface)
		r.expect("enter win 80,50", "frame")
	})
	t.Run("layer", func(t *testing.T) {
		t.Parallel()
		r, dock := dockUnderThePointer(t)
		r.setInputRegion(dock.Surface, image.Rect(0, 0, 10, 2))
		r.expect("leave dock", "frame")
		r.setInputRegion(dock.Surface, image.Rect(0, 0, 10, 2))
		r.heardNothing("the same input region again")
		r.setInputRegion(dock.Surface)
		r.expect("enter dock 20,1", "frame")
	})
	t.Run("subsurface", func(t *testing.T) {
		t.Parallel()
		r := startInput(t)
		r.expect("kb_enter win", "enter win 80,50", "frame")
		r.child()
		r.expect("leave win", "enter child 0,50", "frame")
		r.setInputRegion(r.childSurface, image.Rect(40, 0, 80, 100))
		r.expect("leave child", "enter win 80,50", "frame")
	})
}

func TestARestackedSubsurfaceMovesPointerFocusAtOnce(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.expect("kb_enter win", "enter win 80,50", "frame")
	r.child()
	r.expect("leave win", "enter child 0,50", "frame")
	if err := errors.Join(r.childSub.PlaceBelow(r.w.Surface), r.w.Surface.Commit()); err != nil {
		t.Fatal(err)
	}
	r.expect("leave child", "enter win 80,50", "frame")
	if err := errors.Join(r.childSub.PlaceBelow(r.w.Surface), r.w.Surface.Commit()); err != nil {
		t.Fatal(err)
	}
	r.heardNothing("the same stacking again")
	if err := errors.Join(r.childSub.PlaceAbove(r.w.Surface), r.w.Surface.Commit()); err != nil {
		t.Fatal(err)
	}
	r.expect("leave win", "enter child 0,50", "frame")
}
