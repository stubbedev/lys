package main

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/power/energy"
)

type samples []energy.Sample

func (s *samples) Sample(func() time.Time) (energy.Sample, error) {
	if len(*s) == 0 {
		return energy.Sample{}, errors.New("no more samples")
	}
	next := (*s)[0]
	*s = (*s)[1:]
	return next, nil
}

func TestTheReportNamesEachThreadsWakeupsUnderTheKeysTheIdleGateReads(t *testing.T) {
	at := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	const scope = "user.slice/app.slice/compositor.scope"
	running := func(cpu time.Duration, wakeups uint64) []energy.Group {
		return []energy.Group{{Cgroup: scope, CPU: cpu, Processes: []energy.Process{{
			ID: energy.ProcessID{PID: 10}, Command: "compositor", CPU: cpu,
			Threads: []energy.Thread{{TID: 12, Name: "render", Switches: wakeups}},
		}}}}
	}
	var slept time.Duration
	report, err := measure(&samples{{At: at, Groups: running(0, 100)}, {At: at.Add(4 * time.Second), Groups: running(2*time.Second, 140)}},
		4*time.Second, func(d time.Duration) { slept += d })
	if err != nil || slept != 4*time.Second {
		t.Fatalf("slept %s, %v", slept, err)
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Covered int64
		Apps    []struct {
			Cgroup  string
			PIDs    []uint32
			GPU     *float64
			Threads []struct {
				PID, TID uint32
				Name     string
				Wakeups  float64
			}
		}
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Covered != int64(4*time.Second) || len(got.Apps) != 1 {
		t.Fatalf("report %s", raw)
	}
	app := got.Apps[0]
	if app.Cgroup != scope || len(app.PIDs) != 1 || app.PIDs[0] != 10 || app.GPU == nil || len(app.Threads) != 1 {
		t.Fatalf("app %s", raw)
	}
	if th := app.Threads[0]; th.PID != 10 || th.TID != 12 || th.Name != "render" || th.Wakeups != 10 {
		t.Errorf("thread %+v, want render of 10/12 waking 10 times a second", th)
	}
}

func TestNothingIsReportedOfAWindowNotMeasured(t *testing.T) {
	still := func(time.Duration) {}
	for _, over := range []time.Duration{0, -time.Second} {
		if r, err := measure(&samples{{}, {}}, over, still); err == nil {
			t.Errorf("a window of %s reported %+v", over, r)
		}
	}
	if r, err := measure(&samples{{}}, time.Second, still); err == nil {
		t.Errorf("a failed second sample reported %+v", r)
	}
}
