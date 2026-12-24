package bar

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/sleep"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/sleepreport"
)

func TestTheLauncherListsTheProfilesLysPowerOffersInTheDropdownsOrder(t *testing.T) {
	src := &fakePPSource{snap: powerprofiles.Snapshot{
		Available: true, Active: powerprofiles.ProfilePerformance,
		Profiles: []string{powerprofiles.ProfilePerformance, powerprofiles.ProfilePowerSaver},
	}}
	cfg := config.Defaults().PowerProfiles
	p := launcherProfiles{src: src, icons: cfg.Icons()}
	list, active, err := p.Profiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []search.PowerProfile{
		{Name: powerprofiles.ProfilePowerSaver, Title: shelllocale.T("dropdown-battery-profile-saver"), Icon: cfg.Icons()[profileOf(powerprofiles.ProfilePowerSaver)].Name},
		{Name: powerprofiles.ProfilePerformance, Title: shelllocale.T("dropdown-battery-profile-performance"), Icon: cfg.Icons()[profileOf(powerprofiles.ProfilePerformance)].Name},
	}
	if !slices.Equal(list, want) || active != powerprofiles.ProfilePerformance {
		t.Fatalf("profiles %+v active %q, want %+v", list, active, want)
	}
	if err := p.SetProfile(context.Background(), powerprofiles.ProfilePowerSaver); err != nil || !slices.Equal(src.set, []string{powerprofiles.ProfilePowerSaver}) {
		t.Fatalf("set %v: %v", src.set, err)
	}
}

func TestWithoutLysPowerTheLauncherHasNoProfiles(t *testing.T) {
	p := launcherProfiles{src: &fakePPSource{snap: powerprofiles.Snapshot{Active: powerprofiles.ProfileBalanced}}}
	if list, _, err := p.Profiles(context.Background()); err != nil || len(list) != 0 {
		t.Fatalf("profiles %+v, %v without lys-power", list, err)
	}
	failing := launcherProfiles{src: &fakePPSource{err: errors.New("bus down")}}
	if _, _, err := failing.Profiles(context.Background()); err == nil {
		t.Fatal("a failed read reads as no profiles")
	}
}

func TestTheLauncherSeesAChargePolicyOnlyWhileLysPowerManagesTheBattery(t *testing.T) {
	f := &fakeCharge{}
	c := launcherCharge{f}
	f.set(charge.State{Limit: charge.Limit85, Reason: charge.ReasonHolding}, true)
	if st, ok := c.Policy(); !ok || st.Limit != charge.Limit85 {
		t.Fatalf("policy %+v %v", st, ok)
	}
	f.set(charge.State{Reason: charge.ReasonUnmanaged}, true)
	if _, ok := c.Policy(); ok {
		t.Error("an unmanaged battery reads as a policy")
	}
	f.set(charge.State{Limit: charge.Limit80, Reason: charge.ReasonHolding}, false)
	if _, ok := c.Policy(); ok {
		t.Error("lys-power gone reads as a policy")
	}
	if err := c.SetLimit(context.Background(), charge.Limit95); err != nil || !slices.Equal(f.limits, []charge.Limit{charge.Limit95}) {
		t.Fatalf("limits %v: %v", f.limits, err)
	}
}

func TestTheLauncherBatteryHasTheDropdownsDetailsAndTheAppsUsingEnergy(t *testing.T) {
	dev := powersupply.Device{IsPresent: true, Percentage: 84, State: powersupply.StateDischarging, TimeToEmpty: 2*time.Hour + 5*time.Minute, Capacity: 91, ChargeCycles: 312}
	en := &fakeEnergy{}
	en.set(busyReport(energy.SourcePackage), true)
	ctx := newTestContext(t, config.Defaults())
	ctx.Battery, ctx.AppEnergy = newFakeBattery(dev), en
	ctx.Tasks = newTaskHub(&fakeToplevels{}, ctx.Invoke, nil)
	ctx.Tasks.geom = staticGeometry([]wmipc.Window{{ID: 7, AppID: "org.mozilla.firefox", PID: 40}})
	ctx.Tasks.apps.look = func([]string) map[string]taskApp {
		return map[string]taskApp{"org.mozilla.firefox": {found: true, name: "Firefox"}}
	}
	r := busyReport(energy.SourcePackage)
	want := []engine.PreviewFact{
		{Label: shelllocale.T("launcher-battery-charge"), Value: "84%"},
		{Label: shelllocale.T("launcher-battery-time"), Value: batteryTimeDisplay(dev)},
		{Label: healthCaption(312), Value: "91%"},
	}
	for _, a := range r.Significant(energy.SignificantApps) {
		name := a.Command
		if a.Cgroup == firefoxScope {
			name = "Firefox"
		}
		want = append(want, engine.PreviewFact{Label: name, Value: appEnergyUsage(r, a)})
	}
	b := powerDeps(ctx).Batteries
	var details search.BatteryDetails
	waittest.Until(t, func() bool {
		got, ok, err := b.Battery(context.Background())
		if err != nil || !ok {
			t.Fatalf("battery %v %v", ok, err)
		}
		details = got
		return slices.Equal(details.Facts, want)
	}, "the app with a window to be named for its app, read off the loop as the launcher reads it")
	if want := shelllocale.T("launcher-battery-summary", i18n.Str("percent", "84%"), i18n.Str("state", batteryStateLabel(dev))); details.Summary != want {
		t.Errorf("summary %q, want %q", details.Summary, want)
	}
}

