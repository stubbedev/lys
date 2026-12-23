package wallclock

import (
	"strings"
	"time"
)

// Left is how long it is at now until ends, rounded up to whole units: 0
// once ends has come.
func Left(ends, now time.Time, unit time.Duration) time.Duration {
	return max((ends.Sub(now) + unit - 1).Truncate(unit), 0)
}

// FormatDuration spells d as a person writes it: 4m, 1h, 1h30m, 1m30s,
// without the zero tails time.Duration's String keeps.
func FormatDuration(d time.Duration) string {
	s := d.String()
	if trimmed, ok := strings.CutSuffix(s, "m0s"); ok {
		s = trimmed + "m"
	}
	if trimmed, ok := strings.CutSuffix(s, "h0m"); ok {
		s = trimmed + "h"
	}
	return s
}
