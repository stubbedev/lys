package harness

import (
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/ipc"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	cxdg "github.com/stubbedev/lys/wm/internal/protocol/client/xdgshell"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func restingFrames(t *testing.T, h *Harness, c *testclient.Client, ws ...*testclient.Window) []uint64 {
	t.Helper()
	for _, w := range ws {
		w.Stop()
	}
	c.Sync()
	return framesAtRest(h)
}

func framesAtRest(h *Harness) []uint64 {
	h.t.Helper()
	var frames []uint64
	h.Eventually("every output at rest", func(b *headless.Backend, c *compositor.Compositor) bool {
		frames = frames[:0]
		for _, o := range b.Outputs() {
			frames = append(frames, o.Frames())
		}
		return settled(b, c) && quiet(b, c) && !slices.ContainsFunc(c.Outputs(), c.Animating)
	})
	return frames
}

func framedSince(h *Harness, before []uint64) []bool {
	var framed []bool
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		for i, o := range b.Outputs() {
			framed = append(framed, o.Frames() != before[i] || o.FrameOwed())
		}
		return nil
	})
	return framed
}

func commitBuffer(t *testing.T, c *testclient.Client, s *cw.WlSurface, by, size image.Point, bgr [3]byte) {
	t.Helper()
	if err := errors.Join(
		s.Offset(int32(by.X), int32(by.Y)),
		s.Attach(c.Buffer(size, 0, testclient.Fill(bgr[0], bgr[1], bgr[2])), 0, 0),
		s.DamageBuffer(0, 0, int32(size.X), int32(size.Y)),
		s.Commit(),
		c.Display.Flush(),
	); err != nil {
		t.Fatal(err)
	}
}

func resizeOnTheFirstOutput(t *testing.T, h *Harness, resizes int, atRest func(*compositor.Compositor)) []uint64 {
	t.Helper()
	c := testclient.Connect(t, h.Socket())
	w := c.Window("resizing", quadrants)
	w.AwaitMapped("the window to map")
	before := restingFrames(t, h, c, w)
	h.Do(func(_ *headless.Backend, comp *compositor.Compositor) error {
		atRest(comp)
		return nil
	})
	for i := range resizes {
		commitBuffer(t, c, w.Surface, image.Point{}, image.Pt(100+4*i, 60+2*i), [3]byte{0, byte(0x40 + i), 0xff})
	}
	c.Sync()
	last := [3]byte{0xff, byte(0x40 + resizes - 1), 0}
	h.Eventually("the last size drawn", func(b *headless.Backend, comp *compositor.Compositor) bool {
		return pixel(snapshot(b.Outputs()[0]), 50, 40) == last && quiet(b, comp)
	})
	return before
}

func TestAWindowResizingOnOneOutputFramesOnlyThatOutput(t *testing.T) {
	t.Parallel()
	h := Start(t, small, small, small)
	const resizes = 4
	before := resizeOnTheFirstOutput(t, h, resizes, func(*compositor.Compositor) {})
	if got := framedSince(h, before); !slices.Equal(got, []bool{true, false, false}) {
		t.Fatalf("a window resizing %d times on the first output framed the outputs %v, want only the first", resizes, got)
	}
}

func TestAWindowResizingRedrawsTheMirrorOfItsOutputOnly(t *testing.T) {
	t.Parallel()
	h := StartWith(t, func(cfg *compositor.Config) {
		cfg.Outputs.Named = []compositor.OutputRule{
			{Match: wm.OutputMatch{Name: "HEADLESS-3"}, Mirror: &wm.OutputMatch{Name: "HEADLESS-1"}},
			{Match: wm.OutputMatch{Name: "HEADLESS-4"}, Mirror: &wm.OutputMatch{Name: "HEADLESS-2"}},
		}
	}, small, small, small, small)
	mirrorDraws := func(c *compositor.Compositor) [2]uint64 {
		var draws [2]uint64
		draws[0], _ = c.MirrorDraws("HEADLESS-3")
		draws[1], _ = c.MirrorDraws("HEADLESS-4")
		return draws
	}
	var was [2]uint64
	const resizes = 4
	before := resizeOnTheFirstOutput(t, h, resizes, func(c *compositor.Compositor) { was = mirrorDraws(c) })
	var now [2]uint64
	h.Eventually("the mirror of the first output redrawn", func(b *headless.Backend, c *compositor.Compositor) bool {
		now = mirrorDraws(c)
		return now[0] > was[0] && quiet(b, c)
	})
	if got := framedSince(h, before); !slices.Equal(got, []bool{true, false, true, false}) {
		t.Fatalf("a window resizing on the first output framed the outputs %v, want the first and its mirror only", got)
	}
	if now[1] != was[1] {
		t.Fatalf("the mirror of the second output drew %d times while only the first output changed", now[1]-was[1])
	}
}

