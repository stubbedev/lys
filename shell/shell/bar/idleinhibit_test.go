package bar

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
	"github.com/stubbedev/lys/ui/app"
)

func inhibitMinutes(t *testing.T, minutes int64) inhibitduration.Duration {
	t.Helper()
	d, err := inhibitduration.OfMinutes(minutes)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestIdleInhibitLabel(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	const format = "{{ state }} {{ remaining }} {{ duration }}"
	off, on := shelllocale.T("bar-idle-inhibit-off"), shelllocale.T("bar-idle-inhibit-on")
	hour := inhibitMinutes(t, 60)
	for want, status := range map[string]idleinhibitipc.Status{
		off + " - 60":      {Duration: hour},
		off + " - ∞":       {},
		on + " 1:01:01 60": {Active: true, Ends: now.Add(3661 * time.Second), Duration: hour},
		on + " 1:35 60":    {Active: true, Ends: now.Add(94500 * time.Millisecond), Duration: hour},
		on + " ∞ 60":       {Active: true, Duration: hour},
		on + " 1:00 ∞":     {Active: true, Ends: now.Add(time.Minute)},
	} {
		if got := idleInhibitLabel(format, status, now); got != want {
			t.Errorf("%+v reads %q, want %q", status, got, want)
		}
	}
}

// countingFixture is an idle-inhibit module of format on a fake clock.
func countingFixture(t *testing.T, format string) (*idleInhibitModule, fakeWall) {
	t.Helper()
	cfg := config.Defaults()
	cfg.IdleInhibit.Format = format
	ctx := newTestContext(t, cfg)
	clock := fakeWallAt(time.Unix(1_800_000_000, 0))
	ctx.Clock = clock
	ctx.IdleInhibit = idleinhibit.NewState(clock, inhibitMinutes(t, 60))
	module, err := createOnHeadlessLoop(config.ModuleIdleInhibit, ctx)
	if err != nil {
		t.Fatal(err)
	}
	return module.(*idleInhibitModule), clock
}

func TestALabelOfTheTimeLeftCountsDownEachSecond(t *testing.T) {
	m, clock := countingFixture(t, "{{ remaining }}")
	shows := func(what, want string, armed int) {
		t.Helper()
		waitForText(t, m.ctx.loop, m.btn.Label(), want)
		if n := clock.Armed(); n != armed {
			t.Errorf("%s: %d timers armed, want %d", what, n, armed)
		}
	}
	shows("off", "-", 0)
	m.state.Enable(inhibitMinutes(t, 1))
	shows("a minute", "1:00", 2)
	clock.Advance(time.Second)
	shows("a second later", "0:59", 2)
	clock.Advance(500 * time.Millisecond)
	shows("half a second later", "0:59", 2)
	clock.Advance(500 * time.Millisecond)
	shows("the next second", "0:58", 2)
	m.state.Enable(inhibitduration.Duration{})
	shows("without an end", "∞", 0)
	m.state.Enable(inhibitMinutes(t, 1))
	shows("timed again", "1:00", 2)
	retireAndWait(t, m.ctx.loop, m.ctx.gen)
	if n := clock.Armed(); n != 1 {
		t.Errorf("%d timers armed after the module retired, want the state's end alone", n)
	}
	m.state.Disable()
}

func TestALabelWithoutTheTimeLeftWakesForTheEndAlone(t *testing.T) {
	m, clock := countingFixture(t, "{{ state }}")
	m.state.Enable(inhibitMinutes(t, 1))
	waitForText(t, m.ctx.loop, m.btn.Label(), shelllocale.T("bar-idle-inhibit-on"))
	if n := clock.Armed(); n != 1 {
		t.Errorf("%d timers armed, want the end alone", n)
	}
	clock.Advance(time.Minute)
	waitForText(t, m.ctx.loop, m.btn.Label(), shelllocale.T("bar-idle-inhibit-off"))
	if n := clock.Armed(); n != 0 {
		t.Errorf("%d timers armed once ended, want none", n)
	}
}

func TestLoadFileAppliesIdleInhibit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	good := "modules:\n  idle-inhibit:\n    format: \"[{{ state }}]\"\n    startup-duration: 30\n    icon-active: tb-eye-symbolic\n"
	if err := osWrite(path, good); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if c.IdleInhibit.Format != "[{{ state }}]" || c.IdleInhibit.StartupDuration.Duration().Minutes() != 30 {
		t.Errorf("config = %+v", c.IdleInhibit)
	}
	if got := c.IdleInhibit.Icons()[config.IdleInhibitActive].Name; got != "tb-eye-symbolic" {
		t.Errorf("icon-active = %q", got)
	}
	if got := c.IdleInhibit.Icons()[config.IdleInhibitInactive].Name; got != config.IdleInhibitAnimatedIcon {
		t.Errorf("icon-inactive default changed: %q", got)
	}

	if err := osWrite(path, "modules:\n  idle-inhibit:\n    format: \"\"\n"); err != nil {
		t.Fatal(err)
	}
	// The schema puts no constraint on the format string.
	if _, err := config.LoadFile(path); err != nil {
		t.Errorf("empty format: accepted by the schema, got %v", err)
	}
}

