package app

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

func preparedHarness(root widget.Widget) (h *paintHarness, ready *bool, asked *int) {
	h, ready, asked = newPaintHarness(root, 120, 60), new(bool), new(int)
	h.wnd.cfg.prepare = func() bool {
		*asked++
		return *ready
	}
	return h, ready, asked
}

func TestAWindowKeepsTheFrameItShowsUntilTheNextIsPrepared(t *testing.T) {
	label := widget.NewSpacer(40, 20)
	h, ready, asked := preparedHarness(label)
	w := h.wnd
	*ready = true
	h.frame()
	if h.surf.commits != 1 || !w.damage.Empty() {
		t.Fatalf("%d commits, damage owed %v after a prepared frame", h.surf.commits, !w.damage.Empty())
	}

	*ready = false
	label.InvalidateRect(render.Rect{X: 4, Y: 4, W: 10, H: 10})
	for range 3 {
		h.frame()
	}
	if h.surf.commits != 1 {
		t.Errorf("unprepared frames made %d commits over the frame shown, want none", h.surf.commits-1)
	}
	if w.damage.Empty() || !w.dirty {
		t.Fatal("the held frame's damage was not kept")
	}

	*ready = true
	painted, _ := h.frame()
	if h.surf.commits != 2 || painted == 0 || !w.damage.Empty() {
		t.Errorf("once prepared: %d commits, %d px painted, damage owed %v; want the owed frame out", h.surf.commits, painted, !w.damage.Empty())
	}

	before := *asked
	h.frame()
	if *asked != before {
		t.Error("a pass with nothing to paint asked for the content")
	}
}

func TestAWindowWaitingForItsContentHoldsUpNoOther(t *testing.T) {
	now := time.Unix(1000, 0)
	a := NewTestApplication(t, wlsession.Unconnected(), pinnedClock(func() time.Time { return now }))
	a.step = func() error { return nil }
	var wakes []time.Duration
	a.wake = func(d time.Duration) { wakes = append(wakes, d) }
	a.arm = func(time.Time) {}
	waiting, ready, _ := preparedHarness(widget.NewSpacer(40, 20))
	other := newPaintHarness(widget.NewSpacer(40, 20), 120, 60)
	for _, h := range []*paintHarness{waiting, other} {
		h.wnd.anim = a.anim
		a.windows = append(a.windows, h.wnd)
	}
	tick := func() {
		t.Helper()
		now = now.Add(20 * time.Millisecond)
		if err := a.tick(a.step, now); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	tick()
	if waiting.surf.commits != 0 || other.surf.commits != 1 {
		t.Errorf("%d commits of the waiting window and %d of the other, want 0 and 1", waiting.surf.commits, other.surf.commits)
	}
	if slices.Contains(wakes, refusedRetry) {
		t.Errorf("the loop polls for the content: wakes %v", wakes)
	}
	*ready = true
	tick()
	if waiting.surf.commits != 1 || other.surf.commits != 1 {
		t.Errorf("%d and %d commits once the content was there, want 1 each", waiting.surf.commits, other.surf.commits)
	}
}

func TestAWindowIsNotShownBeforeItsFirstFrameIsPrepared(t *testing.T) {
	h, ready, _ := preparedHarness(widget.NewSpacer(40, 20))
	h.frame()
	if h.surf.commits != 0 {
		t.Fatalf("%d commits before the first frame's content was there, want none", h.surf.commits)
	}
	*ready = true
	h.frame()
	if h.surf.commits != 1 {
		t.Errorf("%d commits once it was, want 1", h.surf.commits)
	}
}

func TestAResizePutOffStillGoesOutBeforeItsCallback(t *testing.T) {
	h, ready, _ := preparedHarness(widget.NewSpacer(40, 20))
	w := h.wnd
	*ready = true
	h.frame()
	w.framePending = true

	*ready = false
	w.host.(*fakeHost).w = 200
	w.syncSize()
	h.frame()
	if h.surf.commits != 1 || !w.framePending {
		t.Fatalf("%d commits, callback pending %v; want the resize put off", h.surf.commits, w.framePending)
	}
	w.syncSize()
	if !shouldDraw(w, time.Time{}) {
		t.Error("the resize waits for a callback the compositor holds until it commits")
	}

	*ready = true
	h.frame()
	if h.surf.commits != 2 || w.resized {
		t.Errorf("%d commits, resize owed %v; want it out", h.surf.commits, w.resized)
	}
}
