package anim

import (
	"time"

	"github.com/stubbedev/lys/ui/internal/animclock"
)

// Timer runs a bound callback once, a set time after it was last
// restarted, on its owner's clock: a dwell, a debounce, a hover delay.
// Restarting it only moves the deadline: one pending piece waits on the
// clock, which parks until it is due, and on landing early it waits again
// for what is left, so a restart per event launches nothing. Delays keep
// their durations under SetInstant, like every Delay. Bind it once before
// the first Restart. Its zero value is stopped.
type Timer struct {
	owner  Owner
	fire   func()
	land   func(float64)
	drive  func(time.Time) bool
	cancel Cancel
	due    time.Time
	armed  time.Time
}

// Bind sets the owner whose clock the timer waits on and the callback it
// runs when due.
func (t *Timer) Bind(owner Owner, fire func()) {
	t.owner, t.fire = owner, fire
	if t.land == nil {
		t.land, t.drive = t.landed, t.driven
	}
}

// Restart makes the timer due after from now, dropping any deadline it
// had: zero or less runs the callback on the clock's next tick, once
// however many restarts that tick takes.
func (t *Timer) Restart(after time.Duration) {
	if t.fire == nil {
		panic("anim: Timer.Restart before Bind")
	}
	after = max(0, after)
	t.due = animclock.Now().Add(after)
	if t.cancel != nil && t.due.Before(t.armed) {
		t.cancel()
		t.cancel = nil
	}
	if t.cancel == nil {
		t.arm(after)
	}
}

// Stop drops the pending deadline; the callback does not run.
func (t *Timer) Stop() {
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
}

// Pending reports whether a deadline waits.
func (t *Timer) Pending() bool { return t.cancel != nil }

func (t *Timer) arm(after time.Duration) {
	t.armed = animclock.Now().Add(after)
	if after <= 0 {
		t.cancel = Drive(t.owner, t.drive)
		return
	}
	t.cancel = Play(t.owner, Delay(after), Animate(0, t.land))
}

func (t *Timer) driven(time.Time) bool {
	t.landed(1)
	return false
}

func (t *Timer) landed(float64) {
	if now := animclock.Now(); now.Before(t.due) {
		t.arm(t.due.Sub(now))
		return
	}
	t.cancel = nil
	t.fire()
}
