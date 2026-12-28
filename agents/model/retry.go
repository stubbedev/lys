package model

import (
	"context"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/backoff"
)

const (
	// DefaultRetries is how often a request is made again.
	DefaultRetries = 3

	firstRetry    = 5 * time.Second
	maxRetryAfter = time.Minute
)

var waits = backoff.Exponential{Initial: firstRetry, Max: maxRetryAfter}

// Retry calls try, and up to most times again after an error that may pass.
// Before each wait it tells again of the wait, whose Reason is the error.
func Retry(ctx context.Context, most int, try func() error, again func(agentsapi.Retry)) error {
	for attempt := 1; ; attempt++ {
		err := try()
		if err == nil || ctx.Err() != nil || attempt > most {
			return err
		}
		after, ok := Retryable(err)
		if !ok {
			return err
		}
		if after == 0 {
			after = waits.Delay(attempt)
		}
		again(agentsapi.Retry{Attempt: attempt, Most: most, Reason: err.Error(), At: time.Now().Add(after).UTC()})
		timer := time.NewTimer(after)
		select {
		case <-ctx.Done():
			timer.Stop()
			return context.Cause(ctx)
		case <-timer.C:
		}
	}
}
