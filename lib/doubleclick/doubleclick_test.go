package doubleclick

import (
	"testing"
	"time"
)

func TestPairs(t *testing.T) {
	const first = 10 * time.Second
	for _, tt := range []struct {
		name string
		gap  time.Duration
		want bool
	}{
		{"at once", 0, true},
		{"just within the interval", 400*time.Millisecond - 1, true},
		{"at the interval's end", 400 * time.Millisecond, false},
		{"long after", time.Minute, false},
		{"before the first", -time.Millisecond, false},
	} {
		if got := Pairs(first, first+tt.gap); got != tt.want {
			t.Errorf("%s: Pairs is %v, want %v", tt.name, got, tt.want)
		}
	}
}
