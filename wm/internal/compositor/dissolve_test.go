package compositor

import (
	"testing"
	"time"
)

func TestADissolveStartsOnItsFirstFrameUnlessNoneComes(t *testing.T) {
	asked := time.Minute
	for _, c := range []struct {
		name        string
		frame, want time.Duration
	}{
		{"a frame drawn at once", asked, asked},
		{"a frame drawn two refreshes later", asked + 33*time.Millisecond, asked + 33*time.Millisecond},
		{"a frame drawn at the slack", asked + dissolveStartSlack, asked + dissolveStartSlack},
		{"a frame drawn once an output woke", asked + time.Hour, asked},
	} {
		if got := dissolveStart(asked, c.frame); got != c.want {
			t.Errorf("%s starts the dissolve at %v, not %v", c.name, got, c.want)
		}
	}
}
