package power

import (
	"context"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/pause"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/power/sleep"
)

type daemon struct {
	charge.Handler

	server  *charge.Server
	profile *profile.Server
}

type pauses struct {
	pause.Handler

	resumed atomic.Int32
}

func (d *daemon) SetActive(_ context.Context, _ profile.Caller, p profile.Profile) error {
	if p == profile.Performance {
		return profile.Refusal{Reason: "polkit says no"}
	}
	d.profile.Publish(p)
	return nil
}

func (d *daemon) SetLimit(_ context.Context, _ charge.Caller, limit charge.Limit) error {
	d.server.Publish(charge.State{Limit: limit, Reason: charge.ReasonHolding, Dock: charge.DockDocked})
	return nil
}

func (d *daemon) ChargeFull(context.Context, charge.Caller) error {
	d.server.Publish(charge.State{Limit: charge.Limit90, Reason: charge.ReasonRequested, Dock: charge.DockDocked})
	return nil
}

func (p *pauses) Resume(context.Context, pause.Caller) error {
	p.resumed.Add(1)
	return nil
}

type machine struct{}

func (machine) Knobs(context.Context) (device.Knobs, error) {
	return device.Knobs{Mode: device.ModeAlways, Rivals: []device.Rival{device.TLP}, Knobs: []device.Knob{
		{Kind: device.NVMeAPST, Subject: "nvme0", Current: "a", Want: "b", Reason: device.APSTOn},
	}}, nil
}

func (machine) WakeSources(context.Context) (device.WakeSources, error) {
	return device.WakeSources{USB: device.WakeBattery, Sources: []device.WakeSource{{Kind: device.WakeACPI, Name: "XHC", Deepest: "S3", Nodes: []string{"pci:0"}}}}, nil
}

func exported[S any](t *testing.T) func(S, func(), error) S {
	return func(server S, unexport func(), err error) S {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(unexport)
		return server
	}
}

func reach(t *testing.T, bus *dbustest.Bus) (op.Service[power], power) {
	t.Helper()
	bus.UseAsSystemBus(t)
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	on := onPower1(connections)
	p, err := on.Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return on, p
}

