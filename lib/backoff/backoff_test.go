package backoff_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/backoff"
)

func TestADelayDoublesUpToItsCap(t *testing.T) {
	e := backoff.Exponential{Initial: time.Second, Max: 5 * time.Second}
	var got []time.Duration
	for a := 1; a <= 5; a++ {
		got = append(got, e.Delay(a))
	}
	if want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second}; !slices.Equal(got, want) {
		t.Fatalf("delays %v, want %v", got, want)
	}
	if got := e.Delay(math.MaxInt); got != e.Max {
		t.Fatalf("the delay after endless failures is %v, want %v", got, e.Max)
	}
}

func TestOnlyAWaitThatGrowsIsTaken(t *testing.T) {
	for _, tc := range []struct {
		e  backoff.Exponential
		ok bool
	}{
		{backoff.Exponential{Initial: 1, Max: 1}, true},
		{backoff.Exponential{Initial: time.Second, Max: time.Minute}, true},
		{backoff.Exponential{}, false},
		{backoff.Exponential{Max: time.Second}, false},
		{backoff.Exponential{Initial: time.Second}, false},
		{backoff.Exponential{Initial: -1, Max: time.Second}, false},
	} {
		if err := tc.e.Check(); (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc.e, err)
		}
	}
}
