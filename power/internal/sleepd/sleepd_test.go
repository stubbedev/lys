package sleepd

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/internal/sleepcheck"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/sleep"
)

var slept = time.Date(2026, 11, 20, 23, 0, 0, 0, time.UTC)

type script struct {
	mu    sync.Mutex
	shots []sleepcheck.Snapshot
}

func (s *script) Snapshot(at time.Time) (sleepcheck.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	shot := s.shots[0]
	s.shots = s.shots[1:]
	shot.At = at
	return shot, nil
}

type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
}

func reading(residency, energy uint64) sleepcheck.Snapshot {
	return sleepcheck.Snapshot{OnBattery: true, Residency: &sleepcheck.Residency{Counter: sleepcheck.CounterLPIT, Micros: residency}, Energy: &energy, Wakeups: map[string]uint64{}}
}

type daemon struct {
	fake   *logindtest.Logind
	client *sleep.Client
	clock  *clock
	files  Files
	done   chan error
	cancel context.CancelFunc
}

func start(t *testing.T, probe sleepcheck.Prober) *daemon {
	t.Helper()
	fake := logindtest.Start(t, logindtest.Config{})
	dir := t.TempDir()
	files := Files{Reports: filepath.Join(dir, "sleeps"), Hibernating: filepath.Join(dir, "hibernating")}
	d := &daemon{fake: fake, client: sleep.NewClient(fake.Bus.Conn(t)), clock: &clock{at: slept}, files: files, done: make(chan error, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	conn := fake.Bus.Conn(t)
	reporter := export(t, conn, Config{Probe: probe, Files: d.files, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: d.clock.now})
	go func() { d.done <- reporter.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := waittest.For(t, d.done, "sleepd to end"); err != nil {
			t.Errorf("sleepd ended with %v", err)
		}
	})
	if held := fake.Inhibitors.Load(); held != 1 {
		t.Fatalf("%d inhibitors once the reports are exported, want sleepd's delay", held)
	}
	return d
}

// export exports the reports on conn as lys-power does, name and all.
func export(t *testing.T, conn *dbus.Conn, cfg Config) *Reporter {
	t.Helper()
	reporter, err := Export(t.Context(), conn, time.Minute, cfg)
	if err != nil {
		t.Fatal(err)
	}
	dbusxtest.Own(t, conn, powerbus.Name)
	return reporter
}

func TestWithoutLogindNoReportsAreExported(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	dir := t.TempDir()
	if _, err := Export(t.Context(), conn, time.Minute, Config{Probe: &script{}, Files: Files{Reports: filepath.Join(dir, "sleeps"), Hibernating: filepath.Join(dir, "hibernating")}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: time.Now}); err == nil {
		t.Fatal("the reports were exported with no logind to tell of a sleep")
	}
	dbusxtest.Own(t, conn, powerbus.Name)
	if got, err := sleep.NewClient(bus.Conn(t)).Sleeps(t.Context()); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("Sleeps = %v, %v; want ErrUnavailable", got, err)
	}
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Errorf("the refused export left the match rules %q", rules)
	}
}