func TestIdleInhibitIconIsPutInTheInhibitorsState(t *testing.T) {
	cfg := config.DefaultsIdleInhibit()
	for active, want := range map[bool]config.IconChoice{
		true:  {Name: config.IdleInhibitAnimatedIcon, State: config.IdleInhibitActive},
		false: {Name: config.IdleInhibitAnimatedIcon, State: config.IdleInhibitInactive},
	} {
		if got := idleInhibitIcon(cfg, active); got != want {
			t.Errorf("active %v: icon %+v, want %+v", active, got, want)
		}
	}
	cfg.IconActive = "tb-eye-symbolic"
	if got := idleInhibitIcon(cfg, true); got != (config.IconChoice{Name: "tb-eye-symbolic", State: config.IdleInhibitActive}) {
		t.Errorf("a configured active icon shows as %+v", got)
	}
}

func TestIdleInhibitModuleFollowsState(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	state := idleinhibit.NewState(fakeclock.New(), inhibitMinutes(t, 60))
	ctx.IdleInhibit = state

	module, err := createOnHeadlessLoop(config.ModuleIdleInhibit, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	label := findLabel(module.Root())
	if label.Text() != shelllocale.T("bar-idle-inhibit-off") {
		t.Errorf("initial label = %q, want Off", label.Text())
	}
	m := module.(*idleInhibitModule)
	if got := onHeadlessLoop(m.ctx.loop, m.icon.Name); got != config.IdleInhibitAnimatedIcon {
		t.Errorf("icon = %q, want the animated eye", got)
	}

	// Enabling the shared state flips the label (the module's follower
	// goroutine consumes the change ticks; poll the label).
	state.Enable(inhibitduration.Duration{})
	waitForText(t, ctx.loop, label, shelllocale.T("bar-idle-inhibit-on"))
	state.Disable()
	waitForText(t, ctx.loop, label, shelllocale.T("bar-idle-inhibit-off"))

	// A module built without the shared state still works standalone.
	standalone, err := createOnHeadlessLoop(config.ModuleIdleInhibit, newTestContext(t, cfg))
	if err != nil {
		t.Fatalf("standalone Create: %v", err)
	}
	if _, ok := standalone.(*idleInhibitModule); !ok {
		t.Errorf("standalone = %T", standalone)
	}
	if label := findLabel(standalone.Root()); label.Text() != shelllocale.T("bar-idle-inhibit-off") {
		t.Errorf("standalone label = %q", label.Text())
	}
}

// A configured label-color reaches the label and icon through the
// button's variables only: neither pins an ink, on or off.
func TestIdleInhibitKeepsTheStylesheetInk(t *testing.T) {
	cfg := config.Defaults()
	red := config.TokenRed.Color()
	cfg.IdleInhibit.LabelColor = red
	ctx := newTestContext(t, cfg)
	state := idleinhibit.NewState(fakeclock.New(), inhibitMinutes(t, 60))
	ctx.IdleInhibit = state
	module, err := createOnHeadlessLoop(config.ModuleIdleInhibit, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	m := module.(*idleInhibitModule)
	for _, on := range []bool{false, true} {
		if on {
			state.Enable(inhibitduration.Duration{})
			waitForText(t, m.ctx.loop, m.btn.Label(), shelllocale.T("bar-idle-inhibit-on"))
		}
		if ink, tint := onHeadlessLoop(m.ctx.loop, func() render.Color { return m.btn.Label().Color() }), onHeadlessLoop(m.ctx.loop, func() render.Color { return m.icon.Tint() }); ink != 0 || tint != 0 {
			t.Errorf("active %v: label ink %#08x icon tint %#08x, want the stylesheet's", on, ink, tint)
		}
	}
	state.Disable()
}

// namedHost is a fakeHost with an identity, so two compare unequal.
type namedHost struct {
	fakeHost
	name string
}

// The bar holds one inhibitor while the state inhibits, from the user's
// toggle or an app's hold, moves it when its bar closes, and drops it
// when nothing asks any more.
func TestIdleHolderFollowsTheStateAcrossBars(t *testing.T) {
	state := idleinhibit.NewState(fakeclock.New(), inhibitduration.Duration{})
	var bound []app.Host
	live := 0
	h := &idleHolder{state: state, inhibit: func(host app.Host) (func(), error) {
		bound = append(bound, host)
		live++
		return func() { live-- }, nil
	}}
	first, second := &namedHost{name: "DP-1"}, &namedHost{name: "DP-2"}
	h.add(first)
	h.add(second)
	if live != 0 {
		t.Fatal("an inhibitor without anything asking for one")
	}
	id := state.AddHold(idleinhibit.Hold{Owner: ":1.9", App: "org.app"})
	h.sync()
	if live != 1 || bound[0] != first {
		t.Fatalf("an app's hold: %d live inhibitors on %v", live, bound)
	}
	h.sync()
	if live != 1 {
		t.Errorf("a repeated sync stacked inhibitors: %d", live)
	}
	h.remove(first)
	if live != 1 || bound[len(bound)-1] != second {
		t.Errorf("closing the holding bar: %d live, last bound %v", live, bound[len(bound)-1])
	}
	state.ReleaseHold(id)
	state.Enable(inhibitduration.Duration{})
	h.sync()
	if live != 1 {
		t.Errorf("the user's toggle: %d live", live)
	}
	state.Disable()
	h.sync()
	if live != 0 {
		t.Errorf("nothing asks: %d live inhibitors", live)
	}
	h.remove(second)
	state.Enable(inhibitduration.Duration{})
	h.sync()
	if live != 0 {
		t.Error("an inhibitor bound with no bar open")
	}
}
