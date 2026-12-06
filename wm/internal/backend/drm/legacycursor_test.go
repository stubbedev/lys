package drm

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/wm/internal/backend"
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

func (r *rig) planeLead(o *Output) {
	r.t.Helper()
	if !o.planesWaiting {
		r.t.Fatalf("no plane update waits for the plane lead")
	}
	r.advance(o.legacyMoveWait())
	r.until("the plane lead", func() bool { return !o.planesWaiting })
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
	if len(r.dev.legacyCursorMoves) != 0 {
		t.Fatalf("legacy moves %+v before the plane lead, want the move held for it", r.dev.legacyCursorMoves)
	}
	r.planeLead(o)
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

func TestCursorMotionDuringAFlipIssuesOneLegacyMovePerRefresh(t *testing.T) {
	r, o, c := asyncCursorRig(t, "amdgpu")
	r.flipInFlight(o)
	commits := len(r.dev.commits)
	const motions = 16
	var last image.Point
	for i := range motions {
		last = image.Pt(100+i, 60)
		if err := c.MoveCursor(last); err != nil {
			t.Fatal(err)
		}
	}
	r.planeLead(o)
	if got := r.dev.legacyCursorMoves; len(got) != 1 || got[0].at != last.Sub(cursorHotspot) {
		t.Fatalf("%d motions during one flip took legacy moves %+v, want one to the last position %v", motions, got, last.Sub(cursorHotspot))
	}
	if len(r.dev.commits) != commits {
		t.Fatalf("%d motions during one flip took %d atomic commits, want none", motions, len(r.dev.commits)-commits)
	}
}

func TestACursorMoveAfterThisRefreshsLegacyMoveWaitsForTheNextPlaneLead(t *testing.T) {
	r, o, c := asyncCursorRig(t, "amdgpu")
	r.flipInFlight(o)
	if err := c.MoveCursor(image.Pt(100, 60)); err != nil {
		t.Fatal(err)
	}
	r.planeLead(o)
	interval := modeOf(o.mode).Interval()
	sent := r.now()
	r.advance(backend.PlaneLead / 2)
	next := image.Pt(140, 90)
	if err := c.MoveCursor(next); err != nil {
		t.Fatal(err)
	}
	if got := len(r.dev.legacyCursorMoves); got != 1 {
		t.Fatalf("a move after this refresh's plane lead took legacy move %d in the same refresh, want it carried to the next", got)
	}
	r.planeLead(o)
	if got := r.dev.legacyCursorMoves; len(got) != 2 || got[1].at != next.Sub(cursorHotspot) || r.now() < sent+interval {
		t.Fatalf("legacy moves %+v by %v, want the second to %v at the next plane lead %v", got, r.now(), next.Sub(cursorHotspot), sent+interval)
	}
}

func TestACursorMoveWaitsForTheFlipWhereTheLegacyPathWouldBlock(t *testing.T) {
	for _, c := range []struct {
		name    string
		driver  string
		hotspot image.Point
		setup   func(r *rig, o *Output, c *cursor)
	}{
		{"a driver without asynchronous cursor updates", "vkms", cursorHotspot, func(*rig, *Output, *cursor) {}},
		{"a flip that changed the cursor's image itself", "amdgpu", image.Pt(5, 7), func(r *rig, o *Output, _ *cursor) {
			if err := r.setCursor(o, image.Pt(5, 7)); err != nil {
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
			if _, at, _ := cursorAt(last); !moved || at != image.Pt(130, 80).Sub(c.hotspot) {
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
			r.planeLead(o)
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
			if len(r.dev.legacyCursorMoves) != c.moved || o.planesWaiting {
				t.Errorf("a move during the next flip took the turned-off legacy path: %d moves, waiting for a plane lead %v", len(r.dev.legacyCursorMoves), o.planesWaiting)
			}
		})
	}
}

func movesTheCursor(c commit) bool {
	_, moves := c.values[[2]uint32{43, propCRTCX}]
	return moves
}

func (r *rig) frameAfterACursorMove(o *Output, c *cursor, to image.Point) (vblank time.Duration, moves int) {
	r.t.Helper()
	vblank = r.refreshStart(o)
	r.at(vblank - modeOf(o.mode).Interval()/2)
	moves = len(r.dev.legacyCursorMoves)
	if err := errors.Join(o.ScheduleFrame(), c.MoveCursor(to)); err != nil {
		r.t.Fatal(err)
	}
	r.until("the frame to be recorded", func() bool { return o.late != nil || o.inFlight() })
	return vblank, moves
}

func TestAFrameWithTheCursorShownCommitsAtOnceWhereLegacyMovesWork(t *testing.T) {
	r, o, c := asyncCursorRig(t, "xe")
	commits := len(r.dev.commits)
	to := image.Pt(120, 70)
	vblank, moves := r.frameAfterACursorMove(o, c, to)
	if o.inflight != kernelFlip || r.now() >= vblank-backend.PlaneLead {
		t.Fatalf("the frame is %v at %v, want it flipping before the plane lead at %v", o.inflight, r.now(), vblank-backend.PlaneLead)
	}
	got := applied(r.dev.commits[commits:])
	if len(got) != 1 || movesTheCursor(got[0]) {
		t.Fatalf("the frame committed %+v, want one commit that leaves the cursor to the legacy move", got)
	}
	r.planeLead(o)
	if r.now() != vblank-backend.PlaneLead {
		t.Fatalf("the legacy move went at %v, want the plane lead at %v", r.now(), vblank-backend.PlaneLead)
	}
	if got := r.dev.legacyCursorMoves[moves:]; len(got) != 1 || got[0].at != to.Sub(cursorHotspot) {
		t.Fatalf("legacy moves %+v after the frame, want the one to %v", got, to.Sub(cursorHotspot))
	}
	if !c.settled() || len(r.reports) != 0 {
		t.Fatalf("settled %v, reports %v", c.settled(), r.reports)
	}
}

func TestAFrameWithTheCursorShownWaitsForThePlaneLeadWhereLegacyMovesDoNotWork(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(*rig)
	}{
		{"a driver without asynchronous cursor updates", func(r *rig) { r.b.driver = "vkms" }},
		{"legacy moves turned off", func(r *rig) { r.b.legacyCursorOff = unix.EINVAL }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, o, cur := asyncCursorRig(t, "xe")
			c.setup(r)
			to := image.Pt(120, 70)
			_, moves := r.frameAfterACursorMove(o, cur, to)
			if o.inflight != latched || len(r.dev.legacyCursorMoves) != moves {
				t.Fatalf("the frame is %v after %d legacy moves, want it held for the plane lead", o.inflight, len(r.dev.legacyCursorMoves)-moves)
			}
			r.until("the frame's commit at the plane lead", func() bool { return o.inflight == kernelFlip })
			frame := r.dev.commits[len(r.dev.commits)-1]
			if _, at, _ := cursorAt(frame); !movesTheCursor(frame) || at != to.Sub(cursorHotspot) {
				t.Fatalf("the held frame put the cursor at %v (moved %v), want %v", at, movesTheCursor(frame), to.Sub(cursorHotspot))
			}
		})
	}
}
