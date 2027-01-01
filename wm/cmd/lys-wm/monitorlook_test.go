package main

import (
	"errors"
	"testing"
	"time"

	kdrm "github.com/stubbedev/lys/lib/drm"
)

func TestInputLooksForAMonitorOnlyWhileNoOutputIsLit(t *testing.T) {
	var now time.Duration
	lit, probes := false, 0
	m := monitorLook{
		now:   func() time.Duration { return now },
		lit:   func() bool { return lit },
		probe: func() error { probes++; return nil },
	}
	for _, step := range []struct {
		name string
		at   time.Duration
		lit  bool
		want int
	}{
		{"input on a lit output", 0, true, 0},
		{"the first input in the dark", time.Second, false, 1},
		{"input right after a probe", time.Second + kdrm.MonitorLookInterval - 1, false, 1},
		{"input an interval after the probe", time.Second + kdrm.MonitorLookInterval, false, 2},
		{"input once an output is lit", time.Hour, true, 2},
		{"input after the output went", time.Hour, false, 3},
	} {
		now, lit = step.at, step.lit
		if err := m.onInput(); err != nil {
			t.Fatal(err)
		}
		if probes != step.want {
			t.Errorf("%s: %d probes so far, want %d", step.name, probes, step.want)
		}
	}
}

func TestAFailedLookForAMonitorIsReported(t *testing.T) {
	failed := errors.New("probe failed")
	m := monitorLook{
		now:   func() time.Duration { return 0 },
		lit:   func() bool { return false },
		probe: func() error { return failed },
	}
	if err := m.onInput(); !errors.Is(err, failed) {
		t.Fatalf("got %v, want %v", err, failed)
	}
}
