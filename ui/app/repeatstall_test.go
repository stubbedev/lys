package app

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"

	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// stallLoop drives an application's loop pass by pass on a clock the
// test moves, against a compositor the test runs or stalls: each pass's
// dispatch delivers the next batch the compositor sent, the way one
// Step reads what reached the socket by then, and the compositor
// answers a display sync only when it runs, after what it sent before.
type stallLoop struct {
	t       *testing.T
	a       *Application
	clock   time.Time
	queue   [][]func()
	syncs   []func()
	wake    time.Time
	presses int
}

func newStallLoop(t *testing.T) *stallLoop {
	l := &stallLoop{t: t, clock: time.Unix(1000, 0)}
	l.a = idleBudgetApp(t)
	l.a.windows[0].surf = &fakeSurface{}
	l.a.wireSession()
	l.a.rep.now = func() time.Time { return l.clock }
	l.a.rep.sync = func(fn func()) error {
		l.syncs = append(l.syncs, fn)
		return nil
	}
	l.a.arm = func(at time.Time) { l.wake = at }
	l.a.OnKey(func(*widget.Router, uint32, wlsession.Mods) { l.presses++ })
	return l
}

// send has the compositor send key events, read by one dispatch.
func (l *stallLoop) send(evs ...wl.KeyboardKeyEvent) {
	batch := make([]func(), len(evs))
	for i, ev := range evs {
		batch[i] = func() { l.a.sess.HandleKeyboardKey(ev) }
	}
	l.queue = append(l.queue, batch)
}

// run lets the compositor answer the syncs it has been sent, behind
// whatever it sent before.
func (l *stallLoop) run() {
	l.queue = append(l.queue, l.syncs)
	l.syncs = nil
}

func (l *stallLoop) step() error {
	if len(l.queue) == 0 {
		return nil
	}
	batch := l.queue[0]
	l.queue = l.queue[1:]
	for _, deliver := range batch {
		deliver()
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
// queued behind it: the repeat that came due during the stall asks the
// compositor, and its answer comes behind the release.
func TestClientStallBeforeAQueuedReleaseTypesOnce(t *testing.T) {
	l := newStallLoop(t)
	l.send(keyEvent(30, wl.KeyboardKeyStatePressed))
	l.send(keyEvent(30, wl.KeyboardKeyStateReleased))
	l.pass()
	if l.presses != 1 {
		t.Fatalf("%d presses after the press was dispatched, want 1", l.presses)
	}
	l.clock = l.clock.Add(10 * l.a.rep.delay)
	for range 3 {
		l.run()
		l.pass()
	}
	if l.presses != 1 {
		t.Errorf("%d presses for one key typed across a stall, want 1: a repeat fired with its release queued", l.presses)
	}
	if _, ok := l.a.rep.nextDeadline(); ok {
		t.Error("the released key still schedules a repeat")
	}
}

// A key pressed and released in one burst types once however long the
// compositor stalls between sending the press and sending the release:
// the loop reads past the repeat's deadline and finds no release, but
// the compositor answers the repeat's sync only once it runs again,
// after the release.
func TestCompositorStallBeforeTheReleaseTypesOnce(t *testing.T) {
	l := newStallLoop(t)
	l.send(keyEvent(30, wl.KeyboardKeyStatePressed))
	l.pass()
	if l.presses != 1 {
		t.Fatalf("%d presses after the press was dispatched, want 1", l.presses)
	}
	l.clock = l.clock.Add(10 * l.a.rep.delay)
	for range 3 {
		l.pass()
	}
	if l.presses != 1 {
		t.Fatalf("%d presses while the compositor stalled before the release, want 1: the client repeated on its own clock", l.presses)
	}
	if len(l.syncs) != 1 {
		t.Fatalf("%d syncs sent while the compositor stalled, want the one that asks about the repeat", len(l.syncs))
	}
	l.send(keyEvent(30, wl.KeyboardKeyStateReleased))
	l.run()
	for range 3 {
		l.pass()
	}
	if l.presses != 1 {
		t.Errorf("%d presses once the compositor sent the release and answered, want 1", l.presses)
	}
	if _, ok := l.a.rep.nextDeadline(); ok {
		t.Error("the released key still schedules a repeat")
	}
}

// A key held past the repeat delay repeats at the compositor's rate,
// each repeat once the compositor answers that the key is still down:
// one after the delay, then one every period.
func TestHeldKeyRepeatsOnceTheCompositorConfirms(t *testing.T) {
	l := newStallLoop(t)
	l.send(keyEvent(30, wl.KeyboardKeyStatePressed))
	l.pass()
	if l.presses != 1 {
		t.Fatalf("%d presses after the press was dispatched, want 1", l.presses)
	}
	for want := 2; want <= 4; want++ {
		due, ok := l.a.rep.nextDeadline()
		if !ok {
			t.Fatalf("a held key schedules no repeat %d", want-1)
		}
		if l.wake.After(due) {
			t.Fatalf("the loop parks until %v past repeat %d's deadline", l.wake.Sub(due), want-1)
		}
		l.clock = due
		l.pass()
		if l.presses != want-1 {
			t.Fatalf("repeat %d fired before the compositor answered", want-1)
		}
		if len(l.syncs) != 1 {
			t.Fatalf("%d syncs out for repeat %d, want 1", len(l.syncs), want-1)
		}
		l.run()
		l.pass()
		l.pass()
		if l.presses != want {
			t.Fatalf("%d presses after the compositor confirmed repeat %d, want %d", l.presses, want-1, want)
		}
	}
	l.send(keyEvent(30, wl.KeyboardKeyStateReleased))
	l.pass()
	l.clock = l.clock.Add(10 * l.a.rep.delay)
	l.run()
	l.pass()
	l.pass()
	if l.presses != 4 {
		t.Errorf("%d presses after the release, want the 4 before it", l.presses)
	}
}
