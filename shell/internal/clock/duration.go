package clock

import (
	"fmt"
	"time"
)

// Left is how long it is at now until ends, rounded up to whole units: 0
// once ends has come.
func Left(ends, now time.Time, unit time.Duration) time.Duration {
	return max((ends.Sub(now) + unit - 1).Truncate(unit), 0)
}

// FormatDuration is d as M:SS, or H:MM:SS from an hour.
func FormatDuration(d time.Duration) string {
	seconds := max(d/time.Second, 0)
	if hours := seconds / 3600; hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
