package wallclock

import "time"

// Left is how long it is at now until ends, rounded up to whole units: 0
// once ends has come.
func Left(ends, now time.Time, unit time.Duration) time.Duration {
	return max((ends.Sub(now) + unit - 1).Truncate(unit), 0)
}
