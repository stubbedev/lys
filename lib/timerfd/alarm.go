package timerfd

import (
	"errors"
	"log"
	"os"
)

// Alarm is a timer that tells of its firings on a channel, for a select.
type Alarm[I any] struct {
	timer *Timer[I]
	c     chan struct{}
	done  chan struct{}
}

// NewAlarm makes an alarm on clock, not armed.
func NewAlarm[I any](clock Clock[I]) (*Alarm[I], error) {
	timer, err := New(clock)
	if err != nil {
		return nil, err
	}
	a := &Alarm[I]{timer: timer, c: make(chan struct{}, 1), done: make(chan struct{})}
	go a.tell()
	return a, nil
}

func (a *Alarm[I]) tell() {
	defer close(a.done)
	for {
		err := a.timer.Wait()
		if errors.Is(err, os.ErrClosed) {
			return
		}
		if err != nil && !errors.Is(err, ErrClockSet) {
			log.Printf("timerfd: the alarm is dead: %v", err)
			return
		}
		select {
		case a.c <- struct{}{}:
		default:
		}
	}
}

// Now is the time on the alarm's clock.
func (a *Alarm[I]) Now() I { return a.timer.clock.now() }

// Arm has the alarm ring once at at, or at once if that has passed, in
// place of what it was armed for.
func (a *Alarm[I]) Arm(at I) error { return a.timer.Arm(at) }

// C is told of each ring, and of each jump of the wall clock of an alarm on
// it. One not taken yet stands for those that follow it.
func (a *Alarm[I]) C() <-chan struct{} { return a.c }

// Close ends the alarm, which rings no more.
func (a *Alarm[I]) Close() error {
	err := a.timer.Close()
	<-a.done
	return err
}