func dragIconOnTheFirstOutput(t *testing.T, h *Harness) (*party, *cw.WlSurface) {
	t.Helper()
	a := join(t, h, "a")
	r := &inputRig{t: t, h: h, c: a.c, in: a.in, w: a.w}
	r.moveOn(0, 20, 50)
	a.seen(t, "the pointer over a", func() bool { return slices.Contains(a.in.Log, "motion 20,50") })
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		return leftButton(b, true)
	})
	a.seen(t, "the press", func() bool { return a.in.Press != 0 })
	dragged := a.c.DataSource(map[string]string{"text/plain": "x"})
	icon := a.c.Surface()
	if err := errors.Join(dragged.Data.SetActions(cw.WlDataDeviceManagerDndActionCopy), a.cb.Device.StartDrag(dragged.Data, a.w.Surface, icon, a.in.Press)); err != nil {
		t.Fatal(err)
	}
	commitBuffer(t, a.c, icon, image.Point{}, image.Pt(6, 6), [3]byte{0x80, 0x80, 0x80})
	h.Eventually("the drag icon at the pointer", showing(22, 52, gray))
	return a, icon
}

func TestADragIconRedrawFramesOnlyTheOutputItIsDrawnOn(t *testing.T) {
	t.Parallel()
	h := Start(t, small, small, small)
	a, icon := dragIconOnTheFirstOutput(t, h)
	before := restingFrames(t, h, a.c, a.w)
	const redraws = 4
	for i := range redraws {
		commitBuffer(t, a.c, icon, image.Point{}, image.Pt(6, 6), [3]byte{0x80, 0x80, byte(0x81 + i)})
	}
	a.c.Sync()
	h.Eventually("the drag icon's last redraw at the pointer", showing(22, 52, [3]byte{0x80 + redraws, 0x80, 0x80}))
	if got := framedSince(h, before); !slices.Equal(got, []bool{true, false, false}) {
		t.Fatalf("%d redraws of a drag icon on the first output framed the outputs %v, want only the first", redraws, got)
	}
}

func TestADragIconMovedToAnotherOutputFramesOnlyTheTwoOutputs(t *testing.T) {
	t.Parallel()
	h := Start(t, small, small, small)
	a, icon := dragIconOnTheFirstOutput(t, h)
	before := restingFrames(t, h, a.c, a.w)
	commitBuffer(t, a.c, icon, image.Pt(160, 0), image.Pt(6, 6), [3]byte{0, 0xff, 0})
	a.c.Sync()
	h.Eventually("the drag icon moved to the second output", func(b *headless.Backend, c *compositor.Compositor) bool {
		return pixel(snapshot(b.Outputs()[1]), 22, 52) == [3]byte{0, 0xff, 0} && pixel(snapshot(b.Outputs()[0]), 22, 52) != gray && quiet(b, c)
	})
	if got := framedSince(h, before); !slices.Equal(got, []bool{true, true, false}) {
		t.Fatalf("a drag icon moving from the first output to the second framed the outputs %v, want only those two", got)
	}
}

