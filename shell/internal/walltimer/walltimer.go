// Package walltimer fires on wall-clock boundaries: the first instant of
// each minute or second as the date reads it, on time across suspend and
// when the clock is set, without waking in between.
package walltimer

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/stubbedev/lys/lib/timerfd"
)

// next is the first multiple of unit after t.
func next(t time.Time, unit time.Duration) time.Time { return t.Truncate(unit).Add(unit) }

// Start calls fire, on a goroutine spawn starts, on every multiple of
// unit since the epoch until ctx ends, and at once when the system clock
// is set. Several expiries missed in a suspend fire once on resume.
// Every goroutine spawn starts returns once ctx ends, the timer closed.
func Start(ctx context.Context, spawn func(func()), unit time.Duration, fire func()) error {
	timer, err := timerfd.New(timerfd.Realtime)
	if err != nil {
		return fmt.Errorf("walltimer: %w", err)
	}
	if err := arm(timer, unit); err != nil {
		return errors.Join(err, timer.Close())
	}
	finished := make(chan struct{})
	spawn(func() {
		defer close(finished)
		wait(timer, unit, fire)
	})
	spawn(func() {
		select {
		case <-ctx.Done():
		case <-finished:
		}
		_ = timer.Close()
	})
	return nil
}

func arm(timer *timerfd.Timer[time.Time], unit time.Duration) error {
	if err := timer.ArmEvery(next(time.Now(), unit), unit); err != nil {
		return fmt.Errorf("walltimer: %w", err)
	}
	return nil
}

// wait fires until the timer closes. A clock that was set leaves the timer
// on boundaries of the old one, so it fires and arms again.
func wait(timer *timerfd.Timer[time.Time], unit time.Duration, fire func()) {
	for {
		err := timer.Wait()
		switch {
		case err == nil:
		case errors.Is(err, timerfd.ErrClockSet):
			if err := arm(timer, unit); err != nil {
				log.Printf("%v", err)
				return
			}
		case errors.Is(err, os.ErrClosed):
			return
		default:
			log.Printf("walltimer: %v", err)
			return
		}
		fire()
	}
}