func TestTheReporterEndsWithTheContextItWasExportedUnder(t *testing.T) {
	fake := logindtest.Start(t, logindtest.Config{})
	ctx, cancel := context.WithCancel(t.Context())
	dir := t.TempDir()
	reporter, err := Export(ctx, fake.Bus.Conn(t), time.Minute, Config{Probe: &script{}, Files: Files{Reports: filepath.Join(dir, "sleeps"), Hibernating: filepath.Join(dir, "hibernating")}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- reporter.Run(t.Context()) }()
	cancel()
	if err := waittest.For(t, done, "sleepd to end"); err != nil {
		t.Errorf("sleepd ended with %v", err)
	}
}

func (d *daemon) sleeps(t *testing.T, n int) []sleep.Report {
	t.Helper()
	var got []sleep.Report
	waittest.Until(t, func() bool {
		var err error
		got, err = d.client.Sleeps(context.Background())
		return err == nil && len(got) == n
	}, "the sleep reports")
	return got
}

func TestAShallowSleepIsMeasuredAcrossItAndKept(t *testing.T) {
	probe := &script{shots: []sleepcheck.Snapshot{reading(0, 50_000_000), reading(uint64(time.Hour.Microseconds()), 44_000_000)}}
	d := start(t, probe)
	d.sleep(t, slept.Add(4*time.Hour))
	d.fake.PrepareForSleep(t, false)
	got := d.sleeps(t, 1)
	if mw, ok := got[0].Drained(); !ok || mw != 1500 || !got[0].Slept.Equal(slept) {
		t.Errorf("the sleep reads %+v, want a shallow one drawing 1500 mW", got[0])
	}
	waittest.Until(t, func() bool { return d.fake.Inhibitors.Load() == 1 }, "the inhibitor taken again for the next sleep")
	kept, err := sleepcheck.Load(d.files.Reports)
	if err != nil || len(kept) != 1 || kept[0].Depth.Kind() != sleep.DepthShallow {
		t.Errorf("kept %+v, %v", kept, err)
	}
}

func TestAWakeWithoutASleepBeforeItReportsNothing(t *testing.T) {
	probe := &script{shots: []sleepcheck.Snapshot{reading(0, 50_000_000), reading(1, 50_000_000)}}
	d := start(t, probe)
	d.fake.PrepareForSleep(t, false)
	d.sleep(t, slept.Add(time.Hour))
	d.fake.PrepareForSleep(t, false)
	got := d.sleeps(t, 1)
	if !got[0].Slept.Equal(slept) || got[0].Asleep() != time.Hour {
		t.Errorf("the one sleep reads %+v, want the one from %s that lasted an hour", got[0], slept)
	}
}

func TestTheKeptSleepsAreServedFromTheStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sleeps")
	r := sleepcheck.Assess(reading(0, 50_000_000), reading(1, 49_000_000))
	if _, err := sleepcheck.Record(path, nil, r); err != nil {
		t.Fatal(err)
	}
	fake := logindtest.Start(t, logindtest.Config{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	reporter := export(t, fake.Bus.Conn(t), Config{Probe: &script{}, Files: Files{Reports: path, Hibernating: filepath.Join(t.TempDir(), "hibernating")}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: time.Now})
	go func() { done <- reporter.Run(ctx) }()
	if got, err := sleep.NewClient(fake.Bus.Conn(t)).Sleeps(t.Context()); err != nil || len(got) != 1 {
		t.Errorf("Sleeps = %+v, %v; want the kept sleep", got, err)
	}
	cancel()
	if err := waittest.For(t, done, "sleepd to end"); err != nil {
		t.Errorf("sleepd ended with %v", err)
	}
}

func (d *daemon) sleep(t *testing.T, until time.Time) {
	t.Helper()
	d.fake.PrepareForSleep(t, true)
	waittest.Until(t, func() bool { return d.fake.Inhibitors.Load() == 0 }, "the inhibitor released for the sleep")
	d.clock.set(until)
}

func (d *daemon) hibernate(t *testing.T, at time.Time, s sleepcheck.Snapshot, held time.Duration, resuspended ...sleepcheck.Snapshot) {
	t.Helper()
	hook := func(step sleepcheck.HookStep, shots []sleepcheck.Snapshot, now time.Time, suspended time.Duration) {
		t.Helper()
		if err := sleepcheck.Hook(step, &script{shots: shots}, d.files.Hibernating, sleepcheck.Moment{At: now, Suspended: suspended}); err != nil {
			t.Fatal(err)
		}
	}
	hook(sleepcheck.HookHibernating, []sleepcheck.Snapshot{s}, at, time.Minute)
	hook(sleepcheck.HookHibernated, nil, at, time.Minute+held)
	for _, r := range resuspended {
		hook(sleepcheck.HookHibernationFailed, []sleepcheck.Snapshot{r}, r.At, time.Minute+held)
	}
}

func TestASuspendThenHibernateIsReportedUpToTheHibernation(t *testing.T) {
	probe := &script{shots: []sleepcheck.Snapshot{reading(0, 50_000_000), reading(0, 47_500_000)}}
	d := start(t, probe)
	d.sleep(t, slept.Add(220*time.Minute))
	d.hibernate(t, slept.Add(time.Hour), reading(0, 47_600_000), 160*time.Minute)
	d.fake.PrepareForSleep(t, false)
	got := d.sleeps(t, 1)[0]
	if mw, ok := got.Drained(); !ok || mw != 2400 || got.Asleep() != time.Hour || got.Hibernated != 160*time.Minute {
		t.Errorf("the sleep reads %+v, want an hour shallow drawing 2400 mW, then 160 min hibernated", got)
	}
	if _, err := os.Stat(d.files.Hibernating); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the hibernation's snapshot is left behind for the next sleep: %v", err)
	}
}

func TestAHibernationFromAnEarlierSleepIsNotThisOnes(t *testing.T) {
	probe := &script{shots: []sleepcheck.Snapshot{reading(0, 50_000_000), reading(0, 47_600_000)}}
	d := start(t, probe)
	d.hibernate(t, slept.Add(-time.Hour), reading(0, 49_000_000), 160*time.Minute)
	d.sleep(t, slept.Add(time.Hour))
	d.fake.PrepareForSleep(t, false)
	got := d.sleeps(t, 1)[0]
	if mw, ok := got.Drained(); !ok || mw != 2400 || got.Asleep() != time.Hour || got.Hibernated != 0 {
		t.Errorf("the sleep reads %+v, want the whole hour drawing 2400 mW and no hibernation", got)
	}
}

func TestAHibernationThatFailedIsReportedAsNone(t *testing.T) {
	probe := &script{shots: []sleepcheck.Snapshot{reading(0, 50_000_000), reading(0, 49_990_000)}}
	d := start(t, probe)
	d.sleep(t, slept.Add(20*time.Second))
	d.hibernate(t, slept.Add(time.Second), reading(0, 50_000_000), 400*time.Millisecond)
	d.fake.PrepareForSleep(t, false)
	got := d.sleeps(t, 1)[0]
	if !got.Slept.Equal(slept) || got.Asleep() != 20*time.Second || got.Hibernated != 0 {
		t.Errorf("the sleep reads %+v, want the 20 s from %s and nothing hibernated", got, slept)
	}
}

func TestTheSuspendAfterAFailedHibernationIsReportedApart(t *testing.T) {
	probe := &script{shots: []sleepcheck.Snapshot{reading(0, 50_000_000), reading(uint64((2 * time.Hour).Microseconds()), 46_800_000)}}
	d := start(t, probe)
	d.sleep(t, slept.Add(time.Hour+2*time.Minute+2*time.Hour))
	again := reading(0, 47_000_000)
	again.At = slept.Add(time.Hour + 2*time.Minute)
	d.hibernate(t, slept.Add(time.Hour), reading(0, 47_600_000), 0, again)
	d.fake.PrepareForSleep(t, false)
	got := d.sleeps(t, 2)
	if mw, ok := got[0].Drained(); !ok || mw != 2400 || got[0].Asleep() != time.Hour || got[0].Hibernated != 0 {
		t.Errorf("the first sleep reads %+v, want the hour shallow drawing 2400 mW, nothing hibernated", got[0])
	}
	if !got[1].Slept.Equal(again.At) || got[1].Asleep() != 2*time.Hour || got[1].Depth.Kind() != sleep.DepthDeep || got[1].Hibernated != 0 {
		t.Errorf("the second sleep reads %+v, want the deep two hours from %s", got[1], again.At)
	}
	kept, err := sleepcheck.Load(d.files.Reports)
	if err != nil || len(kept) != 2 {
		t.Errorf("kept %+v, %v; want both sleeps", kept, err)
	}
}
