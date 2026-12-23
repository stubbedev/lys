package wallclock

import (
	"testing"
	"time"
)

func TestLeftRoundsUpToWholeUnitsAndEndsAtZero(t *testing.T) {
	ends := time.Unix(1000, 0)
	for _, c := range []struct{ before, unit, want time.Duration }{
		{90 * time.Second, time.Second, 90 * time.Second},
		{89500 * time.Millisecond, time.Second, 90 * time.Second},
		{time.Nanosecond, time.Second, time.Second},
		{time.Second, time.Minute, time.Minute},
		{time.Minute, time.Minute, time.Minute},
		{time.Minute + 1, time.Minute, 2 * time.Minute},
		{0, time.Second, 0},
		{-time.Hour, time.Second, 0},
	} {
		if got := Left(ends, ends.Add(-c.before), c.unit); got != c.want {
			t.Errorf("%v before the end: %v left in units of %v, want %v", c.before, got, c.unit, c.want)
		}
	}
}
