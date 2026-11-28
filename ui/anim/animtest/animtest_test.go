package animtest

import (
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/ui/anim"
)

var epoch = time.Unix(1_000_000, 0)

// launchHalfway launches a 100ms linear tween on a fresh clock and ticks
// it 50ms after epoch, reporting the progress it saw (-1 for none).
func launchHalfway() float64 {
	c := new(anim.Clock)
	seen := -1.0
	anim.Play(c, anim.Animate(100*time.Millisecond, func(t float64) { seen = t }).Easing(anim.Linear))
	c.Tick(epoch.Add(50 * time.Millisecond))
	return seen
}

// A tween launched under the pin starts at the pinned instant and runs on
// it; once the test that pinned ends, a tween starts on the local clock.
func TestATweenRunsOnThePinnedClockUntilItsTestEnds(t *testing.T) {
	t.Run("pinned", func(t *testing.T) {
		PinClock(t, func() time.Time { return epoch })
		if got := launchHalfway(); got != 0.5 {
			t.Errorf("50ms into a 100ms tween launched at the pinned instant it showed %v, want 0.5", got)
		}
	})
	if got := launchHalfway(); got > 0 {
		t.Errorf("after the pin a tween launched now showed %v at a 1970 tick, want it not yet started", got)
	}
}

type fatalTB struct {
	testing.TB
	fatal string
}

func (f *fatalTB) Fatal(args ...any) { f.fatal = fmt.Sprint(args...) }

// A second pin while one holds fails its test and leaves the first in place.
func TestASecondPinFails(t *testing.T) {
	PinClock(t, func() time.Time { return epoch })
	second := &fatalTB{TB: t}
	PinClock(second, func() time.Time { return epoch.Add(time.Hour) })
	if second.fatal == "" {
		t.Fatal("a second pin while one holds did not fail")
	}
	if got := launchHalfway(); got != 0.5 {
		t.Errorf("the failed second pin moved the clock: a tween showed %v, want 0.5 on the first", got)
	}
}
