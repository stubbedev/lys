package harness

import (
	"errors"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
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

func (r *inputRig) refreshesOf(commits int, commit func(i int)) uint64 {
	r.t.Helper()
	r.c.Sync()
	before := r.pointerRefreshes()
	for i := range commits {
		commit(i)
	}
	r.c.Sync()
	return r.pointerRefreshes() - before
}

func TestAnAnimatedCursorLeavesThePointerAlone(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.expect("kb_enter win", "enter win 80,50", "frame")
	cursor := r.c.Surface()
	colours := [][3]byte{{0, 0, 0xff}, {0, 0xff, 0}}
	draw := func(i int, requests ...func() error) {
		c := colours[i%len(colours)]
		send(t, append([]func() error{
			func() error {
				return cursor.Attach(r.c.Buffer(image.Pt(8, 8), 0, testclient.Fill(c[0], c[1], c[2])), 0, 0)
			},
			func() error { return cursor.DamageBuffer(0, 0, 8, 8) },
			cursor.Commit,
		}, requests...)...)
	}
	draw(0, func() error { return r.in.Pointer.SetCursor(r.in.Serial, cursor, 4, 4) }, r.c.Display.Flush)
	r.h.Eventually("the client cursor on the pointer", showing(77, 47, [3]byte{0xff, 0, 0}))
	const frames = 5
	if got := r.refreshesOf(frames, func(i int) { draw(i+1, r.c.Display.Flush) }); got != 0 {
		t.Fatalf("%d frames of an animated cursor refreshed the pointer %d times, want none", frames, got)
	}
	r.h.Eventually("the cursor's last frame on the pointer", showing(77, 47, [3]byte{0, 0xff, 0}))
	r.heardNothing("the pointer under an animated cursor")
}

func TestADragIconRedrawLeavesThePointerAlone(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	a := join(t, h, "a")
	r := &inputRig{t: t, h: h, c: a.c, in: a.in, w: a.w}
	r.moveOn(0, 20, 50)
	a.seen(t, "the pointer over a", func() bool { return slices.Contains(a.in.Log, "motion 20,50") })
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		return leftButton(b, true)
	})
	a.seen(t, "the press", func() bool { return a.in.Press != 0 })
	dragged := a.c.DataSource(map[string]string{mediatype.Text: "x"})
	icon := a.c.Surface()
	draw := func(c [3]byte) {
		if err := errors.Join(icon.Attach(a.c.Buffer(image.Pt(6, 6), 0, testclient.Fill(c[0], c[1], c[2])), 0, 0), icon.DamageBuffer(0, 0, 6, 6), icon.Commit(), a.c.Display.Flush()); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(dragged.Data.SetActions(cw.WlDataDeviceManagerDndActionCopy), a.cb.Device.StartDrag(dragged.Data, a.w.Surface, icon, a.in.Press)); err != nil {
		t.Fatal(err)
	}
	draw([3]byte{0x80, 0x80, 0x80})
	h.Eventually("the drag icon at the pointer", showing(22, 52, gray))
	const redraws = 4
	if got := r.refreshesOf(redraws, func(i int) { draw([3]byte{0x80, 0x80, byte(0x81 + i)}) }); got != 0 {
		t.Fatalf("%d redraws of a drag icon refreshed the pointer %d times, want none", redraws, got)
	}
	h.Eventually("the drag icon's last redraw at the pointer", showing(22, 52, [3]byte{0x80 + redraws, 0x80, 0x80}))
}

func TestAnInputMethodPopupRefreshesThePointerOnlyWhenItsPlacementChanged(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	ty, p := popupUnderTheTextCursor(t, h)
	r := &inputRig{t: t, h: h, c: p.c, in: p.in}
	r.moveOn(0, 55, 40)
	ty.seen(t, "the pointer over the editor beside the popup", func() bool { return slices.Contains(ty.in.Log, "motion 55,40") })
	p.c.Sync()
	r.seen = len(p.in.Log)

	const redraws = 4
	if got := r.refreshesOf(redraws, func(int) { p.draw(t, image.Pt(20, 10)) }); got != 0 {
		t.Fatalf("%d same-size redraws of an input method popup refreshed the pointer %d times, want none", redraws, got)
	}
	r.heardNothing("the pointer beside a redrawing popup")

	p.draw(t, image.Pt(30, 10))
	r.expect("enter popup 25,4", "frame")
	p.draw(t, image.Pt(30, 10))
	r.heardNothing("the popup redrawn at its new size")
	p.draw(t, image.Pt(20, 10))
	r.expect("leave popup", "frame")
}

func pointerOverTheEditor(t *testing.T, h *Harness, ty *typist, p *inputPopup) *inputRig {
	t.Helper()
	r := &inputRig{t: t, h: h, c: p.c, in: p.in}
	r.moveOn(0, 35, 40)
	ty.seen(t, "the pointer over the editor", func() bool { return slices.Contains(ty.in.Log, "motion 35,40") })
	p.c.Sync()
	r.seen = len(p.in.Log)
	return r
}

func TestAnInputMethodPopupShownUnderAStillPointerIsEntered(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	ty, p := drawnInputPopup(t, h)
	r := pointerOverTheEditor(t, h, ty, p)
	r.heardNothing("the pointer beside a popup of an inactive input method")

	showUnderTheTextCursor(t, h, ty, p)
	r.expect("enter popup 5,4", "frame")
	ty.commit(t, ty.ti.Disable)
	r.expect("leave popup", "frame")
}

func TestAnInputMethodPopupMovedAwayByTheTextCursorLeavesThePointer(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	ty, p := drawnInputPopup(t, h)
	r := pointerOverTheEditor(t, h, ty, p)
	showUnderTheTextCursor(t, h, ty, p)
	r.expect("enter popup 5,4", "frame")

	ty.commit(t, func() error { return ty.ti.SetCursorRectangle(90, 20, 2, 16) })
	r.expect("leave popup", "frame")
	h.Eventually("the popup under the moved text cursor", showing(91+1, 36+1, [3]byte{0xff, 0, 0xff}))
}

func TestATextInputCommitThatKeepsTheCursorRectangleLeavesThePointerAlone(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	ty, p := drawnInputPopup(t, h)
	r := pointerOverTheEditor(t, h, ty, p)
	showUnderTheTextCursor(t, h, ty, p)
	r.expect("enter popup 5,4", "frame")

	editor := &inputRig{t: t, h: h, c: ty.c, in: ty.in}
	const commits = 4
	got := editor.refreshesOf(commits, func(i int) {
		ty.commit(t,
			func() error { return ty.ti.SetSurroundingText(strings.Repeat("a", i+1), int32(i+1), int32(i+1)) },
			func() error { return ty.ti.SetCursorRectangle(30, 20, 2, 16) })
	})
	if got != 0 {
		t.Fatalf("%d text input commits with an unchanged cursor rectangle refreshed the pointer %d times, want none", commits, got)
	}
	r.heardNothing("the pointer over a popup that stayed in place")
}
