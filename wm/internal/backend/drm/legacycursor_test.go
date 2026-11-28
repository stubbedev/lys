package drm

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

var cursorHotspot = image.Pt(4, 6)

func (r *rig) flipInFlight(o *Output) {
	r.t.Helper()
	n := len(r.dev.commits)
	if err := o.ScheduleFrame(); err != nil {
		r.t.Fatal(err)
	}
	r.committedSince("a composited frame", o, n)
}

func (r *rig) finishFlip(o *Output) {
	r.t.Helper()
	r.dev.flip(r.t, 10, uint32(len(r.dev.commits)))
	r.until("the flip", func() bool { return !o.inFlight() })
}

func asyncCursorRig(t *testing.T, driver string) (*rig, *Output, *cursor) {
	t.Helper()
	r := start(t)
	r.b.driver = driver
	o := r.lit()
	return r, o, r.shownCursor(o, cursorHotspot)
}

func TestACursorMoveDuringACompositedFlipTakesTheLegacyPath(t *testing.T) {
	r, o, c := asyncCursorRig(t, "amdgpu")
	r.flipInFlight(o)
	commits := len(r.dev.commits)
	at := image.Pt(120, 70)
	if err := c.MoveCursor(at); err != nil {
		t.Fatal(err)
	}
	if got := r.dev.legacyCursorMoves; len(got) != 1 || got[0] != (legacyCursorMove{crtc: o.crtc.id, at: at.Sub(cursorHotspot), hotspot: cursorHotspot}) {
		t.Fatalf("legacy moves %+v, want the one to %v on CRTC %d", got, at.Sub(cursorHotspot), o.crtc.id)
	}
	if len(r.dev.commits) != commits || o.LegacyCursorMoves() != 1 || !c.settled() {
		t.Fatalf("%d atomic commits after the move (had %d), %d legacy moves, settled %v; want the move made without one", len(r.dev.commits), commits, o.LegacyCursorMoves(), c.settled())
	}
	r.finishFlip(o)
	next := r.nextFrame(o)
	if _, _, ok := cursorAt(next); ok {
		t.Errorf("the frame after the flip restated the cursor the legacy move already placed: %v", next.values)
	}
	if len(r.reports) != 0 {
		t.Errorf("reports %v", r.reports)
	}
}

func TestACursorMoveWaitsForTheFlipWhereTheLegacyPathWouldBlock(t *testing.T) {
	for _, c := range []struct {
		name   string
		driver string
		setup  func(r *rig, o *Output, c *cursor)
	}{
		{"a driver without asynchronous cursor updates", "vkms", func(*rig, *Output, *cursor) {}},
		{"a flip that moved the cursor itself", "amdgpu", func(r *rig, o *Output, c *cursor) {
			if err := c.MoveCursor(image.Pt(90, 40)); err != nil {
				r.t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, o, cur := asyncCursorRig(t, c.driver)
			vblank := r.refreshStart(o)
			if err := o.ScheduleFrame(); err != nil {
				t.Fatal(err)
			}
			c.setup(r, o, cur)
			r.at(vblank - o.budget.Budget(modeOf(o.mode).Interval()))
			r.committedSince("a composited frame", o, len(r.dev.commits))
			commits := len(r.dev.commits)
			if err := cur.MoveCursor(image.Pt(130, 80)); err != nil {
				t.Fatal(err)
			}
			if len(r.dev.legacyCursorMoves) != 0 || len(r.dev.commits) != commits {
				t.Fatalf("%d legacy moves and %d commits during the flip, want the move held", len(r.dev.legacyCursorMoves), len(r.dev.commits)-commits)
			}
			r.finishFlip(o)
			r.until("the held move's commit", func() bool { return len(r.dev.commits) > commits })
			last := r.dev.commits[len(r.dev.commits)-1]
			_, moved := last.values[[2]uint32{43, propCRTCX}]
			if _, at, _ := cursorAt(last); !moved || at != image.Pt(130, 80).Sub(cursorHotspot) {
				t.Fatalf("the commit after the flip put the cursor at %v (moved %v)", at, moved)
			}
		})
	}
}

func TestARefusedOrBlockingLegacyMoveTurnsThePathOff(t *testing.T) {
	for _, c := range []struct {
		name   string
		break_ func(r *rig)
		moved  int
		report string
	}{
		{"refused", func(r *rig) { r.dev.refuseLegacyCursor = unix.EINVAL }, 0, "refuses legacy cursor moves"},
		{"blocking", func(r *rig) { r.dev.onLegacyCursorMove = func() { r.clock.Set(r.clock.Now() + 2*legacyCursorStall) } }, 1, "synchronously"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, o, cur := asyncCursorRig(t, "i915")
			c.break_(r)
			r.flipInFlight(o)
			if err := cur.MoveCursor(image.Pt(100, 60)); err != nil {
				t.Fatal(err)
			}
			if len(r.dev.legacyCursorMoves) != c.moved || len(r.reports) != 1 || !strings.Contains(r.reports[0].Error(), c.report) {
				t.Fatalf("%d legacy moves, reports %v; want %d and one report saying %q", len(r.dev.legacyCursorMoves), r.reports, c.moved, c.report)
			}
			if r.b.legacyCursorOff == nil || !errors.Is(r.b.legacyCursorOff, unix.EINVAL) && c.name == "refused" {
				t.Fatalf("the legacy path stays on: %v", r.b.legacyCursorOff)
			}
			r.finishFlip(o)
			r.elapse(time.Millisecond)
			r.flipInFlight(o)
			if err := cur.MoveCursor(image.Pt(140, 90)); err != nil {
				t.Fatal(err)
			}
			if len(r.dev.legacyCursorMoves) != c.moved {
				t.Errorf("a move during the next flip took the turned-off legacy path: %d moves", len(r.dev.legacyCursorMoves))
			}
		})
	}
}
