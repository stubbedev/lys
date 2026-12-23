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

func TestADurationIsSpelledWithoutZeroTails(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "0s", 30 * time.Second: "30s", 90 * time.Second: "1m30s", 4 * time.Minute: "4m", 10 * time.Minute: "10m",
		time.Hour: "1h", 20 * time.Hour: "20h", 90 * time.Minute: "1h30m", time.Hour + 30*time.Second: "1h0m30s",
	} {
		if got := FormatDuration(d); got != want {
			t.Errorf("%v is spelled %q, want %q", d, got, want)
		}
	}
}
