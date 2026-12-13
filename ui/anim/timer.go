package anim

import "time"

// Timer runs a bound callback once, a set time after it was last
// restarted, on its owner's clock: a dwell, a debounce, a hover delay, a
// frame's hold. It is one alarm on that clock, which parks until it is
// due: a restart only moves the deadline, and neither a restart nor a
// timer that fired and is restarted allocates once its owner has a
// clock. A timer restarted while its owner has no clock counts its time
// from when the owner gets one, as every animation waiting for a clock
// does. Delays keep their durations under every Motion, like every
// Delay. Bind it once before the first Restart. Its zero value is
// stopped.
type Timer struct {
	owner   Owner
	fire    func()
	launch  Launch
	alarm   alarm
	clock   *Clock
	detach  func()
	after   time.Duration
	pending bool
}

// Bind sets the owner whose clock the timer waits on and the callback it
// runs when due.
func (t *Timer) Bind(owner Owner, fire func()) {
	t.owner, t.fire = owner, fire
	if t.launch.start == nil {
		t.launch.start, t.detach, t.alarm.ring = t.attach, t.release, t.ring
	}
}

// Restart makes the timer due after from now on its owner's clock,
// dropping any deadline it had: zero or less runs the callback on the
// clock's next tick, once however many restarts that tick takes.
func (t *Timer) Restart(after time.Duration) {
	if t.fire == nil {
		panic("anim: Timer.Restart before Bind")
	}
	t.after = max(0, after)
	switch {
	case !t.pending:
		t.pending = true
		t.launch.rewind()
		t.owner.ScheduleAnimation(&t.launch)
	case t.clock != nil:
		t.arm()
	}
}

func (t *Timer) arm() { t.clock.setAlarm(&t.alarm, t.after) }

// Stop drops the pending deadline; the callback does not run.
func (t *Timer) Stop() {
	if !t.pending {
		return
	}
	t.pending = false
	t.launch.cancel()
}

// Pending reports whether a deadline waits.
func (t *Timer) Pending() bool { return t.pending }

func (t *Timer) attach(c *Clock) func() {
	t.clock = c
	t.arm()
	return t.detach
}

func (t *Timer) release() {
	if t.clock != nil {
		t.clock.clearAlarm(&t.alarm)
		t.clock = nil
	}
}

func (t *Timer) ring() {
	t.pending, t.clock = false, nil
	t.fire()
}
