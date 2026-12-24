package search

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// fakeProfiles is lys-power's power profile, counting its reads.
type fakeProfiles struct {
	mu     sync.Mutex
	list   []PowerProfile
	active string
	err    error
	reads  int
	set    []string
}

func (f *fakeProfiles) Profiles(context.Context) ([]PowerProfile, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return slices.Clone(f.list), f.active, f.err
}

func (f *fakeProfiles) SetProfile(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.set = append(f.set, name)
	return nil
}

func (f *fakeProfiles) leave() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list = nil
}

func (f *fakeProfiles) state() (int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads, slices.Clone(f.set)
}

var (
	saver       = PowerProfile{Name: "power-saver", Title: "Saver", Icon: symbolic.Leaf}
	balanced    = PowerProfile{Name: "balanced", Title: "Balanced", Icon: "ld-gauge-symbolic"}
	performance = PowerProfile{Name: "performance", Title: "Performance", Icon: symbolic.Zap}
)

func threeProfiles() *fakeProfiles {
	return &fakeProfiles{list: []PowerProfile{saver, balanced, performance}, active: "balanced"}
}

// fakePolicy is lys-power's charge policy.
type fakePolicy struct {
	mu      sync.Mutex
	state   charge.State
	managed bool
	full    int
	limits  []charge.Limit
}

func (f *fakePolicy) Policy() (charge.State, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, f.managed
}

func (f *fakePolicy) ChargeFull(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.full++
	return nil
}

func (f *fakePolicy) SetLimit(_ context.Context, l charge.Limit) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.limits = append(f.limits, l)
	return nil
}

func (f *fakePolicy) unmanage() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.managed = false
}

func holding() *fakePolicy {
	return &fakePolicy{state: charge.State{Limit: charge.Limit80, Reason: charge.ReasonHolding}, managed: true}
}

func profileTitle(p PowerProfile) string {
	return shelllocale.T("launcher-power-profile", i18n.Str("profile", p.Title))
}

func limitTitle(l charge.Limit) string {
	return shelllocale.T("launcher-power-charge-limit", i18n.Int("limit", int64(l.Percent())))
}

func TestTheProfilesAreRowsWithTheActiveOneMarked(t *testing.T) {
	f := threeProfiles()
	s := &sink{}
	p := NewPower(f, nil)
	e := start(t, s, nil, p)
	e.SetQuery("power profile", 1)
	untilHas(t, s, profileTitle(balanced), profileTitle(saver), profileTitle(performance))
	if got := rowTitled(t, s.last(), profileTitle(balanced)).Entry.Subtitle; got != shelllocale.T("launcher-power-current") {
		t.Errorf("the active profile reads %q, want it marked current", got)
	}
	if got := rowTitled(t, s.last(), profileTitle(saver)).Entry.Subtitle; got == shelllocale.T("launcher-power-current") {
		t.Error("an inactive profile is marked current")
	}
	actions := p.Actions(*rowTitled(t, s.last(), profileTitle(performance)).Entry)
	if len(actions) != 1 {
		t.Fatalf("actions %+v", actions)
	}
	if o := actions[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("switching: %#v", o)
	}
	if _, set := f.state(); !slices.Equal(set, []string{"performance"}) {
		t.Errorf("switched to %q, want performance", set)
	}
}

func TestTypingReadsLysPowerOnceAPanelAndNotPerKeystroke(t *testing.T) {
	f := threeProfiles()
	s := &sink{}
	e := start(t, s, nil, NewPower(f, nil))
	e.SetQuery("x", 1)
	until(t, s)
	e.SetQuery("xy", 2)
	until(t, s)
	e.SetQuery("xyz", 3)
	until(t, s)
	e.SetQuery("power", 4)
	untilHas(t, s, profileTitle(balanced), profileTitle(saver), profileTitle(performance))
	if reads, _ := f.state(); reads != 1 {
		t.Errorf("lys-power read %d times over four keystrokes, want once as the panel opened", reads)
	}
}

func TestWithoutLysPowerTheSourceOffersNothingAndSaysNothing(t *testing.T) {
	gone := &fakeProfiles{}
	s := &sink{}
	e := start(t, s, nil, NewPower(gone, &fakePolicy{}))
	e.SetQuery("power", 1)
	until(t, s)
	failing := &fakeProfiles{err: errors.New("bus down")}
	s2 := &sink{}
	e2 := start(t, s2, nil, NewPower(failing, nil))
	e2.SetQuery("power", 1)
	until(t, s2)
	for _, k := range []*sink{s, s2} {
		k.mu.Lock()
		if len(k.notices) != 0 {
			t.Errorf("notices %q, want none", k.notices)
		}
		k.mu.Unlock()
	}
}

