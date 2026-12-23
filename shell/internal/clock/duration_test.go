package clock_test

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/shell/internal/clock"
)

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Second:            "0:00",
		0:                       "0:00",
		59 * time.Second:        "0:59",
		time.Minute:             "1:00",
		1999 * time.Millisecond: "0:01",
		time.Hour:               "1:00:00",
		3661 * time.Second:      "1:01:01",
		7325 * time.Second:      "2:02:05",
	} {
		if got := clock.FormatDuration(d); got != want {
			t.Errorf("FormatDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestLeftRoundsUpToWholeUnitsAndEndsAtZero(t *testing.T) {
	ends := time.Unix(1000, 0)
	for before, want := range map[time.Duration]time.Duration{
		90 * time.Second:         90 * time.Second,
		89500 * time.Millisecond: 90 * time.Second,
		time.Nanosecond:          time.Second,
		0:                        0,
		-time.Hour:               0,
	} {
		if got := clock.Left(ends, ends.Add(-before), time.Second); got != want {
			t.Errorf("%v before the end: %v left, want %v", before, got, want)
		}
	}
}