func TestAClientCursorCommitFramesNoOutputItIsNotOn(t *testing.T) {
	t.Parallel()
	r := inputOn(t, StartWithCursorPlanes(t, plane, func(*compositor.Config) {}, small, small, small))
	r.expect("kb_enter win", "enter win 80,50", "frame")
	cursor := r.c.Surface()
	commitBuffer(t, r.c, cursor, image.Point{}, image.Pt(8, 8), [3]byte{0, 0, 0xff})
	if err := r.in.Pointer.SetCursor(r.in.Serial, cursor, 4, 4); err != nil {
		t.Fatal(err)
	}
	r.c.Sync()
	r.h.Eventually("the client cursor on the plane", func(b *headless.Backend, c *compositor.Compositor) bool {
		return b.Outputs()[0].Cursor().Visible() && showing(77, 47, [3]byte{0xff, 0, 0})(b, c)
	})
	before := restingFrames(t, r.h, r.c, r.w)
	images := planeOf(r.h).images
	const redraws = 4
	for i := range redraws {
		commitBuffer(t, r.c, cursor, image.Point{}, image.Pt(8, 8), [3]byte{0, byte(0x80 + i), 0xff})
		r.c.Sync()
	}
	r.h.Eventually("the cursor's last frame on the plane", showing(77, 47, [3]byte{0xff, 0x80 + redraws - 1, 0}))
	if got := planeOf(r.h).images; got != images+redraws {
		t.Fatalf("%d cursor commits loaded %d plane images, want %d", redraws, got-images, redraws)
	}
	if got := framedSince(r.h, before); got[1] || got[2] {
		t.Fatalf("%d commits of a cursor on the first output framed the outputs %v, want neither of the others", redraws, got)
	}
}

func softwareCursorMoved(t *testing.T, from image.Point, move func(*Harness), to image.Point) []bool {
	t.Helper()
	h := Start(t, small, small, small)
	h.pointAt(0, float64(from.X), float64(from.Y))
	h.Eventually("the pointer at its start", func(_ *headless.Backend, c *compositor.Compositor) bool {
		x, y := c.Cursor()
		return image.Pt(int(x), int(y)) == from
	})
	before := framesAtRest(h)
	move(h)
	h.Eventually("the cursor drawn where the pointer went", func(b *headless.Backend, c *compositor.Compositor) bool {
		x, y := c.Cursor()
		return image.Pt(int(x), int(y)) == to && quiet(b, c)
	})
	return framedSince(h, before)
}

func TestASoftwareCursorMovingOnOneOutputFramesOnlyThatOutput(t *testing.T) {
	t.Parallel()
	const moves = 4
	got := softwareCursorMoved(t, image.Pt(40, 40), func(h *Harness) { h.push(5, 3, moves) }, image.Pt(40+5*moves, 40+3*moves))
	if !slices.Equal(got, []bool{true, false, false}) {
		t.Fatalf("a software cursor moving %d times on the first output framed the outputs %v, want only the first", moves, got)
	}
}

func TestASoftwareCursorCrossingToAnotherOutputFramesOnlyTheTwoOutputs(t *testing.T) {
	t.Parallel()
	got := softwareCursorMoved(t, image.Pt(150, 50), func(h *Harness) { h.push(20, 0, 1) }, image.Pt(170, 50))
	if !slices.Equal(got, []bool{true, true, false}) {
		t.Fatalf("a software cursor crossing from the first output to the second framed the outputs %v, want only those two", got)
	}
}

func rectOf(c *compositor.Compositor, title string) image.Rectangle {
	for _, w := range c.Snapshot().Windows {
		if w.Title == title {
			return ipc.RectangleOf(w.Rect)
		}
	}
	return image.Rectangle{}
}

func openOnTheFirstOutput(t *testing.T, h *Harness, c *testclient.Client, titles ...string) []*testclient.Window {
	t.Helper()
	ws := make([]*testclient.Window, 0, len(titles))
	for _, title := range titles {
		w := c.Window(title, quadrants)
		w.AwaitMapped(title + " to map")
		ws = append(ws, w)
	}
	h.Eventually("every window placed on the first output", func(_ *headless.Backend, comp *compositor.Compositor) bool {
		placed := 0
		for _, w := range comp.Snapshot().Windows {
			if r := ipc.RectangleOf(w.Rect); r.Max.X <= small.Size.X && !r.Empty() {
				placed++
			}
		}
		return placed == len(titles) && !comp.Holding()
	})
	return ws
}

