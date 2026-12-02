package app

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/ui/internal/animclock"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	revealFor  = 200 * time.Millisecond
	revealFrom = 0.3
)

func fadingCard() *widget.Revealer { return fadingAround(widget.NewSpacer(40, 40)) }

func fadingAround(card widget.Widget) *widget.Revealer {
	rev := widget.NewRevealer(card)
	rev.SetTransition(widget.RevealFade)
	rev.SetDuration(revealFor)
	rev.SetFadeFrom(revealFrom)
	rev.SetRevealed(true)
	return rev
}

func TestAnOwnMotionPopoversRevealStartsWithItsFirstFrame(t *testing.T) {
	rev := fadingCard()
	r := newPopoverFrameRig(t, rev)
	var shown []float64
	r.painter.record = func() { shown = append(shown, rev.Progress()) }
	for range 5 {
		r.pass(revealFor / 2)
	}
	if len(shown) != 0 {
		t.Fatalf("%d frames before the configure", len(shown))
	}
	r.surf.configured = true
	r.pass(0)
	r.pass(revealFor / 2)
	r.pass(revealFor)
	if len(shown) != 3 {
		t.Fatalf("%d frames, want 3", len(shown))
	}
	if shown[0] != revealFrom {
		t.Errorf("the first committed frame shows the reveal at %v, want its start %v", shown[0], revealFrom)
	}
	if shown[1] <= revealFrom || shown[1] >= 1 {
		t.Errorf("halfway through the reveal the frame shows %v, want between %v and 1", shown[1], revealFrom)
	}
	if shown[2] != 1 {
		t.Errorf("past the reveal the frame shows %v, want it landed", shown[2])
	}
}

func TestAPopoversRevealStartsWithTheFirstFrameItsIconsHeld(t *testing.T) {
	var rev *widget.Revealer
	r, _ := newIconPopoverRig(t, func(card widget.Widget) widget.Widget {
		rev = fadingAround(card)
		return rev
	})
	var shown []float64
	r.painter.record = func() { shown = append(shown, rev.Progress()) }
	r.pass(0)
	r.pass(revealFor / 2)
	r.pass(revealFor / 2)
	if len(shown) != 0 {
		t.Fatalf("%d frames while the icon was owed", len(shown))
	}
	r.answer()
	r.pass(0)
	r.pass(revealFor / 2)
	if len(shown) != 2 || shown[0] != revealFrom || shown[1] <= revealFrom || shown[1] >= 1 {
		t.Errorf("the frames once the icon landed show the reveal at %v, want it starting at %v and then between it and 1", shown, revealFrom)
	}
}

func TestAPopoverClosedBeforeItsFirstFrameRunsNoTransition(t *testing.T) {
	rev := fadingCard()
	r := newPopoverFrameRig(t, rev)
	exits := 0
	dismiss := r.op.popover.exitThrough(func(func()) {
		exits++
		rev.SetRevealed(false)
	}, r.surf, func() {}, r.painter.Shown)
	r.pass(revealFor / 2)
	dismiss()
	dismiss()
	r.pass(revealFor)
	r.pass(revealFor)
	if exits != 0 || r.a.anim.Active() || rev.Progress() != revealFrom {
		t.Errorf("closed before its first frame: %d exits, a transition running %v, reveal at %v; want none, at %v", exits, r.a.anim.Active(), rev.Progress(), revealFrom)
	}
	if r.closed != 1 || r.surf.closes != 1 || len(r.a.openPopovers) != 0 {
		t.Errorf("reported closed %d times, surface closed %d times, %d popovers open; want once, once, none", r.closed, r.surf.closes, len(r.a.openPopovers))
	}
	if r.painter.commits != 0 {
		t.Errorf("%d frames committed for a popover closed before its configure", r.painter.commits)
	}
}

func TestAPopoverClosedAfterItsFirstFramePlaysItsExit(t *testing.T) {
	r := newPopoverFrameRig(t, fadingCard())
	exits := 0
	var done func()
	dismiss := r.op.popover.exitThrough(func(d func()) {
		exits++
		done = d
	}, r.surf, func() {}, r.painter.Shown)
	r.surf.configured = true
	r.pass(0)
	dismiss()
	if exits != 1 || r.surf.seals != 1 || r.surf.closes != 0 {
		t.Fatalf("closed after its first frame: %d exits, %d seals, %d closes; want the exit playing, input sealed, the surface up", exits, r.surf.seals, r.surf.closes)
	}
	done()
	r.pass(0)
	if r.closed != 1 || r.surf.closes != 1 {
		t.Errorf("once the exit played: reported closed %d times, surface closed %d times; want once each", r.closed, r.surf.closes)
	}
}

func TestARevealInAWindowNotYetShownStartsWithItsFirstFrame(t *testing.T) {
	r := newFirstFrameRig(t)
	t.Cleanup(animclock.SetClock(func() time.Time { return r.now }))
	rev := fadingCard()
	r.h.content.(*widget.Box).Append(rev, false)
	r.tick(0)
	r.tick(revealFor / 2)
	r.tick(revealFor / 2)
	if r.h.surf.commits != 0 || rev.Progress() != revealFrom {
		t.Fatalf("while the window's icon was owed: %d commits, the reveal at %v; want none, at its start %v", r.h.surf.commits, rev.Progress(), revealFrom)
	}
	r.answer()
	r.tick(0)
	if r.h.surf.commits != 1 || rev.Progress() != revealFrom {
		t.Fatalf("at the first frame: %d commits, the reveal at %v; want the frame, at its start %v", r.h.surf.commits, rev.Progress(), revealFrom)
	}
	r.tick(revealFor / 2)
	if p := rev.Progress(); p <= revealFrom || p >= 1 {
		t.Errorf("halfway through the reveal it is at %v, want between %v and 1", p, revealFrom)
	}
}