func TestAProfileLysPowerNoLongerOffersSaysSo(t *testing.T) {
	f := threeProfiles()
	p := NewPower(f, nil)
	s := &sink{}
	e := start(t, s, nil, p)
	e.SetQuery("power", 1)
	untilHas(t, s, profileTitle(saver))
	row := *rowTitled(t, s.last(), profileTitle(saver)).Entry
	f.leave()
	o, ok := p.Actions(row)[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, errProfileGone) || o.Summary != shelllocale.T("launcher-power-profile-gone") {
		t.Fatalf("outcome %#v, want the profile gone said", o)
	}
	if _, set := f.state(); len(set) != 0 {
		t.Errorf("switched to %q with lys-power gone", set)
	}
}

func TestTheChargeRowsFollowThePolicy(t *testing.T) {
	policy := holding()
	p := NewPower(nil, policy)
	s := &sink{}
	e := start(t, s, nil, p)
	e.SetQuery("charge full once", 1)
	untilHas(t, s, shelllocale.T("launcher-power-charge-full"))
	full := *rowTitled(t, s.last(), shelllocale.T("launcher-power-charge-full")).Entry
	e.SetQuery("charge limit", 2)
	untilHas(t, s, limitTitle(charge.Limit80), limitTitle(charge.Limit90))
	if got := rowTitled(t, s.last(), limitTitle(charge.Limit80)).Entry.Subtitle; got != shelllocale.T("launcher-power-current") {
		t.Errorf("the held limit reads %q, want it marked current", got)
	}
	if o := p.Actions(full)[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("charge to full: %#v", o)
	}
	if o := p.Actions(*rowTitled(t, s.last(), limitTitle(charge.Limit90)).Entry)[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("limit: %#v", o)
	}
	if policy.full != 1 || !slices.Equal(policy.limits, []charge.Limit{charge.Limit90}) {
		t.Errorf("full %d, limits %v", policy.full, policy.limits)
	}
}

func TestChargeToFullIsNotOfferedWhileTheBatteryChargesToFull(t *testing.T) {
	policy := &fakePolicy{state: charge.State{Limit: charge.Limit80, Reason: charge.ReasonRequested}, managed: true}
	s := &sink{}
	e := start(t, s, nil, NewPower(nil, policy))
	e.SetQuery("charge", 1)
	untilHas(t, s, limitTitle(charge.Limit80))
	for _, title := range titles(s.last()) {
		if title == shelllocale.T("launcher-power-charge-full") {
			t.Fatal("Charge to Full Once offered while charging to full")
		}
	}
}

func TestAnUnmanagedBatteryHasNoChargeRows(t *testing.T) {
	s := &sink{}
	e := start(t, s, nil, NewPower(nil, &fakePolicy{state: charge.State{Reason: charge.ReasonUnmanaged}, managed: false}))
	e.SetQuery("charge", 1)
	until(t, s)
}

func TestAChargeRowOnceLysPowerLeftSaysSo(t *testing.T) {
	policy := holding()
	p := NewPower(nil, policy)
	s := &sink{}
	e := start(t, s, nil, p)
	e.SetQuery("charge limit", 1)
	untilHas(t, s, limitTitle(charge.Limit95))
	row := *rowTitled(t, s.last(), limitTitle(charge.Limit95)).Entry
	policy.unmanage()
	o, ok := p.Actions(row)[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, errChargeGone) || o.Summary != shelllocale.T("launcher-power-charge-gone") {
		t.Fatalf("outcome %#v, want the charge policy gone said", o)
	}
	if len(policy.limits) != 0 {
		t.Errorf("limits %v set with lys-power gone", policy.limits)
	}
}

// untilHas waits for a frame holding rows titled want, in any order.
func untilHas(t *testing.T, s *sink, want ...string) {
	t.Helper()
	waittest.Until(t, func() bool {
		shown := titles(s.last())
		for _, title := range want {
			if !slices.Contains(shown, title) {
				return false
			}
		}
		return true
	}, fmt.Sprintf("the rows %q", want))
}

// fakeBatteries is the machine's battery, counting its reads.
type fakeBatteries struct {
	mu      sync.Mutex
	details BatteryDetails
	present bool
	reads   int
}

func (f *fakeBatteries) Battery(context.Context) (BatteryDetails, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return f.details, f.present, nil
}

