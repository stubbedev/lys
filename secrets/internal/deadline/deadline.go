// Package deadline wakes a program once for each time something falls due,
// however often that time moves on before.
package deadline

import "github.com/stubbedev/lys/lib/timerfd"

// Timer is a timer on the boot clock, which counts the time the machine
// sleeps: a timerfd.Alarm, or a fake.
type Timer interface {
	Now() timerfd.Boot
	// Arm has the timer fire at at, in place of what it was armed for.
	Arm(at timerfd.Boot) error
	// C is told of each firing.
	C() <-chan struct{}
}

// Deadline is what a Timer is armed for.
type Deadline struct {
	timer Timer
	armed bool
	at    timerfd.Boot
}

// New is a deadline kept by timer, none set.
func New(timer Timer) *Deadline { return &Deadline{timer: timer} }

// By has the timer fire no later than at. One armed for sooner stays as it
// is: moving a deadline on, as each use of a secret does, costs nothing, and
// the firing finds the later deadline to arm for.
func (d *Deadline) By(at timerfd.Boot) error {
	if d.armed && d.at <= at {
		return nil
	}
	if err := d.timer.Arm(at); err != nil {
		return err
	}
	d.armed, d.at = true, at
	return nil
}

// Fired is to be called on each firing of the timer, before the next By.
func (d *Deadline) Fired() { d.armed = false }
