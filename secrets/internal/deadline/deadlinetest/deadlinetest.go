// Package deadlinetest is a deadline.Timer whose clock the test moves.
package deadlinetest

import (
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/timerfd"
)

// Timer fires when Advance takes its clock to what it is armed for.
type Timer struct {
	c chan struct{}

	mu    sync.Mutex
	now   timerfd.Boot
	armed bool
	at    timerfd.Boot
	arms  []timerfd.Boot

	refuse func(at timerfd.Boot) error
}

// NewTimer is a timer of a machine that has been up for an hour.
func NewTimer() *Timer {
	return &Timer{c: make(chan struct{}, 1), now: timerfd.Boot(time.Hour)}
}

// Now is the time Advance has taken the clock to.
func (t *Timer) Now() timerfd.Boot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.now
}

// Refuse has Arm fail with what refuse says of the instant, nil arming it.
func (t *Timer) Refuse(refuse func(at timerfd.Boot) error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.refuse = refuse
}

// Arm has the timer fire once its clock reaches at, at once if it has.
func (t *Timer) Arm(at timerfd.Boot) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.refuse != nil {
		if err := t.refuse(at); err != nil {
			return err
		}
	}
	t.armed, t.at = true, at
	t.arms = append(t.arms, at)
	t.fire()
	return nil
}

// C is told of each firing.
func (t *Timer) C() <-chan struct{} { return t.c }

// Advance moves the clock on by d in one step, as a suspend does.
func (t *Timer) Advance(d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.now = t.now.Add(d)
	t.fire()
}

// Arms is every instant the timer was armed for, in order.
func (t *Timer) Arms() []timerfd.Boot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.arms)
}

func (t *Timer) fire() {
	if !t.armed || t.now < t.at {
		return
	}
	t.armed = false
	select {
	case t.c <- struct{}{}:
	default:
	}
}
