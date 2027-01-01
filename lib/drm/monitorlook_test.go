package drm

import (
	"testing"
	"time"
)

func TestLooksForAMonitorAreAnIntervalApart(t *testing.T) {
	var m MonitorLook
	for _, step := range []struct {
		at   time.Duration
		want bool
	}{{0, true}, {1, false}, {1, false}, {2, true}, {3, false}, {9, true}} {
		if got := m.Due(step.at * MonitorLookInterval / 2); got != step.want {
			t.Errorf("at %d half intervals: due %t, want %t", step.at, got, step.want)
		}
	}
}
