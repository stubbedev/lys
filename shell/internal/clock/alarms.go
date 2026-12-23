package clock

import (
	"sync"
	"time"
)

// alarms are what is due at instants of the wall clock. The runtime's
// timers count the time the machine is awake, so a suspend or a step of the
// clock leaves them wrong: jumped arms them again.
type alarms struct {
	now   func() time.Time
	after func(d time.Duration, fn func()) (stop func() bool)

	mu    sync.Mutex
	armed map[*alarm]struct{}
}

type alarm struct {
	at   time.Time
	fn   func()
	stop func() bool
}

func newAlarms(now func() time.Time, after func(time.Duration, func()) func() bool) *alarms {
	return &alarms{now: now, after: after, armed: map[*alarm]struct{}{}}
}

// set runs fn once now reaches at; stop disarms it, reporting whether it
// was still armed.
func (a *alarms) set(at time.Time, fn func()) (stop func() bool) {
	due := &alarm{at: at.Round(0), fn: fn}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.armed[due] = struct{}{}
	a.armLocked(due)
	return func() bool { return a.disarm(due) }
}

func (a *alarms) armLocked(due *alarm) {
	due.stop = a.after(due.at.Sub(a.now()), func() { a.ring(due) })
}

func (a *alarms) ring(due *alarm) {
	a.mu.Lock()
	_, armed := a.armed[due]
	if !armed {
		a.mu.Unlock()
		return
	}
	if due.at.After(a.now()) {
		a.armLocked(due)
		a.mu.Unlock()
		return
	}
	delete(a.armed, due)
	a.mu.Unlock()
	due.fn()
}

func (a *alarms) disarm(due *alarm) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, armed := a.armed[due]; !armed {
		return false
	}
	delete(a.armed, due)
	due.stop()
	return true
}

func (a *alarms) jumped() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for due := range a.armed {
		due.stop()
		a.armLocked(due)
	}
}
