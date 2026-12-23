package inhibitduration

import (
	"errors"
	"fmt"
	"math"
	"testing"
	"time"
)

func TestADurationKeepsItsSecondsAndRoundsItsMinutesUp(t *testing.T) {
	for _, tc := range []struct {
		seconds, minutes uint32
	}{{0, 0}, {1, 1}, {60, 1}, {61, 2}, {MaxSeconds, MaxMinutes}} {
		d, err := OfSeconds(tc.seconds)
		if err != nil {
			t.Fatal(err)
		}
		if d.Seconds() != tc.seconds || d.Minutes() != tc.minutes || d.Length() != time.Duration(tc.seconds)*time.Second || d.Indefinite() != (tc.seconds == 0) {
			t.Errorf("%d seconds: %d s, %d min, %v, indefinite %v; want %d min", tc.seconds, d.Seconds(), d.Minutes(), d.Length(), d.Indefinite(), tc.minutes)
		}
	}
	if d, err := OfMinutes(MaxMinutes); err != nil || d.Seconds() != MaxSeconds {
		t.Errorf("the longest minutes: %d s, %v; want %d", d.Seconds(), err, uint32(MaxSeconds))
	}
	if d, err := Lasting(90*time.Second + time.Nanosecond); err != nil || d.Seconds() != 91 {
		t.Errorf("a length past 90 s: %d s, %v; want it rounded up to 91", d.Seconds(), err)
	}
}

func TestADurationOutOfRangeIsRefused(t *testing.T) {
	refused := func(d Duration, err error, why string) {
		t.Helper()
		if want := "idle inhibit duration out of range: " + why; !errors.Is(err, ErrDurationRange) || err.Error() != want || d != (Duration{}) {
			t.Errorf("= %+v, %v; want %q", d, err, want)
		}
	}
	for _, n := range []int64{MaxMinutes + 1, math.MaxUint32, math.MaxUint32 + 1, -1} {
		d, err := OfMinutes(n)
		refused(d, err, fmt.Sprintf("%d minutes, valid 0-71582788", n))
	}
	for _, n := range []uint32{MaxSeconds + 1, math.MaxUint32} {
		d, err := OfSeconds(n)
		refused(d, err, fmt.Sprintf("%d seconds, valid 0-4294967280", n))
	}
	for _, length := range []time.Duration{0, -time.Minute, MaxSeconds*time.Second + 1, math.MaxInt64} {
		d, err := Lasting(length)
		refused(d, err, fmt.Sprintf("%v, valid above 0 up to %v", length, MaxSeconds*time.Second))
	}
}