func TestTheLauncherBatteryFailsWhenTheLoopNeverNamesTheApps(t *testing.T) {
	en := &fakeEnergy{}
	en.set(busyReport(energy.SourcePackage), true)
	dropped := func(func()) {}
	tasks := newTaskHub(&fakeToplevels{}, dropped, nil)
	tasks.geom = staticGeometry([]wmipc.Window{{ID: 7, AppID: "org.mozilla.firefox", PID: 40}})
	b := launcherBattery{src: newFakeBattery(powersupply.Device{IsPresent: true, Percentage: 84}), energy: en, tasks: tasks, invoke: dropped}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if details, ok, err := b.Battery(ctx); !errors.Is(err, context.Canceled) || ok {
		t.Fatalf("a loop that dropped the naming reads %+v %v %v, want the context's end", details, ok, err)
	}
}

func TestTheLauncherBatterySaysWhyNoAppIsNamed(t *testing.T) {
	src := newFakeBattery(powersupply.Device{IsPresent: true, Percentage: 50})
	en := &fakeEnergy{}
	b := launcherBattery{src: src, energy: en}
	en.set(energy.Report{}, true)
	details, _, _ := b.Battery(context.Background())
	if last := details.Facts[len(details.Facts)-1]; last.Value != shelllocale.T("dropdown-battery-energy-measuring") {
		t.Errorf("an unmeasured report reads %+v", last)
	}
	en.set(energy.Report{Covered: time.Minute}, true)
	details, _, _ = b.Battery(context.Background())
	if last := details.Facts[len(details.Facts)-1]; last.Value != shelllocale.T("dropdown-battery-energy-none") {
		t.Errorf("a quiet report reads %+v", last)
	}
	en.set(energy.Report{}, false)
	details, _, _ = b.Battery(context.Background())
	if len(details.Facts) != 1 {
		t.Errorf("facts %+v without lys-power's energy, want the charge alone (no time, no health known)", details.Facts)
	}
}

func TestNoBatteryIsNoLauncherBattery(t *testing.T) {
	b := launcherBattery{src: newFakeBattery(powersupply.Device{})}
	if _, ok, err := b.Battery(context.Background()); ok || err != nil {
		t.Fatalf("a machine without a battery reads %v, %v", ok, err)
	}
}

type fakeLastReport struct {
	r  sleep.Report
	ok bool
}

func (f fakeLastReport) Last() (sleep.Report, bool) { return f.r, f.ok }

func TestTheLauncherShowsTheLastSleepsReport(t *testing.T) {
	woke := time.Date(2026, 12, 14, 7, 12, 0, 0, time.UTC)
	r := sleep.Report{Slept: woke.Add(-8 * time.Hour), Woke: woke, Depth: sleep.Measured(1)}
	s := launcherSleeps{src: fakeLastReport{r: r, ok: true}, when: func(t time.Time) string { return t.Format("15:04") }}
	got, ok := s.LastSleep()
	want := search.SleepReport{Woke: shelllocale.T("launcher-sleep-woke", i18n.Str("time", "07:12")), Summary: sleepreport.Title(r), Text: sleepreport.Describe(r)}
	if !ok || got != want {
		t.Fatalf("report %+v, want %+v", got, want)
	}
	if _, ok := (launcherSleeps{src: fakeLastReport{}}).LastSleep(); ok {
		t.Error("a report before any sleep")
	}
}

func TestThePowerSourcesAreOnlyThoseTheShellRuns(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.PowerProfiles, ctx.Charge, ctx.Battery, ctx.SleepReports = nil, nil, nil, nil
	if d := powerDeps(ctx); d != (search.PowerDeps{}) {
		t.Errorf("deps %+v without any service, want none", d)
	}
	ctx.Charge = &fakeCharge{}
	ctx.Battery = newFakeBattery(powersupply.Device{})
	d := powerDeps(ctx)
	if d.Charge == nil || d.Batteries == nil || d.Profiles != nil || d.SleepReports != nil {
		t.Errorf("deps %+v, want the charge policy and the battery alone", d)
	}
}
