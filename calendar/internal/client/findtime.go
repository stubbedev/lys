package client

import (
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/widget"
)

// meetingStep is what times to meet begin on.
const meetingStep = 30 * time.Minute

// span is a stretch of time.
type span struct{ from, to time.Time }

// nextStep is t, or the next time after it that a meeting begins on.
func nextStep(t time.Time) time.Time {
	y, m, d := t.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, t.Location())
	if past := t.Sub(day) % meetingStep; past != 0 {
		return t.Add(meetingStep - past)
	}
	return t
}

// workAfter is t, or the beginning of the next hours of work after it that
// have room for length; those longer than a working day have it for none.
func workAfter(t time.Time, work config.WorkHours, length time.Duration) time.Time {
	for {
		if begins := work.From().On(t); t.Before(begins) {
			t = begins
		}
		if !widget.DateOf(t).IsWeekend() && !t.Add(length).After(work.To().On(t)) {
			return t
		}
		y, m, d := t.Date()
		t = time.Date(y, m, d+1, 0, 0, 0, 0, t.Location())
	}
}

// suiting are the first n times of length, after from and over by until, in
// the hours of work and clear of all that is taken.
func suiting(taken []span, work config.WorkHours, from, until time.Time, length time.Duration, n int) []span {
	if length <= 0 || length > time.Duration(work.To().Minutes()-work.From().Minutes())*time.Minute {
		return nil
	}
	var out []span
	at := from
	for len(out) < n {
		at = workAfter(nextStep(at), work, length)
		end := at.Add(length)
		if end.After(until) {
			return out
		}
		clear := true
		for _, t := range taken {
			if t.from.Before(end) && at.Before(t.to) {
				at, clear = t.to, false
				break
			}
		}
		if clear {
			out = append(out, span{at, end})
			at = end
		}
	}
	return out
}
