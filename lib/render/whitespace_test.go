package render

import (
	"testing"
	"time"
)

func TestWhiteSpaceCollapsingKeepsNewlinesOnlyForPreLine(t *testing.T) {
	const s = "  one \t two \n  three  \r\n four  "
	if got, want := CollapseWhiteSpace(s), "one two three four"; got != want {
		t.Errorf("CollapseWhiteSpace(%q) = %q, want %q", s, got, want)
	}
	if got, want := CollapseSpaces(s), "one two\nthree\nfour"; got != want {
		t.Errorf("CollapseSpaces(%q) = %q, want %q", s, got, want)
	}
}

func TestAGPADelayMayBeNegativeAndADurationMayNot(t *testing.T) {
	var d time.Duration
	if err := gpaDelay(&d)("-250ms"); err != nil || d != -250*time.Millisecond {
		t.Errorf("delay -250ms = %v, %v; want -250ms", d, err)
	}
	if err := gpaDuration(&d)("-1s"); err == nil {
		t.Errorf("duration -1s read as %v, want refused", d)
	}
	if err := gpaDuration(&d)("1.5s"); err != nil || d != 1500*time.Millisecond {
		t.Errorf("duration 1.5s = %v, %v; want 1.5s", d, err)
	}
	for _, bad := range []string{"1", "1h", "NaNs", "ms"} {
		if err := gpaDelay(&d)(bad); err == nil {
			t.Errorf("delay %q read as %v, want refused", bad, d)
		}
	}
}
