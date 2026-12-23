// Package clockwatch reports when the wall clock jumps against the
// monotonic clock, which a resume from suspend or hibernation and a step
// of the clock both do. Go's timers run on the monotonic clock, which
// stands still through a suspend, so they cannot notice. The kernel says
// so itself through a timerfd, with no polling and no system service.
package clockwatch

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/stubbedev/lys/lib/timerfd"
)

// Watch calls onJump after every jump of the wall clock until ctx ends,
// when it returns nil. The callback runs on Watch's goroutine. Any other
// return is why the kernel will not report jumps.
func Watch(ctx context.Context, onJump func()) error {
	a, err := Arm()
	if err != nil {
		return ended(ctx, err)
	}
	return a.Watch(ctx, onJump)
}

// Armed is a timer the kernel wakes on every jump of the wall clock.
type Armed struct {
	timer *timerfd.Timer[time.Time]
}

// Arm has the kernel watch the wall clock from now on: a jump after Arm
// returns is reported by the Armed's Watch, however late that starts.
func Arm() (*Armed, error) {
	timer, err := timerfd.New(timerfd.Realtime)
	if err != nil {
		return nil, fmt.Errorf("clockwatch: %w", err)
	}
	if err := timer.Arm(never); err != nil {
		return nil, errors.Join(fmt.Errorf("clockwatch: %w", err), timer.Close())
	}
	return &Armed{timer: timer}, nil
}

// never is as far ahead as the clock reaches, so all the timer ever does is
// wake on a jump.
var never = time.Unix(0, math.MaxInt64)

// Watch calls onJump after every jump of the wall clock since Arm until
// ctx ends, when it returns nil, and closes the timer. The callback runs
// on Watch's goroutine. Any other return is why the kernel will not report
// jumps. The timer is armed again before each onJump, so a jump in between
// is seen by that callback.
func (a *Armed) Watch(ctx context.Context, onJump func()) error {
	defer func() { _ = a.timer.Close() }()
	defer context.AfterFunc(ctx, func() { _ = a.timer.Close() })()
	for {
		if err := a.timer.Wait(); !errors.Is(err, timerfd.ErrClockSet) {
			return ended(ctx, fmt.Errorf("clockwatch: %w", err))
		}
		if err := a.timer.Arm(never); err != nil {
			return ended(ctx, fmt.Errorf("clockwatch: %w", err))
		}
		onJump()
	}
}

// ended is nil when ctx ending is what stopped the watch, else err.
func ended(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil
	}
	return err
}
