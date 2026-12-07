package app

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"

	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// stallLoop drives an application's loop pass by pass on a clock the
// test moves: each pass's dispatch delivers the next batch of queued
// key events, the way one Step reads what the compositor sent by then.
type stallLoop struct {
	t       *testing.T
	a       *Application
	clock   time.Time
	queue   [][]wl.KeyboardKeyEvent
	wake    time.Time
	presses int
}

func newStallLoop(t *testing.T) *stallLoop {
	l := &stallLoop{t: t, clock: time.Unix(1000, 0)}
	l.a = idleBudgetApp(t)
	l.a.windows[0].surf = &fakeSurface{}
	l.a.wireSession()
	l.a.rep.now = func() time.Time { return l.clock }
	l.a.arm = func(at time.Time) { l.wake = at }
	l.a.OnKey(func(*widget.Router, uint32, wlsession.Mods) { l.presses++ })
	return l
}

func (l *stallLoop) enqueue(evs ...wl.KeyboardKeyEvent) { l.queue = append(l.queue, evs) }

func (l *stallLoop) step() error {
	if len(l.queue) == 0 {
		return nil
	}
	batch := l.queue[0]
	l.queue = l.queue[1:]
	for _, ev := range batch {
		l.a.sess.HandleKeyboardKey(ev)
	}
	return nil
}

func (l *stallLoop) pass() {
	l.t.Helper()
	if err := l.a.tick(l.step, l.clock); err != nil {
		l.t.Fatal(err)
	}
}

func keyEvent(code, state uint32) wl.KeyboardKeyEvent {
	return wl.KeyboardKeyEvent{Key: code, State: state}
}

// A key pressed and released in one burst types once however long the
// loop stalls between handling the press and reading the release
// queued behind it: the repeat that came due during the stall waits on
// a read, and that read lifts the key.
func TestStallBeforeAQueuedReleaseTypesOnce(t *testing.T) {
	l := newStallLoop(t)
	l.enqueue(keyEvent(30, wl.KeyboardKeyStatePressed))
	l.enqueue(keyEvent(30, wl.KeyboardKeyStateReleased))
	l.pass()
	if l.presses != 1 {
		t.Fatalf("%d presses after the press was dispatched, want 1", l.presses)
	}
	l.clock = l.clock.Add(10 * l.a.rep.delay)
	for range 3 {
		l.pass()
	}
	if l.presses != 1 {
		t.Errorf("%d presses for one key typed across a stall, want 1: a repeat fired with its release queued", l.presses)
	}
	if _, ok := l.a.rep.nextDeadline(); ok {
		t.Error("the released key still schedules a repeat")
	}
}

// A key held past the repeat delay, with no release queued, repeats at
// the compositor's rate: one repeat after the delay, once the loop has
// read past it, then one every period.
func TestHeldKeyRepeatsAfterTheLoopReadsPastItsDeadline(t *testing.T) {
	l := newStallLoop(t)
	l.enqueue(keyEvent(30, wl.KeyboardKeyStatePressed))
	l.pass()
	if l.presses != 1 {
		t.Fatalf("%d presses after the press was dispatched, want 1", l.presses)
	}
	for want := 2; want <= 4; want++ {
		due, ok := l.a.rep.nextDeadline()
		if !ok {
			t.Fatalf("a held key schedules no repeat %d", want-1)
		}
		l.clock = due
		l.pass()
		if l.presses != want-1 {
			t.Fatalf("repeat %d fired before a read began past its deadline", want-1)
		}
		if l.wake.After(l.clock) {
			t.Fatalf("a due repeat parks the loop until %v instead of reading at once", l.wake.Sub(l.clock))
		}
		l.pass()
		if l.presses != want {
			t.Fatalf("%d presses after repeat %d came due and was read past, want %d", l.presses, want-1, want)
		}
	}
	l.enqueue(keyEvent(30, wl.KeyboardKeyStateReleased))
	l.pass()
	l.clock = l.clock.Add(10 * l.a.rep.delay)
	l.pass()
	l.pass()
	if l.presses != 4 {
		t.Errorf("%d presses after the release, want the 4 before it", l.presses)
	}
}
