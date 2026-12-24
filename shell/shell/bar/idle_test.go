package bar

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/idle/idlepolicy"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/upower/upowertest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/idle"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type countingDim struct{ dims, undims atomic.Int32 }

func (c *countingDim) Dim(idlepolicy.DimPercent) (func() error, error) {
	c.dims.Add(1)
	return func() error { c.undims.Add(1); return nil }, nil
}
func (c *countingDim) KeyboardOff() (func() error, error) { return nil, nil }
func (c *countingDim) Lock() error                        { return nil }
func (c *countingDim) ScreenOff() (func() error, error)   { return nil, nil }
func (c *countingDim) Sleep(logind.PowerAction) error     { return nil }

func (c *countingDim) Look(context.Context) (idlepolicy.Presence, error) {
	return 0, errors.New("attention is off in the bar's idle tests")
}

const dimAfter = time.Second

type inhibitRig struct {
	state   *idleinhibit.State
	actions *countingDim
}

func startInhibitRig(t *testing.T) *inhibitRig {
	t.Helper()
	a := apptest.Run(t)
	state := idleinhibit.NewState(fakeclock.New(), inhibitduration.Duration{})
	holder := &idleHolder{state: state, inhibit: a.InhibitIdle}
	var anchor *widget.Box
	if err := apptest.On(a, func() error {
		anchor = widget.NewBox(widget.Row, 0, 0)
		anchor.SetSizeRequest(40, 30)
		layer, err := a.NewLayer(app.LayerConfig{Root: anchor, Anchor: app.AnchorTop | app.AnchorLeft | app.AnchorRight, Height: 30, Namespace: "idle-rig", Layer: app.LayerTop})
		if err != nil {
			return err
		}
		holder.add(layer)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	apptest.Until(t, a, "the bar is laid out", func() bool { return anchor.Bounds() != render.Rect{} })
	changes, stop := state.Changes()
	t.Cleanup(stop)
	go func() {
		for range changes {
			a.Invoke(holder.sync)
		}
	}()
	comp, err := idle.Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(comp.Close)
	rig := &inhibitRig{state: state, actions: &countingDim{}}
	svc := idle.New(comp, rig.actions)
	t.Cleanup(func() { _ = svc.Close() })
	share, err := idlepolicy.NewDimPercent(50)
	if err != nil {
		t.Fatal(err)
	}
	dim, err := idlepolicy.NewTimeout(dimAfter)
	if err != nil {
		t.Fatal(err)
	}
	p := idlepolicy.Policy{DimPercent: share}
	p.Timeouts[idlepolicy.Dim] = idlepolicy.Timeouts{AC: dim, Battery: dim}
	if err := svc.Configure(p, true, idlepolicy.AC); err != nil {
		t.Fatal(err)
	}
	return rig
}

func (r *inhibitRig) awaitDim(t *testing.T, what string) {
	t.Helper()
	waittest.Until(t, func() bool { return r.actions.dims.Load() > 0 }, what+": the dim stage")
}

func (r *inhibitRig) holds(t *testing.T, what string) {
	t.Helper()
	time.Sleep(dimAfter * 5 / 2)
	if n := r.actions.dims.Load(); n != 0 {
		t.Fatalf("%s: the dim stage ran %d times while held", what, n)
	}
}

func TestEveryInhibitorHoldsTheIdleStagesAndReleasingReArmsThem(t *testing.T) {
	for _, tc := range []struct {
		name string
		hold func(t *testing.T, s *idleinhibit.State) (release func())
	}{
		{"caffeine", func(_ *testing.T, s *idleinhibit.State) func() {
			s.Enable(inhibitduration.Duration{})
			return s.Disable
		}},
		{"portal", func(_ *testing.T, s *idleinhibit.State) func() {
			id := s.AddHold(idleinhibit.Hold{Owner: ":1.42", App: "org.example.Player", Reason: "Playing"})
			return func() { s.ReleaseHold(id) }
		}},
		{"screensaver", holdThroughScreenSaver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := startInhibitRig(t)
			release := tc.hold(t, rig.state)
			rig.holds(t, tc.name)
			release()
			rig.awaitDim(t, tc.name+" released")
		})
	}
}

func TestWithoutAnInhibitorTheStageRuns(t *testing.T) {
	rig := startInhibitRig(t)
	rig.awaitDim(t, "nothing held")
}

func holdThroughScreenSaver(t *testing.T, s *idleinhibit.State) func() {
	t.Helper()
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), idleinhibit.NewDaemon(s).Export)
	app := bus.Conn(t)
	var cookie uint32
	if err := app.Object(idleinhibit.ScreenSaverName, idleinhibit.ScreenSaverPath).Call(idleinhibit.ScreenSaverName+".Inhibit", 0, "chromium", "Playing video").Store(&cookie); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := app.Object(idleinhibit.ScreenSaverName, idleinhibit.ScreenSaverPath).Call(idleinhibit.ScreenSaverName+".UnInhibit", 0, cookie).Err; err != nil {
			t.Error(err)
		}
	}
}

type fixedWatcher struct{ idle []func() }

func (w *fixedWatcher) Watch(_ time.Duration, idle, _ func()) (func(), error) {
	w.idle = append(w.idle, idle)
	return func() {}, nil
}