func unit(t *testing.T) func(pause.Unit, error) pause.Unit {
	return func(u pause.Unit, err error) pause.Unit {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
}

func TestTheServiceOverPower1(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	me := intconv.Must[uint32](os.Getuid())
	docker, sync, stranger := unit(t)(pause.System("docker.service")), unit(t)(pause.User(me, "sync.service")), unit(t)(pause.User(me+1, "theirs.service"))
	slept, woke := time.Unix(1000, 0), time.Unix(8200, 0)
	served, held := &daemon{}, &pauses{}
	served.profile = exported[*profile.Server](t)(profile.Export(conn, served, profile.Balanced))
	served.server = exported[*charge.Server](t)(charge.Export(conn, served, charge.State{Limit: charge.Limit80, Reason: charge.ReasonUnplug, FullBy: time.Unix(5000, 0), Dock: charge.DockUndocked}))
	exported[*pause.Server](t)(pause.Export(conn, held, pause.State{
		Picks:   []pause.Unit{docker, sync, stranger},
		Entries: []pause.Entry{{Unit: docker, Status: pause.StatusPaused}, {Unit: stranger, Status: pause.StatusPaused}},
	}))
	exported[*sleep.Server](t)(sleep.Export(conn, []sleep.Report{
		{Slept: slept, Woke: woke, Depth: sleep.Unmeasured()},
		{Slept: slept.Add(time.Hour), Woke: woke.Add(time.Hour), Depth: sleep.Measured(0.5), Drain: sleep.Drew(700), Blockers: []string{"USB"}, Wake: sleep.Woken("lid"), Hibernated: time.Minute},
	}))
	unexport, err := device.Export(conn, machine{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
	dbusxtest.Own(t, conn, powerbus.Name)
	on, p := reach(t, bus)

	if got, err := p.Profile(t.Context()); err != nil || got != "balanced" {
		t.Errorf("profile: got %q, %v", got, err)
	}
	if err := p.SetProfile(t.Context(), "power-saver"); err != nil {
		t.Errorf("set the profile: %v", err)
	}
	if got, err := p.Profile(t.Context()); err != nil || got != "power-saver" {
		t.Errorf("profile after setting it: got %q, %v", got, err)
	}
	if err := p.SetProfile(t.Context(), "performance"); err == nil || on.Kind(err) != op.Refused {
		t.Errorf("a refused profile: got %v, want a refusal", err)
	}
	st, err := p.Charge(t.Context())
	if err != nil || !st.FullBy.Equal(time.Unix(5000, 0)) {
		t.Errorf("charge: got %+v, %v", st, err)
	}
	st.FullBy = time.Time{}
	if want := (Charge{LimitPercent: 80, ResumePercent: 75, Reason: "unplug", Dock: "undocked"}); st != want {
		t.Errorf("charge: got %+v, want %+v", st, want)
	}
	if err := p.SetLimit(t.Context(), 90); err != nil {
		t.Errorf("set the limit: %v", err)
	}
	if got, err := p.Charge(t.Context()); err != nil || got.LimitPercent != 90 || got.Reason != "holding" {
		t.Errorf("charge after setting the limit: got %+v, %v", got, err)
	}
	if err := p.ChargeFull(t.Context()); err != nil {
		t.Errorf("charge to full: %v", err)
	}
	if got, err := p.Charge(t.Context()); err != nil || got.Reason != "requested" {
		t.Errorf("charge after asking for full: got %+v, %v", got, err)
	}
	if got, err := p.Health(t.Context()); err != nil || got != (Health{}) {
		t.Errorf("a battery that reports nothing: got %+v, %v", got, err)
	}
	served.server.PublishHealth(charge.Health{Capacity: charge.Capacity{Full: 4_200_000, Design: 5_000_000, Unit: charge.UnitCharge}, Cycles: 7})
	if got, err := p.Health(t.Context()); err != nil || got != (Health{Percent: 84, Full: 4.2, Design: 5, Unit: "Ah", Cycles: 7}) {
		t.Errorf("a battery that counts charge: got %+v, %v", got, err)
	}
	served.server.PublishHealth(charge.Health{Capacity: charge.Capacity{Full: 30_000_000, Design: 40_000_000, Unit: charge.UnitEnergy}})
	if got, err := p.Health(t.Context()); err != nil || got != (Health{Percent: 75, Full: 30, Design: 40, Unit: "Wh"}) {
		t.Errorf("a battery that counts energy: got %+v, %v", got, err)
	}
	served.server.PublishNextUnplug(time.Unix(6000, 0))
	if got, err := p.Charge(t.Context()); err != nil || !got.NextUnplug.Equal(time.Unix(6000, 0)) {
		t.Errorf("the next unplug: got %+v, %v", got, err)
	}
	knobs := Devices{Policy: "always", Rivals: []string{"tlp"}, Knobs: []Knob{{Kind: "nvme-apst", Device: "nvme0", Current: "a", Want: "b", Reason: "apst-on", Explanation: "enabled"}}}
	if got, err := p.Devices(t.Context()); err != nil || !reflect.DeepEqual(got, knobs) {
		t.Errorf("devices: got %+v, %v; want %+v", got, err, knobs)
	}
	wakers := Wakers{USBPolicy: "battery", Devices: []Waker{{Kind: "acpi", Name: "XHC", WakesFrom: "S3", StandsFor: []string{"pci:0"}}}}
	if got, err := p.Wakers(t.Context()); err != nil || !reflect.DeepEqual(got, wakers) {
		t.Errorf("wakers: got %+v, %v; want %+v", got, err, wakers)
	}
	units := []Unit{{Name: "docker.service", Scope: "system", Status: "paused"}, {Name: "sync.service", Scope: "user", Status: "picked"}}
	if got, err := p.Units(t.Context()); err != nil || !reflect.DeepEqual(got, units) {
		t.Errorf("units: got %+v, %v; want %+v, without another user's", got, err, units)
	}
	if err := p.Resume(t.Context()); err != nil || held.resumed.Load() != 1 {
		t.Errorf("resume: got %v after %d calls", err, held.resumed.Load())
	}
	sleeps, err := p.Sleeps(t.Context())
	if err != nil || len(sleeps) != 2 {
		t.Fatalf("sleeps: got %+v, %v", sleeps, err)
	}
	last := sleeps[0]
	if !last.Woke.Equal(woke.Add(time.Hour)) || last.Depth != "shallow" || last.DeepPercent == nil || *last.DeepPercent != 50 || last.DrainMilliwatts == nil || *last.DrainMilliwatts != 700 ||
		!reflect.DeepEqual(last.WokenBy, []string{"lid"}) || !reflect.DeepEqual(last.Blockers, []string{"USB"}) || last.HibernatedSeconds != 60 {
		t.Errorf("the last sleep: got %+v", last)
	}
	if first := sleeps[1]; first.Depth != "unmeasured" || first.DeepPercent != nil || first.DrainMilliwatts != nil {
		t.Errorf("an unmeasured sleep: got %+v, want no figures", first)
	}

	t.Run("a part it runs without is no stopped service", func(t *testing.T) {
		for name, call := range map[string]func(context.Context) (Energy, error){
			"energy":  p.Energy,
			"measure": func(ctx context.Context) (Energy, error) { return p.Measure(ctx, time.Second) },
		} {
			if _, err := call(t.Context()); err == nil || on.Kind(err) != op.Failed {
				t.Errorf("%s: got %v, want a failure of a running service", name, err)
			}
		}
		got, err := glance(t.Context(), p, op.None{})
		if err != nil || !reflect.DeepEqual(got.Off, []string{partEnergy}) || got.Profile != "power-saver" || got.Charge == nil || got.LastSleep == nil || len(got.Paused) != 1 {
			t.Errorf("status without the energy meter: got %+v, %v", got, err)
		}
	})
}

func serveEnergy(t *testing.T, conn *dbus.Conn, watch func(*energy.Server)) *energy.Server {
	t.Helper()
	var server *energy.Server
	server = exported[*energy.Server](t)(energy.Export(conn, func() { watch(server) }))
	dbusxtest.Own(t, conn, powerbus.Name)
	return server
}

func TestMeasuringAsksForSamplesAndWaitsUntilTheyCoverEnough(t *testing.T) {
	bus := dbustest.Start(t)
	covering := func(d time.Duration) energy.Report {
		return energy.Report{Covered: d, Source: energy.SourceNone, Apps: []energy.App{{Cgroup: "app.slice/foot.scope", Command: "foot", PIDs: []uint32{3}, CPU: 0.5, Wakeups: 3, Impact: 0.5}}}
	}
	serveEnergy(t, bus.Conn(t), func(s *energy.Server) {
		go func() {
			for _, covered := range []time.Duration{2 * time.Second, 4 * time.Second} {
				if err := s.Publish(covering(covered)); err != nil {
					t.Error(err)
				}
			}
		}()
	})
	_, p := reach(t, bus)

	got, err := p.Measure(t.Context(), 3*time.Second)
	want := Energy{CoveredSeconds: 4, MeasuredBy: "none", Panels: []Panel{}, Apps: []App{{Command: "foot", Unit: "foot.scope", PIDs: []uint32{3}, CPUPercent: 50, WakeupsPerSecond: 3, ImpactPercent: 50}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	if got, err := p.Energy(t.Context()); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("what is measured already: got %+v, %v; want %+v", got, err, want)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := p.Measure(ctx, time.Hour); err == nil {
		t.Error("a report that covers too little was taken")
	}
}

func TestNoDaemonIsNotRunning(t *testing.T) {
	bus := dbustest.Start(t)
	on, p := reach(t, bus)
	if _, err := glance(t.Context(), p, op.None{}); err == nil || on.Kind(err) != op.NotRunning {
		t.Errorf("status: got %v, want an error that says lys-power is not running", err)
	}
	if _, err := p.Measure(t.Context(), time.Second); err == nil || on.Kind(err) != op.NotRunning {
		t.Errorf("measure: got %v, want an error that says lys-power is not running", err)
	}
}