func (f *fakeBatteries) remove() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.present = false
}

type fakeSleeps struct {
	report SleepReport
	ok     bool
}

func (f fakeSleeps) LastSleep() (SleepReport, bool) { return f.report, f.ok }

var batteryFacts = []launcher.PreviewFact{{Label: "Charge", Value: "84%"}, {Label: "Health", Value: "91%"}, {Label: "firefox", Value: "4.2W, 47%"}}

func TestTheBatteryRowShowsItsDetailsAndCopiesThem(t *testing.T) {
	f := &fakeBatteries{details: BatteryDetails{Summary: "84% · On Battery", Facts: batteryFacts}, present: true}
	b := NewBattery(f, nil)
	s := &sink{}
	e := start(t, s, nil, b)
	e.SetQuery("bat", 1)
	until(t, s, "#"+SectionCommands.Title(), shelllocale.T("launcher-battery"))
	row := *rowTitled(t, s.last(), shelllocale.T("launcher-battery")).Entry
	if row.Subtitle != "84% · On Battery" || !slices.Equal(row.Preview.Facts, batteryFacts) {
		t.Fatalf("row %+v", row)
	}
	o := b.Actions(row)[0].Run(context.Background())
	want := shelllocale.T("launcher-battery") + ": 84% · On Battery\nCharge: 84%\nHealth: 91%\nfirefox: 4.2W, 47%"
	if o != (Copy{Text: want}) {
		t.Fatalf("copy: %#v, want %q", o, want)
	}
}

func TestABatteryTakenOutSaysSo(t *testing.T) {
	f := &fakeBatteries{details: BatteryDetails{Summary: "84%"}, present: true}
	b := NewBattery(f, nil)
	s := &sink{}
	e := start(t, s, nil, b)
	e.SetQuery("battery", 1)
	until(t, s, "#"+SectionCommands.Title(), shelllocale.T("launcher-battery"))
	row := *rowTitled(t, s.last(), shelllocale.T("launcher-battery")).Entry
	f.remove()
	o, ok := b.Actions(row)[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, errBatteryGone) || o.Summary != shelllocale.T("launcher-battery-gone") {
		t.Fatalf("outcome %#v, want the battery gone said", o)
	}
}

func TestNoBatteryAndNoReportOfferNothing(t *testing.T) {
	f := &fakeBatteries{}
	s := &sink{}
	e := start(t, s, nil, NewBattery(f, fakeSleeps{}))
	e.SetQuery("battery", 1)
	until(t, s)
	e.SetQuery("sleep report", 2)
	until(t, s)
}

func TestTheSleepReportShowsInThePaneAndCopies(t *testing.T) {
	r := SleepReport{Woke: "Woke at 07:12", Summary: "The last sleep", Text: "It slept 8.0 h."}
	b := NewBattery(nil, fakeSleeps{report: r, ok: true})
	s := &sink{}
	e := start(t, s, nil, b)
	e.SetQuery("sleep", 1)
	until(t, s, "#"+SectionCommands.Title(), shelllocale.T("launcher-sleep-report"))
	row := *rowTitled(t, s.last(), shelllocale.T("launcher-sleep-report")).Entry
	if row.Subtitle != r.Woke || row.Preview.Text != "The last sleep\n\nIt slept 8.0 h." {
		t.Fatalf("row %+v", row)
	}
	if o := b.Actions(row)[0].Run(context.Background()); o != (Copy{Text: row.Preview.Text}) {
		t.Fatalf("copy: %#v", o)
	}
}

func TestTheSourcesFollowTheConfigAndTheirServices(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchPower, config.SearchBattery}
	none := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now}, t.TempDir())
	if len(none.Providers) != 0 {
		t.Errorf("providers without lys-power or a battery: %+v", none.Providers)
	}
	d := Deps{Getenv: os.Getenv, Now: time.Now, Power: PowerDeps{Profiles: threeProfiles(), Batteries: &fakeBatteries{}}}
	both := NewRoot(cfg, config.DefaultsPower(), d, t.TempDir())
	if len(both.Providers) != 2 {
		t.Errorf("providers %+v, want the power and battery sources", both.Providers)
	}
	cfg.Providers = []config.LauncherSearchProvider{config.SearchApps}
	if off := NewRoot(cfg, config.DefaultsPower(), d, t.TempDir()); slices.ContainsFunc(off.Providers, func(p Provider) bool {
		_, power := p.(*Power)
		_, battery := p.(*Battery)
		return power || battery
	}) {
		t.Error("the sources run while the config leaves them out")
	}
}