func TestIdleTooltipNamesTheNextStageAndWhoHoldsIdle(t *testing.T) {
	state := idleinhibit.NewState(fakeclock.New(), inhibitduration.Duration{})
	if got := idleTooltip(nil, state.Status()); got != shelllocale.T("bar-idle-policy-off") {
		t.Errorf("no policy: %q", got)
	}
	w := &fixedWatcher{}
	svc := idle.New(w, &countingDim{})
	p := config.DefaultsIdle().Policy(config.DefaultsLogin().Lock)
	if err := svc.Configure(p, false, idlepolicy.AC); err != nil {
		t.Fatal(err)
	}
	if got := idleTooltip(svc, state.Status()); got != shelllocale.T("bar-idle-policy-off") {
		t.Errorf("disabled policy: %q", got)
	}
	if err := svc.Configure(p, true, idlepolicy.AC); err != nil {
		t.Fatal(err)
	}
	if got := idleTooltip(svc, state.Status()); got != shelllocale.T("bar-idle-next", i18n.Str("stage", "dim"), i18n.Str("after", "4m")) {
		t.Errorf("armed: %q", got)
	}
	w.idle[0]()
	if got := idleTooltip(svc, state.Status()); got != shelllocale.T("bar-idle-next", i18n.Str("stage", "lock"), i18n.Str("after", "5m")) {
		t.Errorf("dimmed: %q", got)
	}
	state.Enable(inhibitduration.Duration{})
	state.AddHold(idleinhibit.Hold{Owner: ":1.7", App: "chromium"})
	if got := idleTooltip(svc, state.Status()); got != shelllocale.T("bar-idle-held-by", i18n.Str("holders", "you, chromium")) {
		t.Errorf("held: %q", got)
	}
}

// A sleep waits for a lock only while the config says who confirms one: with
// lys-shell's locking off and no other locker named, it goes ahead with the
// clock standing still.
func TestASleepIsNotHeldForALockNobodyTakes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		external bool
		waits    int
	}{
		{"no locker", false, 0},
		{"an external locker that confirms", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const session logind.SessionID = "2"
			fake := logindtest.Start(t, logindtest.Config{Display: session})
			cfg := config.Defaults()
			cfg.Login.Lock.Enabled, cfg.Login.Lock.ExternalConfirms = false, tc.external
			clk := fakeclock.New()
			p := &idlePolicy{svc: idle.New(&fixedWatcher{}, &countingDim{}), login: idleLogin(fake.Bus.Conn(t)), clock: clk}
			p.configure(cfg.Idle, cfg.Login.Lock)
			t.Cleanup(p.stopSleepLocked)
			fake.PrepareForSleep(t, true)
			if tc.waits > 0 {
				waittest.Until(t, func() bool { return clk.Armed() == tc.waits }, "the sleep to be held for the locker")
				fake.SetLockedHint(t, session, true)
			}
			waittest.Until(t, func() bool { return slices.Contains(fake.Events.Load(), logindtest.EventInhibitorReleased) }, "the sleep to be let through")
			if n := clk.Armed(); n != 0 {
				t.Errorf("%d waits still armed once the sleep is let through", n)
			}
		})
	}
}

// TestTheIdleTimeoutsFollowUPowersPowerSource reads the source the idle
// policy arms from UPower on a private bus: on the machine's battery, on
// mains, and on neither when UPower is not there to say.
func TestTheIdleTimeoutsFollowUPowersPowerSource(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	battery := newOnBattery(bus.Conn(t))
	if got := readPowerSource(t.Context(), battery); got != idlepolicy.AC {
		t.Errorf("UPower reporting no battery arms the %v timeouts, want AC", got)
	}
	fake.SetOnBattery(t, true)
	if got := readPowerSource(t.Context(), battery); got != idlepolicy.Battery {
		t.Errorf("a machine on its battery arms the %v timeouts, want battery", got)
	}
	fake.SetOnBattery(t, false)
	if got := readPowerSource(t.Context(), battery); got != idlepolicy.AC {
		t.Errorf("a machine back on mains arms the %v timeouts, want AC", got)
	}
}

// TestAMachineWithoutUPowerKeepsTheACTimeouts is the other half: no
// UPower is an unknown power source, which is not a claim of a battery.
func TestAMachineWithoutUPowerKeepsTheACTimeouts(t *testing.T) {
	if got := readPowerSource(t.Context(), newOnBattery(dbustest.Start(t).Conn(t))); got != idlepolicy.AC {
		t.Errorf("a bus without UPower arms the %v timeouts, want AC", got)
	}
	if got := readPowerSource(t.Context(), newOnBattery(nil)); got != idlepolicy.AC {
		t.Errorf("no system bus at all arms the %v timeouts, want AC", got)
	}
}

// TestAPowerSourceChangeOnTheBusReReadsTheIdleTimeouts is the tick the
// idle policy follows: UPower's PropertiesChanged, not a poll.
func TestAPowerSourceChangeOnTheBusReReadsTheIdleTimeouts(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	battery := newOnBattery(bus.Conn(t))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ticks, stop, err := battery.subscribe(ctx)
	if err != nil {
		t.Fatalf("following UPower: %v", err)
	}
	defer func() { _ = stop() }()
	fake.SetOnBattery(t, true)
	waittest.For(t, ticks, "the power source change")
	if got := readPowerSource(ctx, battery); got != idlepolicy.Battery {
		t.Errorf("after the change the timeouts are %v, want battery", got)
	}
}
