// Package animtest pins the clock lys-ui's animations read, for a test
// that draws frames itself and must see every animation land at the same
// frame on every run, however slow the machine.
package animtest

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/ui/internal/animclock"
)

var pinned atomic.Bool

// PinClock makes now the instant every animation launches and drives at
// (tweens, springs, CSS animations, caret blinks, kinetic scrolling) until
// t ends, when the local clock comes back. It fails t when the clock is
// already pinned. The pin is global to the process: a test that pins must
// not run in parallel with any other test.
func PinClock(t testing.TB, now func() time.Time) {
	t.Helper()
	if !pinned.CompareAndSwap(false, true) {
		t.Fatal("animtest: the animation clock is already pinned")
		return
	}
	restore := animclock.SetClock(now)
	t.Cleanup(func() {
		restore()
		pinned.Store(false)
	})
}
