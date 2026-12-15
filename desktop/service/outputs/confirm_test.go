package outputs_test

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/outputs"
)

type countdown struct {
	clock    *fakeclock.Clock
	shown    []int64
	reverted int
}

func startCountdown() (*countdown, *outputs.Confirmation) {
	c := &countdown{clock: fakeclock.New()}
	conf := outputs.Countdown{
		Clock:  c.clock,
		Invoke: func(fn func()) { fn() },
		Show:   func(left int64) { c.shown = append(c.shown, left) },
		Revert: func() { c.reverted++ },
	}.Start()
	return c, conf
}

func TestAConfirmationRevertsOnItsOwnAtTheDeadline(t *testing.T) {
	c, conf := startCountdown()
	for range outputs.RevertAfter/time.Second - 1 {
		c.clock.Advance(time.Second)
	}
	if c.reverted != 0 {
		t.Fatalf("reverted %d times a second before the deadline", c.reverted)
	}
	if want := []int64{15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}; !slices.Equal(c.shown, want) {
		t.Fatalf("showed %v seconds left, want %v", c.shown, want)
	}
	c.clock.Advance(time.Second)
	if c.reverted != 1 {
		t.Fatalf("reverted %d times at the deadline, want once", c.reverted)
	}
	if conf.Keep() || conf.Revert() {
		t.Fatal("a confirmation that reverted on its own could still be kept or reverted")
	}
	c.clock.Advance(outputs.RevertAfter)
	if c.reverted != 1 || c.clock.Armed() != 0 {
		t.Fatalf("after the deadline: reverted %d times, %d timers armed", c.reverted, c.clock.Armed())
	}
}

func TestAKeptConfirmationNeverReverts(t *testing.T) {
	c, conf := startCountdown()
	c.clock.Advance(5 * time.Second)
	if !conf.Keep() {
		t.Fatal("Keep before the deadline reported the confirmation ended")
	}
	shown := len(c.shown)
	c.clock.Advance(2 * outputs.RevertAfter)
	if c.reverted != 0 || len(c.shown) != shown || c.clock.Armed() != 0 {
		t.Fatalf("after Keep: reverted %d times, showed %v, %d timers armed", c.reverted, c.shown, c.clock.Armed())
	}
	if conf.Keep() || conf.Revert() {
		t.Fatal("a kept confirmation could be kept or reverted again")
	}
}

func TestARevertedConfirmationRevertsOnceAtOnce(t *testing.T) {
	c, conf := startCountdown()
	if !conf.Revert() || c.reverted != 1 {
		t.Fatalf("Revert reverted %d times, want once at once", c.reverted)
	}
	c.clock.Advance(2 * outputs.RevertAfter)
	if c.reverted != 1 {
		t.Fatalf("a reverted confirmation reverted %d times by its deadline", c.reverted)
	}
}

func TestAnAbandonedConfirmationNeitherKeepsNorReverts(t *testing.T) {
	c, conf := startCountdown()
	conf.Abandon()
	c.clock.Advance(2 * outputs.RevertAfter)
	if c.reverted != 0 || conf.Keep() {
		t.Fatalf("an abandoned confirmation reverted %d times or could still be kept", c.reverted)
	}
}