func TestAWindowResizedInteractivelyOnOneOutputFramesOnlyThatOutput(t *testing.T) {
	t.Parallel()
	h := StartWith(t, clientDragConfig, small, small, small)
	c := testclient.Connect(t, h.Socket())
	seat, in := c.Seat()
	ws := openOnTheFirstOutput(t, h, c, "left", "right")
	left := ws[0]
	serial := pressOn(h, c, in, image.Pt(40, 50))
	request(t, c, func() error { return left.Toplevel.Resize(seat, serial, cxdg.XdgToplevelResizeEdgeRight) })
	h.Eventually("the resize begun", func(_ *headless.Backend, comp *compositor.Compositor) bool { return comp.Dragging() })
	before := restingFrames(t, h, c, ws...)
	const steps = 3
	for i := range steps {
		h.movePointer(image.Pt(50+10*i, 50))
	}
	c.DispatchUntil("the left tile grown by the resize", func() bool { return left.Logical == image.Pt(110, 100) })
	c.Sync()
	h.Eventually("the resize drawn", func(b *headless.Backend, comp *compositor.Compositor) bool {
		return !comp.Holding() && quiet(b, comp)
	})
	got := framedSince(h, before)
	h.button(false)
	if !slices.Equal(got, []bool{true, false, false}) {
		t.Fatalf("a window resized in %d steps on the first output framed the outputs %v, want only the first", steps, got)
	}
}

func TestAWindowMovedToAnotherOutputFramesOnlyTheTwoOutputs(t *testing.T) {
	t.Parallel()
	h := Start(t, small, small, small)
	c := testclient.Connect(t, h.Socket())
	ws := openOnTheFirstOutput(t, h, c, "stays", "moves")
	before := restingFrames(t, h, c, ws...)
	h.dispatch("movetooutput HEADLESS-2")
	h.Eventually("the window on the second output", func(b *headless.Backend, comp *compositor.Compositor) bool {
		r := rectOf(comp, "moves")
		return r.Min.X >= small.Size.X && r.Max.X <= 2*small.Size.X && !comp.Holding() && quiet(b, comp) && !slices.ContainsFunc(comp.Outputs(), comp.Animating)
	})
	if got := framedSince(h, before); !slices.Equal(got, []bool{true, true, false}) {
		t.Fatalf("a window moved from the first output to the second framed the outputs %v, want only those two", got)
	}
}

func TestALayoutChangeThatChangesNothingShownFramesNoOutput(t *testing.T) {
	t.Parallel()
	h := Start(t, small, small, small)
	c := testclient.Connect(t, h.Socket())
	ws := openOnTheFirstOutput(t, h, c, "alone")
	before := restingFrames(t, h, c, ws...)
	var updates uint64
	h.Do(func(_ *headless.Backend, comp *compositor.Compositor) error {
		updates = comp.StateUpdates()
		return nil
	})
	h.dispatch("equalize")
	h.Eventually("the layout updated", func(b *headless.Backend, comp *compositor.Compositor) bool {
		return comp.StateUpdates() > updates && quiet(b, comp)
	})
	if got := framedSince(h, before); slices.Contains(got, true) {
		t.Fatalf("a layout update that moved nothing framed the outputs %v, want none", got)
	}
}

func TestALayoutChangeFramesTheOutputShowingTheWindowInTheSwitcher(t *testing.T) {
	t.Parallel()
	h := StartWith(t, func(cfg *compositor.Config) {
		cfg.Switcher.OpenDelay = 0
		withBinds(t, bindSpec{chord: "ALT + Tab", action: "switcher next"})(cfg)
	}, small, small, small)
	c := testclient.Connect(t, h.Socket())
	ws := openOnTheFirstOutput(t, h, c, "grows", "stays", "moves")
	h.dispatch("movetooutput HEADLESS-2")
	h.Eventually("the window on the second output", func(_ *headless.Backend, comp *compositor.Compositor) bool {
		return rectOf(comp, "moves").Min.X >= small.Size.X
	})
	h.key(keyAlt, true)
	h.tap(keyTab)
	h.Eventually("the switcher on the second output", func(b *headless.Backend, comp *compositor.Compositor) bool {
		return comp.SwitcherOpen() && comp.SwitcherFrames() > 0 && b.Outputs()[1].Frames() > 0
	})
	before := restingFrames(t, h, c, ws...)
	grows := h.titledRect("grows")
	request(t, c, func() error { return ws[0].Toplevel.SetMaximized() })
	h.Eventually("the first output's window maximized", func(b *headless.Backend, comp *compositor.Compositor) bool {
		return rectOf(comp, "grows") != grows && !comp.Holding() && quiet(b, comp)
	})
	got := framedSince(h, before)
	h.key(keyAlt, false)
	if !slices.Equal(got, []bool{true, true, false}) {
		t.Fatalf("a window maximized on the first output while the switcher on the second showed it framed the outputs %v, want those two", got)
	}
}
