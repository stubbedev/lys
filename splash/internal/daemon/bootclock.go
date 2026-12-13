package daemon

import (
	"time"

	"github.com/stubbedev/lys/splash/internal/theme"
)

// previousBoot is what reading the previous boot's duration found.
type previousBoot struct {
	total time.Duration
	err   error
}

// bootClock measures the boot: the time since the splash started, less the
// time prompts waited for their answers, against the previous boot's
// duration, zero until it is read. A boot records its own duration only if
// it came through the switch to a real root that became writable.
type bootClock struct {
	started  time.Time
	askedAt  time.Time
	previous time.Duration
	switched bool
	writable bool
}

// known says the previous boot's duration is known.
func (b *bootClock) known() bool {
	return b.previous > 0
}

// asked stops the clock for a prompt shown at now.
func (b *bootClock) asked(now time.Time) {
	b.askedAt = now
}

// answered runs the clock again, the prompt's wait left out.
func (b *bootClock) answered(now time.Time) {
	b.started = b.started.Add(now.Sub(b.askedAt))
}

// fill is the progress at now.
func (b *bootClock) fill(now time.Time) theme.Fill {
	return bootFill(now.Sub(b.started), b.previous)
}

// fillDue is when the progress reaches f.
func (b *bootClock) fillDue(f theme.Fill) time.Time {
	return b.started.Add(fillAt(f, b.previous))
}

// recordable says the boot's duration can be recorded for the next.
func (b *bootClock) recordable() bool {
	return b.switched && b.writable
}

// elapsed is the boot's duration at now.
func (b *bootClock) elapsed(now time.Time) time.Duration {
	return now.Sub(b.started)
}
