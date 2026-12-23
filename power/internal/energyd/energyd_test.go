package energyd_test

import (
	"context"
	"io"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/internal/energyd"
	"github.com/stubbedev/lys/power/internal/meter"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/powerbus"
)

func TestCadence(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name     string
		lease    time.Time
		source   supply.Source
		every    time.Duration
		sampling bool
	}{
		{"watched on mains", now.Add(time.Second), supply.OnAC, energy.WatchedInterval, true},
		{"watched on battery", now.Add(time.Second), supply.OnBattery, energy.WatchedInterval, true},
		{"unwatched on battery", time.Time{}, supply.OnBattery, energy.BatteryInterval, true},
		{"a lapsed lease on battery", now, supply.OnBattery, energy.BatteryInterval, true},
		{"unwatched on mains", time.Time{}, supply.OnAC, 0, false},
		{"a lapsed lease on mains", now.Add(-time.Second), supply.OnAC, 0, false},
		{"unwatched without a battery", time.Time{}, supply.NoBattery, 0, false},
	} {
		every, sampling := energyd.Cadence(now, tc.lease, tc.source)
		if every != tc.every || sampling != tc.sampling {
			t.Errorf("%s: every %s sampling %v, want %s %v", tc.name, every, sampling, tc.every, tc.sampling)
		}
	}
}

type fakeSampler struct {
	threads int
	mu      sync.Mutex
	calls   int
	watched bool
	early   bool
}

func (f *fakeSampler) Sample(func() time.Time) (energy.Sample, meter.Gaps, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.watched {
		f.early = true
	}
	f.calls++
	threads := make([]energy.Thread, f.threads)
	for i := range threads {
		threads[i] = energy.Thread{TID: uint32(i + 1), Name: "t", Switches: uint64(f.calls)}
	}
	return energy.Sample{
		At:     time.Now(),
		Groups: []energy.Group{{Cgroup: "app.slice/a.scope", CPU: time.Duration(f.calls) * time.Second, Processes: []energy.Process{{ID: energy.ProcessID{PID: 1}, Command: "a", Threads: threads}}}},
	}, meter.Gaps{}, nil
}

func liveHeap() int64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

func TestAWatchStartsSamplingAndOnMainsNothingSamplesBefore(t *testing.T) {
	bus := dbustest.Start(t)
	sampler := &fakeSampler{}
	sources := make(chan supply.Source, 1)
	sources <- supply.OnAC
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	conn := bus.Conn(t)
	attribution, err := energyd.Export(conn, energyd.Config{Sampler: sampler, Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	dbusxtest.Own(t, conn, powerbus.Name)
	go func() { done <- attribution.Run(ctx, sources) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	client := energy.NewClient(bus.Conn(t))
	reports := dbusxtest.Following(t, client.Follow)
	waittest.For(t, reports, "the service on the bus")

	sampler.mu.Lock()
	sampler.watched = true
	sampler.mu.Unlock()
	if err := client.Watch(ctx); err != nil {
		t.Fatal(err)
	}
	for {
		r := waittest.For(t, reports, "a report")
		if !r.Measured() {
			continue
		}
		if len(r.Apps) != 1 || r.Apps[0].Command != "a" || r.Apps[0].CPU <= 0 {
			t.Errorf("report = %+v, want app a busy", r)
		}
		break
	}
	sampler.mu.Lock()
	defer sampler.mu.Unlock()
	if sampler.early {
		t.Error("sampled on mains before anyone watched")
	}
	if sampler.calls < 2 {
		t.Errorf("a measured report after %d samples, want two at least", sampler.calls)
	}
}

func TestTheReportAndItsMemoryAreGivenBackOnceNothingIsMeasured(t *testing.T) {
	bus := dbustest.Start(t)
	sources := make(chan supply.Source, 1)
	sources <- supply.OnAC
	var ahead atomic.Int64
	conn := bus.Conn(t)
	attribution, err := energyd.Export(conn, energyd.Config{
		Sampler: &fakeSampler{watched: true, threads: 50_000},
		Now:     func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) },
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	dbusxtest.Own(t, conn, powerbus.Name)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- attribution.Run(ctx, sources) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	client := energy.NewClient(bus.Conn(t))
	reports := dbusxtest.Following(t, client.Follow)
	waittest.For(t, reports, "the service on the bus")
	before := liveHeap()
	if err := client.Watch(ctx); err != nil {
		t.Fatal(err)
	}
	for !waittest.For(t, reports, "a measured report").Measured() {
		continue
	}
	const slack = 1 << 20
	if held := liveHeap() - before; held < 2*slack {
		t.Fatalf("a measured report holds %d bytes: too few to tell whether they are given back", held)
	}
	ahead.Store(int64(2 * energy.WatchLease))
	for waittest.For(t, reports, "the report to be taken back").Measured() {
		continue
	}
	if held := liveHeap() - before; held > slack {
		t.Errorf("%d bytes more than before the watch are live once it lapsed, want at most %d", held, slack)
	}
}
