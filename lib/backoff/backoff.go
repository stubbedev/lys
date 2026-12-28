// Package backoff is how long to wait before trying again what failed.
package backoff

import (
	"fmt"
	"time"
)

// Exponential waits Initial after the first failure and twice as long
// after each one that follows, up to Max.
type Exponential struct {
	Initial, Max time.Duration
}

// Check refuses waits that are none, or that shrink.
func (e Exponential) Check() error {
	if e.Initial <= 0 || e.Max < e.Initial {
		return fmt.Errorf("a wait of %v up to %v: want a positive start within the cap", e.Initial, e.Max)
	}
	return nil
}

// Delay is the wait after the failure numbered attempt, the first being 1.
func (e Exponential) Delay(attempt int) time.Duration {
	d := e.Initial
	for i := 1; i < attempt && d < e.Max; i++ {
		d *= 2
	}
	return min(d, e.Max)
}
