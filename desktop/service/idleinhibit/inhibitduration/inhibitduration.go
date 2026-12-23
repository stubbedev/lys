package inhibitduration

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// The longest duration: whole minutes whose seconds still fit the uint32
// they cross the bus as.
const (
	MaxMinutes = math.MaxUint32 / secondsPerMinute
	MaxSeconds = MaxMinutes * secondsPerMinute

	secondsPerMinute = 60
)

// ErrDurationRange is a duration that is negative or above the longest.
var ErrDurationRange = errors.New("idle inhibit duration out of range")

// Duration is an inhibition's length in whole seconds, 0 for one without an
// end. Only its constructors make one that has an end, so none exceeds
// MaxSeconds.
type Duration struct{ seconds uint32 }

// OfMinutes is a duration of minutes, 0 for one without an end.
func OfMinutes(minutes int64) (Duration, error) {
	if minutes < 0 || minutes > MaxMinutes {
		return Duration{}, fmt.Errorf("%w: %d minutes, valid 0-%d", ErrDurationRange, minutes, MaxMinutes)
	}
	return Duration{seconds: uint32(minutes * secondsPerMinute)}, nil
}

// OfSeconds is a duration of seconds, 0 for one without an end.
func OfSeconds(seconds uint32) (Duration, error) {
	if seconds > MaxSeconds {
		return Duration{}, fmt.Errorf("%w: %d seconds, valid 0-%d", ErrDurationRange, seconds, MaxSeconds)
	}
	return Duration{seconds: seconds}, nil
}

// Lasting is a duration with an end, length from its start, rounded up to
// whole seconds. A length not above zero is ErrDurationRange.
func Lasting(length time.Duration) (Duration, error) {
	if length <= 0 || length > MaxSeconds*time.Second {
		return Duration{}, fmt.Errorf("%w: %v, valid above 0 up to %v", ErrDurationRange, length, MaxSeconds*time.Second)
	}
	return Duration{seconds: uint32((length + time.Second - 1) / time.Second)}, nil
}

// Seconds is the length in seconds, 0 for one without an end.
func (d Duration) Seconds() uint32 { return d.seconds }

// Minutes is the length in minutes, rounded up, 0 for one without an end.
func (d Duration) Minutes() uint32 {
	minutes := d.seconds / secondsPerMinute
	if d.seconds%secondsPerMinute > 0 {
		minutes++
	}
	return minutes
}

// Length is the length as a time.Duration, 0 for one without an end.
func (d Duration) Length() time.Duration { return time.Duration(d.seconds) * time.Second }

// Indefinite reports the zero duration, which has no end.
func (d Duration) Indefinite() bool { return d.seconds == 0 }
