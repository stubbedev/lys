// Package waittest bounds what a test waits for from another goroutine,
// so that a hang fails the test, naming what it waited for, instead of
// stalling the run until the test binary's own timeout.
package waittest

import (
	"runtime"
	"sync"
	"testing"
	"time"
)

var (
	limit     = 10 * time.Second
	slowLimit = time.Minute
)

const pollInterval = 2 * time.Millisecond

// For returns the next value received from ch, failing the test when
// none arrives within the limit. A closed ch answers at once, which makes
// a channel closed as a signal one to wait for too.
func For[T any](t testing.TB, ch <-chan T, what string) T {
	t.Helper()
	return within(t, ch, limit, what)
}

// ForSlow is For for slow work, a GPU worker on a software rasterizer
// or a scan of the system's fonts, with the longer slow limit.
func ForSlow[T any](t testing.TB, ch <-chan T, what string) T {
	t.Helper()
	return within(t, ch, slowLimit, what)
}

// Receive is For that reports, as a receive does, whether the value
// was sent (true) or ch was closed (false).
func Receive[T any](t testing.TB, ch <-chan T, what string) (T, bool) {
	t.Helper()
	return receive(t, ch, limit, what)
}

func within[T any](t testing.TB, ch <-chan T, d time.Duration, what string) T {
	t.Helper()
	v, _ := receive(t, ch, d, what)
	return v
}

func receive[T any](t testing.TB, ch <-chan T, d time.Duration, what string) (T, bool) {
	t.Helper()
	timeout := idle.take(d)
	defer idle.give(timeout)
	select {
	case v, ok := <-ch:
		return v, ok
	case <-timeout.C:
		t.Fatalf("waited %v for %s", d, what)
		panic("unreachable")
	}
}

// Until polls cond until it holds, failing the test when it still does
// not after the limit.
func Until(t testing.TB, cond func() bool, what string) {
	t.Helper()
	until(t, cond, limit, what)
}

// UntilSlow is Until for slow work, with the longer slow limit.
func UntilSlow(t testing.TB, cond func() bool, what string) {
	t.Helper()
	until(t, cond, slowLimit, what)
}

// UntilShowing is Until for a wait whose failure needs explaining: past
// the limit it fails with state's account of what it saw instead, and
// the stack of every goroutine.
func UntilShowing(t testing.TB, cond func() bool, what string, state func() string) {
	t.Helper()
	showing(t, cond, limit, what, state)
}

// UntilShowingSlow is UntilShowing for slow work, with the longer slow
// limit and the same account of what it saw.
func UntilShowingSlow(t testing.TB, cond func() bool, what string, state func() string) {
	t.Helper()
	showing(t, cond, slowLimit, what, state)
}

func showing(t testing.TB, cond func() bool, d time.Duration, what string, state func() string) {
	t.Helper()
	if !held(cond, d) {
		t.Fatalf("waited %v for %s; saw:\n%s\ngoroutines:\n%s", d, what, state(), stacks())
	}
}

func until(t testing.TB, cond func() bool, d time.Duration, what string) {
	t.Helper()
	if !held(cond, d) {
		t.Fatalf("waited %v for %s", d, what)
	}
}

func held(cond func() bool, d time.Duration) bool {
	if cond() {
		return true
	}
	deadline := time.Now().Add(d)
	poll := idle.take(pollInterval)
	defer idle.give(poll)
	for {
		<-poll.C
		if cond() {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		poll.Reset(pollInterval)
	}
}

type timers struct {
	sync.Mutex
	stopped []*time.Timer
}

var idle timers

func (ts *timers) take(d time.Duration) *time.Timer {
	ts.Lock()
	n := len(ts.stopped)
	if n == 0 {
		ts.Unlock()
		return time.NewTimer(d)
	}
	t := ts.stopped[n-1]
	ts.stopped = ts.stopped[:n-1]
	ts.Unlock()
	t.Reset(d)
	return t
}

func (ts *timers) give(t *time.Timer) {
	t.Stop()
	ts.Lock()
	ts.stopped = append(ts.stopped, t)
	ts.Unlock()
}

func stacks() []byte {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return buf[:n]
		}
		buf = make([]byte, 2*len(buf))
	}
}
