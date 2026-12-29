package client

import (
	"time"
)

// The hours of a working day, in which a time to meet is looked for.
const (
	workBegins = 9
	workEnds   = 17
	// meetingStep is what times to meet begin on.
	meetingStep = 30 * time.Minute
)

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

// workAfter is t, or the beginning of the next working hours after it that
// have room for length; those longer than a working day have it for none.
func workAfter(t time.Time, length time.Duration) time.Time {
	for {
		y, m, d := t.Date()
		begins, ends := time.Date(y, m, d, workBegins, 0, 0, 0, t.Location()), time.Date(y, m, d, workEnds, 0, 0, 0, t.Location())
		if t.Before(begins) {
			t = begins
		}
		if day := t.Weekday(); day != time.Saturday && day != time.Sunday && !t.Add(length).After(ends) {
			return t
		}
		t = time.Date(y, m, d+1, 0, 0, 0, 0, t.Location())
	}
}

// suiting are the first n times of length, after from and over by until, in
// working hours and clear of all that is taken.
func suiting(taken []span, from, until time.Time, length time.Duration, n int) []span {
	if length <= 0 || length > (workEnds-workBegins)*time.Hour {
		return nil
	}
	var out []span
	at := from
	for len(out) < n {
		at = workAfter(nextStep(at), length)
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
