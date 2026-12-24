package bar

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/clockwatch"
	"github.com/stubbedev/lys/shell/internal/polltest"
	"github.com/stubbedev/lys/shell/service/nightlight"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
	"github.com/stubbedev/lys/ui/widget"
)

// fakeSunset is a scripted sunsetEnv: a fake filter, a settable clock,
// and a temp state dir.
type fakeSunset struct {
	running bool
	applied nightlight.Setting
	starts  int
	stops   int
	refused error
	closed  bool
	changed func()
	clock   time.Time
	timers  []func()
}

func (f *fakeSunset) Apply(s nightlight.Setting) error {
	f.running, f.applied = true, s
	f.starts++
	return nil
}

func (f *fakeSunset) Clear() error {
	f.running, f.refused = false, nil
	f.stops++
	return nil
}

func (f *fakeSunset) Refused() error { return f.refused }

func (f *fakeSunset) Settle(context.Context) error { return f.refused }

func (f *fakeSunset) Protocol() string { return "fake_colour_v1" }

const fakeEaseStep = 250 * time.Millisecond

func (f *fakeSunset) EaseStep() time.Duration { return fakeEaseStep }

func (f *fakeSunset) Close() { f.closed, f.running = true, false }

func (f *fakeSunset) env(t *testing.T) sunsetEnv {
	return sunsetEnv{
		open: func(changed func()) (colourFilter, error) {
			f.changed = changed
			return f, nil
		},
		now: func() time.Time { return f.clock },
		after: func(_ time.Duration, fn func()) func() bool {
			f.timers = append(f.timers, fn)
			return func() bool { return true }
		},
		stateDir: t.TempDir(),
		locate: func() (geo.Coordinates, error) {
			return geo.Coordinates{}, errors.New("no time zone in this test")
		},
		clockJumps: func(ctx context.Context, _ func()) error {
			<-ctx.Done()
			return nil
		},
	}
}

// clockWatch is a scripted clockJumps: it hands the test the callback
// the module gave it, and says when the module's context ended it.
type clockWatch struct {
	onJump chan func()
	ended  chan struct{}
}

func (f *fakeSunset) watchedEnv(t *testing.T) (sunsetEnv, *clockWatch) {
	t.Helper()
	w := &clockWatch{onJump: make(chan func(), 1), ended: make(chan struct{})}
	env := f.env(t)
	env.clockJumps = func(ctx context.Context, onJump func()) error {
		w.onJump <- onJump
		<-ctx.Done()
		close(w.ended)
		return nil
	}
	return env, w
}

func (w *clockWatch) jump(t *testing.T) func() {
	t.Helper()
	return waittest.For(t, w.onJump, "the module to watch the clock")
}

func newNightlightWith(ctx ModuleContext, env sunsetEnv) *nightlightModule {
	return newNightlightModule(ctx, newNightlightService(ctx, env, &serialWorker{}))
}

func newTestNightlight(t *testing.T, cfg *config.Config, env sunsetEnv) *nightlightModule {
	t.Helper()
	ctx := newTestContext(t, cfg)
	return onHeadlessLoop(ctx.loop, func() *nightlightModule { return newNightlightWith(ctx, env) })
}

// Copenhagen, where 2024-06-21 01:00 UTC is night and 12:00 day.
func sunsetConfig(auto bool) *config.Config {
	cfg := config.Defaults()
	cfg.Nightlight.AutoSchedule = auto
	cfg.Nightlight.Location = config.PinPlace(geo.NewPlace("Copenhagen", mustCoordinates(55.6, 12.5)))
	return cfg
}

func mustCoordinates(latitude, longitude float64) geo.Coordinates {
	at, err := geo.NewCoordinates(latitude, longitude)
	if err != nil {
		panic(err)
	}
	return at
}

// unpinnedConfig has the schedule on with no coordinates, as a new
// config does.
func unpinnedConfig() *config.Config {
	cfg := config.Defaults()
	cfg.Nightlight.AutoSchedule = true
	return cfg
}

func mustLocation(t *testing.T, latitude, longitude float64) geo.Coordinates {
	t.Helper()
	loc, err := geo.NewCoordinates(latitude, longitude)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// duskEase is when Copenhagen's dusk transition starts on sunsetDay's
// date, per cfg, and how long it runs.
func duskEase(t *testing.T, cfg *config.Config) (time.Time, time.Duration) {
	t.Helper()
	transition := cfg.Nightlight.TransitionDuration.Transition()
	start, ok := nightlight.NextEase(sunsetDay, nightlight.SunAt(mustLocation(t, 55.6, 12.5)), transition)
	if !ok {
		t.Fatal("no dusk in reach")
	}
	return start, transition.Duration()
}

// dawnEase is when the dawn transition after that dusk starts.
func dawnEase(t *testing.T, cfg *config.Config) time.Time {
	t.Helper()
	start, length := duskEase(t, cfg)
	next, ok := nightlight.NextEase(start.Add(length), nightlight.SunAt(mustLocation(t, 55.6, 12.5)), cfg.Nightlight.TransitionDuration.Transition())
	if !ok {
		t.Fatal("no dawn in reach")
	}
	return next
}

var (
	sunsetNight = time.Date(2024, 6, 21, 1, 0, 0, 0, time.UTC)
	sunsetDay   = time.Date(2024, 6, 21, 12, 0, 0, 0, time.UTC)
)

func TestNightlightToggleFlipsTheFilterAndIcon(t *testing.T) {
	cfg := sunsetConfig(false)
	fake := &fakeSunset{clock: sunsetDay}
	m := newTestNightlight(t, cfg, fake.env(t))
	if m.svc.enabled || m.icon.Name() != cfg.Nightlight.IconOff || m.btn.Label().Text() != "Off" {
		t.Fatalf("resting = enabled %v icon %q label %q", m.svc.enabled, m.icon.Name(), m.btn.Label().Text())
	}
	m.RunAction(config.ParseClickAction(":toggle"))
	if !fake.running || !m.svc.enabled || m.icon.Name() != symbolic.Moon || m.btn.Label().Text() != "On" {
		t.Fatalf("after toggle = running %v enabled %v icon %q", fake.running, m.svc.enabled, m.icon.Name())
	}
	m.RunAction(config.ParseClickAction(":toggle"))
	if fake.running || m.svc.enabled {
		t.Fatal("the second toggle did not stop the filter")
	}
	// Other actions do not toggle.
	m.RunAction(config.ParseClickAction("dropdown:nightlight"))
	if fake.starts != 1 {
		t.Errorf("starts = %d, want only the one toggle", fake.starts)
	}
	// Without the schedule, evaluating drives nothing.
	m.svc.evaluate()
	if fake.running {
		t.Error("evaluate drove the filter with auto-schedule off")
	}
}

// busNightlight is a night light on Nightlight1, and its client.
func busNightlight(t *testing.T, cfg *config.Config, env sunsetEnv) (*nightlightModule, *nightlightipc.Client) {
	t.Helper()
	bus := dbustest.Start(t)
	ctx := newTestContext(t, cfg)
	var m *nightlightModule
	ctx.NightlightBus = nightlightipc.NewDaemon(nightlightControl{loop: ctx.loop, current: func() *nightlightService { return m.svc }})
	m = onHeadlessLoop(ctx.loop, func() *nightlightModule { return newNightlightWith(ctx, env) })
	shellbustest.Serve(t, bus.Conn(t), ctx.NightlightBus.Export)
	return m, nightlightipc.NewClient(bus.Conn(t))
}

func requireNightlight(t *testing.T, client *nightlightipc.Client, when string, want nightlightipc.Status) {
	t.Helper()
	if got, err := client.Status(t.Context()); err != nil || got != want {
		t.Errorf("%s, the bus says %+v, %v; want %+v", when, got, err, want)
	}
}

func TestTheNightlightBusSwitchesTheFilterAndSaysWhatItShows(t *testing.T) {
	cfg := sunsetConfig(false)
	fake := &fakeSunset{clock: sunsetDay}
	m, client := busNightlight(t, cfg, fake.env(t))
	filter := func() fakeSunset { return onHeadlessLoop(m.ctx.loop, func() fakeSunset { return *fake }) }
	on := nightlightipc.Status{Enabled: true, Temperature: cfg.Nightlight.Temperature}
	requireNightlight(t, client, "resting", nightlightipc.Status{})
	m.ctx.loop.Invoke(func() { m.RunAction(config.ParseClickAction(":toggle")) })
	requireNightlight(t, client, "toggled on", on)
	if err := client.SetEnabled(t.Context(), false); err != nil || filter().running {
		t.Errorf("switching off: %v, the filter runs %v", err, filter().running)
	}
	requireNightlight(t, client, "switched off", nightlightipc.Status{})
	if err := client.Preview(t.Context(), 2000); err != nil || filter().applied.Temp() != 2000 {
		t.Errorf("a preview: %v, the filter shows %dK", err, filter().applied.Temp())
	}
	requireNightlight(t, client, "previewing", nightlightipc.Status{})
	if err := client.SetEnabled(t.Context(), true); err != nil || filter().applied.Temp() != on.Temperature {
		t.Errorf("switching on: %v, the filter shows %dK", err, filter().applied.Temp())
	}
	requireNightlight(t, client, "switched on", on)
}

func TestTheNightlightBusSaysWhyTheDisplayTakesNoTint(t *testing.T) {
	logtest.Capture(t)
	fake := &fakeSunset{clock: sunsetDay, refused: &nightlight.RefusedError{Protocol: "fake_colour_v1"}}
	_, client := busNightlight(t, sunsetConfig(false), fake.env(t))
	if err := client.SetEnabled(t.Context(), true); !errors.Is(err, dbusx.ErrRefused) {
		t.Errorf("another program has the colours: %v, want ErrRefused", err)
	}
	if err := client.Preview(t.Context(), 2000); !errors.Is(err, dbusx.ErrRefused) {
		t.Errorf("previewing over another program: %v, want ErrRefused", err)
	}
	requireNightlight(t, client, "refused", nightlightipc.Status{})
	if err := client.SetEnabled(t.Context(), false); err != nil {
		t.Errorf("switching off what is refused: %v", err)
	}

	env := fake.env(t)
	env.open = func(func()) (colourFilter, error) { return nil, nightlight.ErrUnsupported }
	_, client = busNightlight(t, sunsetConfig(false), env)
	for what, err := range map[string]error{
		"switching on":  client.SetEnabled(t.Context(), true),
		"switching off": client.SetEnabled(t.Context(), false),
		"previewing":    client.Preview(t.Context(), 2000),
	} {
		if !errors.Is(err, dbusx.ErrUnavailable) {
			t.Errorf("%s without a colour protocol: %v, want ErrUnavailable", what, err)
		}
	}
	requireNightlight(t, client, "without a colour protocol", nightlightipc.Status{})
}

// unsettledSunset is a display whose compositor never says it is done.
type unsettledSunset struct {
	*fakeSunset
	waiting chan struct{}
}

func (u unsettledSunset) Settle(ctx context.Context) error {
	close(u.waiting)
	<-ctx.Done()
	return ctx.Err()
}

func TestACallWaitingForTheDisplayEndsWithTheShell(t *testing.T) {
	filter := unsettledSunset{&fakeSunset{clock: sunsetDay}, make(chan struct{})}
	env := filter.env(t)
	env.open = func(func()) (colourFilter, error) { return filter, nil }
	m, client := busNightlight(t, sunsetConfig(false), env)
	answered := make(chan error, 1)
	go func() { answered <- client.SetEnabled(t.Context(), true) }()
	waittest.For(t, filter.waiting, "the call to wait for the display")
	m.ctx.gen.retire()
	if err := waittest.For(t, answered, "the call to end"); !errors.Is(err, dbusx.ErrCancelled) {
		t.Errorf("a shell that quit answered %v, want ErrCancelled", err)
	}
}

func TestAnEaseIsAnnouncedAWholeKelvinAtATime(t *testing.T) {
	cfg := sunsetConfig(true)
	dusk, length := duskEase(t, cfg)
	fake := &fakeSunset{clock: dusk.Add(length / 2)}
	m, client := busNightlight(t, cfg, fake.env(t))
	m.svc.evaluate()
	seen := dbusxtest.Following(t, client.Follow)
	mid := waittest.For(t, seen, "the ease's temperature")
	if !mid.Enabled || mid.Temperature <= cfg.Nightlight.Temperature || mid.Temperature >= nightlight.NeutralTemp {
		t.Fatalf("halfway through dusk the bus says %+v", mid)
	}
	steps := fake.starts
	fake.clock = fake.clock.Add(time.Millisecond)
	m.svc.evaluate()
	if fake.starts == steps {
		t.Fatal("a millisecond of the ease did not step the filter")
	}
	fake.clock = dusk.Add(length)
	m.svc.evaluate()
	if got, want := waittest.For(t, seen, "the ease's end"), (nightlightipc.Status{Enabled: true, Temperature: cfg.Nightlight.Temperature}); got != want {
		t.Errorf("after a step below a kelvin the bus announced %+v, want only the end, %+v", got, want)
	}
}

func TestNightlightScheduleFollowsTheSun(t *testing.T) {
	fake := &fakeSunset{clock: sunsetNight}
	m := newTestNightlight(t, sunsetConfig(true), fake.env(t))
	m.svc.evaluate()
	if !fake.running {
		t.Fatal("night: the schedule did not enable the filter")
	}
	fake.clock = sunsetDay
	m.svc.evaluate()
	if fake.running {
		t.Fatal("day: the schedule did not disable the filter")
	}
}

func TestNightlightManualOverrideHoldsUntilTheBoundary(t *testing.T) {
	fake := &fakeSunset{clock: sunsetNight}
	env := fake.env(t)
	m := newTestNightlight(t, sunsetConfig(true), env)
	m.svc.evaluate() // night: on
	m.svc.toggle()   // the user turns it off at night
	if fake.running {
		t.Fatal("toggle did not stop the filter")
	}
	m.svc.evaluate()
	if fake.running {
		t.Fatal("the schedule overrode the manual toggle within the same phase")
	}
	if rec, ok := nightlight.LoadOverride(env.stateDir, fake.clock); !ok || rec.Enabled || rec.Phase != nightlight.PhaseNight {
		t.Errorf("record = %+v, %v; want night/off", rec, ok)
	}
	// Crossing into day hands control back and drops the record.
	fake.clock = sunsetDay
	m.svc.evaluate()
	if m.svc.manualOverride {
		t.Error("the override survived the phase change")
	}
	if _, ok := nightlight.LoadOverride(env.stateDir, fake.clock); ok {
		t.Error("the record survived the phase change")
	}
	// The next night the schedule drives again.
	fake.clock = sunsetNight.Add(24 * time.Hour)
	m.svc.evaluate()
	if !fake.running {
		t.Error("the schedule did not resume after the boundary")
	}
}

func TestNightlightRestartReplaysTheToggle(t *testing.T) {
	fake := &fakeSunset{clock: sunsetDay}
	env := fake.env(t)
	cfg := sunsetConfig(true)
	if err := nightlight.SaveOverride(env.stateDir, nightlight.Override{Phase: nightlight.PhaseDay, Enabled: true}, sunsetDay.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	m := newTestNightlight(t, cfg, env)
	if !fake.running || !m.svc.enabled {
		t.Fatal("a remembered manual enable was not replayed")
	}
	// Day would turn it off, but the replayed override holds.
	m.svc.evaluate()
	if !fake.running {
		t.Error("the schedule dropped the replayed override in the same phase")
	}
	// A remembered disable starts nothing.
	fake2 := &fakeSunset{clock: sunsetDay}
	env2 := fake2.env(t)
	if err := nightlight.SaveOverride(env2.stateDir, nightlight.Override{Enabled: false}, sunsetDay); err != nil {
		t.Fatal(err)
	}
	newTestNightlight(t, cfg, env2)
	if fake2.starts != 0 {
		t.Error("a remembered disable started the filter")
	}
}

// A phase change whose record cannot be deleted still hands control back
// to the schedule, and says the toggle can come back; one that deletes it
// logs no failure.
func TestNightlightLogsAFailedClear(t *testing.T) {
	logged := logtest.Capture(t)
	fake := &fakeSunset{clock: sunsetNight}
	env := fake.env(t)
	m := newTestNightlight(t, sunsetConfig(true), env)
	m.svc.evaluate()
	m.svc.toggle()
	fake.clock = sunsetDay
	m.svc.evaluate()
	if m.svc.manualOverride {
		t.Error("the override survived the phase change")
	}
	if strings.Contains(logged.String(), "can replay") {
		t.Errorf("a clear that worked logged %q", logged.String())
	}

	record := filepath.Join(env.stateDir, "nightlight-override")
	if err := os.MkdirAll(filepath.Join(record, "occupied"), 0o700); err != nil {
		t.Fatal(err)
	}
	m.svc.toggle()
	fake.clock = sunsetNight.Add(24 * time.Hour)
	m.svc.evaluate()
	if m.svc.manualOverride {
		t.Error("a failed clear kept the override")
	}
	if got := logged.String(); !strings.Contains(got, "can replay") || !strings.Contains(got, record) {
		t.Errorf("log = %q, want the failed clear naming %s", got, record)
	}
}

// The live environment keeps its records in the state dir the variables
// name, and fails rather than fall to a relative path when they name none.
func TestNightlightLiveEnvNeedsAStateDir(t *testing.T) {
	vars := func(values map[string]string) xdg.Env {
		return func(name string) string { return values[name] }
	}
	env, err := liveSunsetEnv(vars(map[string]string{xdg.StateHomeEnv: "/state"}), testWall(t))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/state", identity.Name); env.stateDir != want {
		t.Errorf("stateDir = %q, want %q", env.stateDir, want)
	}
	for _, values := range []map[string]string{nil, {"HOME": "relative"}, {xdg.StateHomeEnv: "relative"}} {
		if _, err := liveSunsetEnv(vars(values), testWall(t)); err == nil || !strings.Contains(err.Error(), "no state directory") {
			t.Errorf("%v: err = %v, want no state directory", values, err)
		}
	}
}

// A toggle whose record cannot be saved still toggles, and says so.
func TestNightlightToggleLogsAFailedSave(t *testing.T) {
	logged := logtest.Capture(t)
	fake := &fakeSunset{clock: sunsetDay}
	env := fake.env(t)
	blocker := filepath.Join(env.stateDir, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	env.stateDir = filepath.Join(blocker, "state")
	m := newTestNightlight(t, sunsetConfig(false), env)
	m.svc.toggle()
	if !fake.running {
		t.Error("a failed save stopped the toggle")
	}
	if got := logged.String(); !strings.Contains(got, "will not survive a restart") || !strings.Contains(got, env.stateDir) {
		t.Errorf("log = %q, want the failed save naming %s", got, env.stateDir)
	}
}

// A toggle that saves logs no failure.
func TestNightlightToggleSavesQuietly(t *testing.T) {
	logged := logtest.Capture(t)
	fake := &fakeSunset{clock: sunsetDay}
	env := fake.env(t)
	m := newTestNightlight(t, sunsetConfig(false), env)
	m.svc.toggle()
	if strings.Contains(logged.String(), "will not survive") {
		t.Errorf("log = %q", logged.String())
	}
	if rec, ok := nightlight.LoadOverride(env.stateDir, sunsetDay); !ok || !rec.Enabled {
		t.Errorf("record = %+v, %v", rec, ok)
	}
}

// With no coordinates configured, the time zone's place drives the
// schedule: at 12:00 UTC it is night in Sydney, and a move moves the
// schedule.
func TestNightlightFollowsTheTimeZoneWithoutCoordinates(t *testing.T) {
	fake := &fakeSunset{clock: sunsetDay}
	m := newTestNightlight(t, unpinnedConfig(), fake.env(t))
	m.svc.setLocation(mustLocation(t, -33.87, 151.21))
	if !fake.running {
		t.Error("the resolved location did not drive the schedule")
	}
	m.svc.setLocation(mustLocation(t, 55.6, 12.5))
	if fake.running {
		t.Error("travelling to where it is day left the filter on")
	}
}

// Explicit coordinates are the user's choice: they win, and the time
// zone is never asked, while it is asked without them.
func TestNightlightPinnedCoordinatesBeatTheTimeZone(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cfg     *config.Config
		lookups bool
		running bool
	}{
		{"pinned to Copenhagen, the time zone in Sydney", sunsetConfig(true), false, false},
		{"unpinned, the time zone in Sydney", unpinnedConfig(), true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeSunset{clock: sunsetDay}
			env := fake.env(t)
			var asked atomic.Int32
			located := make(chan struct{}, 8)
			sydney := mustLocation(t, -33.87, 151.21)
			env.locate = func() (geo.Coordinates, error) {
				asked.Add(1)
				located <- struct{}{}
				return sydney, nil
			}
			m := newTestNightlight(t, tc.cfg, env)
			m.svc.run()
			t.Cleanup(m.svc.stop)
			if tc.lookups {
				<-located
			} else {
				time.Sleep(quietWindow)
			}
			waitHeadless(t, m.ctx.loop, "the filter running when it should", func() bool { return !tc.running || fake.running })
			release := holdLoop(t, m.ctx.loop)
			defer release()
			if got := asked.Load() > 0; got != tc.lookups {
				t.Errorf("asked the time zone = %v, want %v", got, tc.lookups)
			}
			if fake.running != tc.running {
				t.Errorf("running = %v, want %v", fake.running, tc.running)
			}
		})
	}
}

// No location is a defined state: at 01:00 UTC it is night at 0, 0, and
// the schedule must not act on it.
func TestNightlightWithoutALocationDoesNotFollowASun(t *testing.T) {
	logs := logtest.Capture(t)
	fake := &fakeSunset{clock: sunsetNight}
	m := newTestNightlight(t, unpinnedConfig(), fake.env(t))
	chrome := widget.NewBox(widget.Row, 0, 0)
	m.setChrome(chrome)
	m.svc.evaluate()
	if fake.starts != 0 || m.svc.enabled {
		t.Fatal("the schedule drove the filter with no location")
	}
	if m.btn.Detail() != "" {
		t.Errorf("tooltip %q while the first lookup is out", m.btn.Detail())
	}
	failure := errors.New("nightlight: the time zone UTC: the tz database places it nowhere: pin a place in modules.nightlight.location")
	m.svc.lookupFailed(failure)
	if tip := m.btn.Detail(); tip != shelllocale.T("bar-nightlight-no-location") || strings.Contains(tip, failure.Error()) {
		t.Errorf("tooltip = %q, want the summary without the error", tip)
	}
	if !widget.HasClass(chrome, "nightlight-no-location") || widget.HasClass(chrome, "nightlight-refused") {
		t.Error("the module does not show the no-location state")
	}
	if !strings.Contains(logs.String(), failure.Error()) {
		t.Errorf("log = %q, want the failed lookup", logs.String())
	}
	m.svc.evaluate()
	if fake.starts != 0 {
		t.Error("a failed lookup started the filter")
	}
	// A fix ends the state and the schedule starts.
	m.svc.setLocation(mustLocation(t, 55.6, 12.5))
	if !fake.running {
		t.Error("the first fix did not start the schedule")
	}
	if m.btn.Detail() != "" || widget.HasClass(chrome, "nightlight-no-location") {
		t.Error("the fix did not clear the no-location state")
	}
}

// With the schedule off, a failed lookup has nothing to say.
func TestNightlightHidesTheNoLocationStateWithTheScheduleOff(t *testing.T) {
	cfg := config.Defaults()
	fake := &fakeSunset{clock: sunsetNight}
	m := newTestNightlight(t, cfg, fake.env(t))
	chrome := widget.NewBox(widget.Row, 0, 0)
	m.setChrome(chrome)
	m.svc.lookupFailed(errors.New("tz: down"))
	if m.btn.Detail() != "" || widget.HasClass(chrome, "nightlight-no-location") {
		t.Error("the no-location state shows with the schedule off")
	}
}

func TestNightlightLogsARepeatingLookupFailureOnce(t *testing.T) {
	logs := logtest.Capture(t)
	fake := &fakeSunset{clock: sunsetDay}
	m := newTestNightlight(t, unpinnedConfig(), fake.env(t))
	for range 3 {
		m.svc.lookupFailed(errors.New("tz: down"))
	}
	if got := strings.Count(logs.String(), "tz: down"); got != 1 {
		t.Errorf("logged %d times, want once: %q", got, logs.String())
	}
	m.svc.lookupFailed(errors.New("tz: torn"))
	if !strings.Contains(logs.String(), "tz: torn") {
		t.Error("a different failure was not logged")
	}
	// Recovering and failing again is news.
	m.svc.setLocation(mustLocation(t, 55.6, 12.5))
	logs.Reset()
	m.svc.lookupFailed(errors.New("tz: torn"))
	if !strings.Contains(logs.String(), "tz: torn") {
		t.Error("a failure after a recovery was not logged")
	}
}

// A failed lookup keeps the location the schedule already has.
func TestNightlightKeepsItsLocationThroughAFailedLookup(t *testing.T) {
	fake := &fakeSunset{clock: sunsetNight}
	m := newTestNightlight(t, unpinnedConfig(), fake.env(t))
	chrome := widget.NewBox(widget.Row, 0, 0)
	m.setChrome(chrome)
	m.svc.setLocation(mustLocation(t, 55.6, 12.5))
	m.svc.lookupFailed(errors.New("tz: down"))
	if widget.HasClass(chrome, "nightlight-no-location") {
		t.Error("a failed refresh hid the location the schedule follows")
	}
	fake.clock = sunsetDay
	m.svc.evaluate()
	if fake.running {
		t.Error("the schedule stopped following the location it had")
	}
}

func TestNightlightEasesIntoAndOutOfNight(t *testing.T) {
	cfg := sunsetConfig(true)
	cfg.Nightlight.Temperature, cfg.Nightlight.Gamma = 3000, 80
	start, length := duskEase(t, cfg)
	fake := &fakeSunset{clock: start.Add(-time.Second)}
	m := newTestNightlight(t, cfg, fake.env(t))
	m.svc.evaluate()
	if fake.running {
		t.Fatal("the filter is on before the ease")
	}
	fake.clock = start
	m.svc.evaluate()
	if fake.running || !m.svc.stepping {
		t.Fatalf("the first moment shows %v, stepping %v; want no filter yet, stepping", fake.running, m.svc.stepping)
	}
	lastTemp := uint32(nightlightipc.MaxTemp)
	for at := time.Minute; at < length; at += time.Minute {
		fake.clock = start.Add(at)
		m.svc.evaluate()
		if !fake.running || !m.svc.stepping {
			t.Fatalf("at %v: running %v stepping %v", at, fake.running, m.svc.stepping)
		}
		if fake.applied.Temp() >= lastTemp || fake.applied.Temp() <= 3000 {
			t.Fatalf("at %v: temp %d after %d", at, fake.applied.Temp(), lastTemp)
		}
		lastTemp = fake.applied.Temp()
	}
	if fake.stops != 0 {
		t.Errorf("the ease cleared the filter %d times", fake.stops)
	}
	fake.clock = start.Add(length)
	m.svc.evaluate()
	if fake.applied.Temp() != 3000 || fake.applied.Gamma() != 80 || m.svc.stepping {
		t.Errorf("the end shows %dK %d%%, stepping %v", fake.applied.Temp(), fake.applied.Gamma(), m.svc.stepping)
	}
	starts := fake.starts
	m.svc.evaluate()
	if fake.starts != starts {
		t.Error("a settled night re-applied the same strength")
	}

	dawn := dawnEase(t, cfg)
	fake.clock = dawn
	m.svc.evaluate()
	if fake.applied.Temp() != 3000 || !fake.running {
		t.Errorf("the dawn ease starts at %dK, running %v; want the full strength", fake.applied.Temp(), fake.running)
	}
	fake.clock = dawn.Add(length / 2)
	m.svc.evaluate()
	if !fake.running || fake.applied.Temp() <= 3000 {
		t.Errorf("mid dawn shows %dK, running %v", fake.applied.Temp(), fake.running)
	}
	fake.clock = dawn.Add(length)
	m.svc.evaluate()
	if fake.running {
		t.Error("the filter is on after the dawn ease")
	}
}

// A restart mid-transition lands on that moment's value, with one apply
// and never the full strength on the way.
func TestNightlightRestartMidEaseLandsOnTheMoment(t *testing.T) {
	cfg := sunsetConfig(true)
	cfg.Nightlight.Temperature = 3000
	start, length := duskEase(t, cfg)
	now := start.Add(length / 3)
	fake := &fakeSunset{clock: now}
	m := newTestNightlight(t, cfg, fake.env(t))
	m.svc.evaluate()
	night, err := nightlight.NewSetting(3000, 100)
	if err != nil {
		t.Fatal(err)
	}
	want := nightlight.TargetAt(now, nightlight.SunAt(mustLocation(t, 55.6, 12.5)), cfg.Nightlight.TransitionDuration.Transition(), night)
	if fake.starts != 1 || fake.applied != want.Setting {
		t.Errorf("%d applies landing on %+v, want one on %+v", fake.starts, fake.applied, want.Setting)
	}
	if fake.applied.Temp() == 3000 {
		t.Error("the restart flashed to the full strength")
	}
}

// A toggle during an ease applies at once and the next ticks leave it
// alone, past the solar event in the ease's middle, until the next ease.
func TestNightlightToggleCancelsARunningEase(t *testing.T) {
	cfg := sunsetConfig(true)
	cfg.Nightlight.Temperature = 3000
	start, length := duskEase(t, cfg)
	fake := &fakeSunset{clock: start.Add(length / 4)}
	env := fake.env(t)
	m := newTestNightlight(t, cfg, env)
	m.svc.evaluate()
	if !fake.running {
		t.Fatal("the ease did not start")
	}
	m.svc.toggle()
	if fake.running || m.svc.stepping {
		t.Fatalf("the toggle left running %v, stepping %v", fake.running, m.svc.stepping)
	}
	for _, at := range []time.Duration{length / 4, length / 2, length * 3 / 4, length, 2 * length} {
		fake.clock = start.Add(at)
		m.svc.evaluate()
		if fake.running || m.svc.stepping {
			t.Fatalf("at %v the schedule overwrote the toggle", at)
		}
	}
	if _, ok := nightlight.LoadOverride(env.stateDir, fake.clock); !ok {
		t.Error("the record did not survive the event inside the ease")
	}
	dawn := dawnEase(t, cfg)
	fake.clock = dawn.Add(-time.Second)
	m.svc.evaluate()
	if fake.running {
		t.Error("the override did not hold up to the next ease")
	}
	fake.clock = dawn.Add(length)
	m.svc.evaluate()
	if m.svc.manualOverride {
		t.Error("the override outlived the next ease")
	}
}

func TestNightlightToggleOnMidEaseAppliesTheFullStrength(t *testing.T) {
	cfg := sunsetConfig(true)
	cfg.Nightlight.Temperature = 3000
	start, length := duskEase(t, cfg)
	fake := &fakeSunset{clock: start.Add(length / 2)}
	m := newTestNightlight(t, cfg, fake.env(t))
	m.svc.evaluate()
	m.svc.toggle() // off
	m.svc.toggle() // on
	if !fake.running || fake.applied.Temp() != 3000 {
		t.Errorf("toggled on shows %dK, running %v; want the full strength", fake.applied.Temp(), fake.running)
	}
	fake.clock = start.Add(length * 3 / 4)
	before := fake.starts
	m.svc.evaluate()
	if fake.starts != before {
		t.Error("the next tick overwrote the toggle")
	}
}

// A toggle already showing where the new phase's ease ends is not thrown
// back to the ease's start: a night turned off stays off through dawn.
func TestNightlightOverrideAtTheDestinationSkipsTheEase(t *testing.T) {
	cfg := sunsetConfig(true)
	start, length := duskEase(t, cfg)
	dawn := dawnEase(t, cfg)

	fake := &fakeSunset{clock: start.Add(2 * length)}
	m := newTestNightlight(t, cfg, fake.env(t))
	m.svc.evaluate()
	m.svc.toggle()
	fake.clock = dawn
	m.svc.evaluate()
	if fake.running {
		t.Fatal("dawn's ease flashed the filter on after it was turned off for the night")
	}
	fake.clock = dawn.Add(length / 2)
	m.svc.evaluate()
	if fake.running {
		t.Fatal("dawn's ease turned the filter on midway")
	}
	if m.svc.manualOverride {
		t.Error("the override outlived the phase change")
	}

	fake = &fakeSunset{clock: start.Add(-time.Hour)}
	m = newTestNightlight(t, cfg, fake.env(t))
	m.svc.evaluate()
	m.svc.toggle()
	if !fake.running {
		t.Fatal("the toggle did not turn the filter on")
	}
	stops := fake.stops
	fake.clock = start
	m.svc.evaluate()
	if fake.stops != stops || !fake.running {
		t.Fatal("dusk's ease dropped a filter already on")
	}
	fake.clock = start.Add(length)
	m.svc.evaluate()
	if !fake.running || fake.applied.Temp() != cfg.Nightlight.Temperature {
		t.Errorf("after dusk's ease: running %v at %dK", fake.running, fake.applied.Temp())
	}
}

// Without an override in the way the ease runs even when the module
// already matches its end, as after a restart mid-dawn with the filter
// off: the moment's value, not a skip.
func TestNightlightOnlyAnOverrideSkipsAnEase(t *testing.T) {
	cfg := sunsetConfig(true)
	dawn := dawnEase(t, cfg)
	_, length := duskEase(t, cfg)
	fake := &fakeSunset{clock: dawn.Add(length / 2)}
	m := newTestNightlight(t, cfg, fake.env(t))
	m.svc.evaluate()
	if !fake.running || !m.svc.stepping {
		t.Errorf("mid dawn after a restart: running %v, stepping %v", fake.running, m.svc.stepping)
	}
}

func TestNightlightZeroTransitionSwitchesAtOnce(t *testing.T) {
	path := t.TempDir() + "/config.yaml"
	if err := osWrite(path, "modules:\n  nightlight:\n    auto-schedule: true\n    latitude: 55.6\n    longitude: 12.5\n    transition-duration: 0\n"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dusk, length := duskEase(t, cfg)
	if length != 0 {
		t.Fatalf("length = %v", length)
	}
	fake := &fakeSunset{clock: dusk.Add(-time.Second)}
	m := newTestNightlight(t, cfg, fake.env(t))
	m.svc.evaluate()
	if fake.running || m.svc.stepping {
		t.Fatal("the filter moved before dusk")
	}
	fake.clock = dusk
	m.svc.evaluate()
	if !fake.running || m.svc.stepping || fake.applied.Temp() != cfg.Nightlight.Temperature {
		t.Errorf("at dusk: running %v stepping %v at %dK", fake.running, m.svc.stepping, fake.applied.Temp())
	}
	if fake.starts != 1 {
		t.Errorf("%d applies, want the one", fake.starts)
	}
}

// The module wakes every second only inside a transition, otherwise at
// most once a minute, and on time for the next transition.
func TestNightlightTicksFastOnlyDuringAnEase(t *testing.T) {
	cfg := sunsetConfig(true)
	start, length := duskEase(t, cfg)
	fake := &fakeSunset{clock: start.Add(-time.Hour)}
	m := newTestNightlight(t, cfg, fake.env(t))
	nextTick := func() time.Duration {
		t.Helper()
		days, ok := m.svc.daylight()
		if !ok {
			t.Fatal("a pinned schedule has no days")
		}
		return m.svc.nextTick(days)
	}
	m.svc.evaluate()
	if got := nextTick(); got != nightlightScheduleTick {
		t.Errorf("idle tick = %v, want %v", got, nightlightScheduleTick)
	}
	fake.clock = start.Add(-10 * time.Second)
	m.svc.evaluate()
	if got := nextTick(); got != 10*time.Second {
		t.Errorf("just before the ease = %v, want to wake at its start", got)
	}
	fake.clock = start.Add(length / 2)
	m.svc.evaluate()
	if got := nextTick(); got != fakeEaseStep {
		t.Errorf("during the ease = %v, want %v", got, fakeEaseStep)
	}
	m.svc.toggle()
	if got := nextTick(); got == fakeEaseStep {
		t.Error("an override keeps the fast tick")
	}
	m.svc.toggle()
	fake.clock = start.Add(2 * length)
	m.svc.evaluate()
	if got := nextTick(); got != nightlightScheduleTick {
		t.Errorf("after the ease = %v, want %v", got, nightlightScheduleTick)
	}
}

// The running module steps by itself on its timer, and stops with Stop.
func TestNightlightStepsOnItsTimer(t *testing.T) {
	cfg := sunsetConfig(true)
	start, length := duskEase(t, cfg)
	fake := &fakeSunset{clock: start.Add(length / 4)}
	m := newTestNightlight(t, cfg, fake.env(t))
	m.svc.run()
	waitHeadless(t, m.ctx.loop, "the filter to run", func() bool { return fake.running })
	release := holdLoop(t, m.ctx.loop)
	fake.clock = start.Add(length / 2)
	first := fake.applied
	applied := fake.starts
	release()
	waitHeadless(t, m.ctx.loop, "the next ease step", func() bool { return fake.applied != first && fake.starts > applied })
	release = holdLoop(t, m.ctx.loop)
	m.svc.stop()
	stopped := fake.starts
	fake.clock = start.Add(length * 3 / 4)
	release()
	time.Sleep(fakeEaseStep + quietWindow)
	release = holdLoop(t, m.ctx.loop)
	defer release()
	if fake.starts != stopped {
		t.Error("the module stepped after Stop")
	}
}

// A resume lands on the moment's value at once, not on the next minute
// tick, without passing through anything in between, and rearms the timer.
func TestNightlightCatchesUpOnAClockJump(t *testing.T) {
	cfg := sunsetConfig(true)
	night, err := nightlight.NewSetting(cfg.Nightlight.Temperature, cfg.Nightlight.Gamma)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeSunset{clock: sunsetDay}
	env, watch := fake.watchedEnv(t)
	m := newTestNightlight(t, cfg, env)
	m.svc.run()
	t.Cleanup(m.svc.stop)
	jump := watch.jump(t)
	waitHeadless(t, m.ctx.loop, "the schedule's timer", func() bool { return m.svc.stopTick != nil })

	release := holdLoop(t, m.ctx.loop)
	fake.clock = sunsetNight.Add(24 * time.Hour)
	release()
	jump()
	waitHeadless(t, m.ctx.loop, "the filter to run", func() bool { return fake.running })
	release = holdLoop(t, m.ctx.loop)
	if fake.applied != night || fake.starts != 1 {
		t.Errorf("after waking at night: applied %+v in %d applies, want %+v in one", fake.applied, fake.starts, night)
	}
	fake.clock = sunsetDay.Add(24 * time.Hour)
	release()
	jump()
	waitHeadless(t, m.ctx.loop, "the filter to stop", func() bool { return !fake.running })
	release = holdLoop(t, m.ctx.loop)
	defer release()
	if fake.stops != 1 || fake.starts != 1 {
		t.Errorf("after waking by day: %d stops and %d applies, want one of each", fake.stops, fake.starts)
	}
}

// Waking inside a transition lands partway along it and steps from there.
func TestNightlightWakesIntoAnEase(t *testing.T) {
	cfg := sunsetConfig(true)
	start, length := duskEase(t, cfg)
	fake := &fakeSunset{clock: start.Add(-time.Hour)}
	env, watch := fake.watchedEnv(t)
	m := newTestNightlight(t, cfg, env)
	m.svc.run()
	t.Cleanup(m.svc.stop)
	jump := watch.jump(t)
	waitHeadless(t, m.ctx.loop, "the schedule's timer", func() bool { return m.svc.stopTick != nil })
	release := holdLoop(t, m.ctx.loop)
	fake.clock = start.Add(length / 2)
	want := nightlight.TargetAt(fake.clock, nightlight.SunAt(mustLocation(t, 55.6, 12.5)), cfg.Nightlight.TransitionDuration.Transition(), m.svc.night).Setting
	release()
	jump()
	waitHeadless(t, m.ctx.loop, "the filter to run", func() bool { return fake.running })
	release = holdLoop(t, m.ctx.loop)
	defer release()
	if fake.applied != want {
		t.Errorf("applied %+v, want the ease's %+v", fake.applied, want)
	}
	if !m.svc.stepping {
		t.Error("the module woke into an ease and is not stepping")
	}
}

// A manual toggle outlasts a jump that stays inside its phase.
func TestNightlightClockJumpKeepsAToggleInItsPhase(t *testing.T) {
	fake := &fakeSunset{clock: sunsetDay}
	env, watch := fake.watchedEnv(t)
	m := newTestNightlight(t, sunsetConfig(true), env)
	m.svc.run()
	t.Cleanup(m.svc.stop)
	jump := watch.jump(t)
	waitHeadless(t, m.ctx.loop, "the schedule's timer", func() bool { return m.svc.stopTick != nil })
	release := holdLoop(t, m.ctx.loop)
	m.svc.toggle()
	fake.clock = sunsetDay.Add(time.Hour)
	release()
	jump()
	time.Sleep(quietWindow)
	release = holdLoop(t, m.ctx.loop)
	defer release()
	if !fake.running || !m.svc.manualOverride {
		t.Errorf("after the jump: running %v, override %v; want the toggle to hold", fake.running, m.svc.manualOverride)
	}
}

// Stop ends the clock watch; with the schedule off it never starts.
func TestNightlightClockWatchLivesWithTheSchedule(t *testing.T) {
	fake := &fakeSunset{clock: sunsetDay}
	env, watch := fake.watchedEnv(t)
	m := newTestNightlight(t, sunsetConfig(true), env)
	m.svc.run()
	watch.jump(t)
	m.svc.stop()
	waittest.For(t, watch.ended, "Stop to end the clock watch")

	off := &fakeSunset{clock: sunsetDay}
	offEnv, offWatch := off.watchedEnv(t)
	idle := newTestNightlight(t, sunsetConfig(false), offEnv)
	idle.svc.run()
	t.Cleanup(idle.svc.stop)
	select {
	case <-offWatch.onJump:
		t.Error("the schedule is off and the module watches the clock")
	case <-time.After(quietWindow):
	}
}

// A kernel that refuses the watch costs the prompt wake and nothing else:
// the schedule runs on its timer, and the log says why.
func TestNightlightWithoutAClockWatchStillSchedulesAndSaysSo(t *testing.T) {
	logged := logtest.Capture(t)
	fake := &fakeSunset{clock: sunsetNight}
	env := fake.env(t)
	env.clockJumps = func(context.Context, func()) error { return errors.New("timerfd refused") }
	m := newTestNightlight(t, sunsetConfig(true), env)
	m.svc.run()
	t.Cleanup(m.svc.stop)
	waitHeadless(t, m.ctx.loop, "the filter to run on its timer", func() bool { return fake.running && m.svc.stopTick != nil })
	waittest.Until(t, func() bool { return strings.Contains(logged.String(), "timerfd refused") }, "the refusal in the log")
}

// The shell's real environment watches the kernel's clock, and lets go
// with the module.
func TestNightlightLiveEnvWatchesTheClock(t *testing.T) {
	env, err := liveSunsetEnv(func(string) string { return t.TempDir() }, testWall(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- env.clockJumps(ctx, func() {}) }()
	waittest.Until(t, func() bool { return polltest.Parked((*clockwatch.Armed).Watch) }, "the live clock watch to wait on the kernel")
	cancel()
	if err := waittest.For(t, done, "the live clock watch to end with its context"); err != nil {
		t.Errorf("clockJumps = %v, want nil", err)
	}
}

// With the schedule off nothing wakes the module at all.
func TestNightlightSetsNoTimerWithTheScheduleOff(t *testing.T) {
	fake := &fakeSunset{clock: sunsetNight}
	m := newTestNightlight(t, sunsetConfig(false), fake.env(t))
	m.svc.run()
	t.Cleanup(m.svc.stop)
	if m.svc.stopTick != nil {
		t.Error("the schedule armed a timer while off")
	}
	if fake.starts != 0 {
		t.Error("the schedule drove the filter while off")
	}
}

func TestNightlightAppliesTheConfiguredStrength(t *testing.T) {
	cfg := sunsetConfig(false)
	cfg.Nightlight.Temperature, cfg.Nightlight.Gamma = 3200, 85
	fake := &fakeSunset{clock: sunsetDay}
	m := newTestNightlight(t, cfg, fake.env(t))
	m.svc.toggle()
	if fake.applied.Temp() != 3200 || fake.applied.Gamma() != 85 {
		t.Errorf("applied %dK %d%%, want 3200K 85%%", fake.applied.Temp(), fake.applied.Gamma())
	}
	m.svc.stop()
	if !fake.closed {
		t.Error("Stop did not close the filter, which would leave the display tinted")
	}
}

// Another program owning the display colours shows on the module: the
// off icon, the error class and the reason in the tooltip, and it
// clears when the user turns the filter off.
func TestNightlightShowsARefusal(t *testing.T) {
	cfg := sunsetConfig(false)
	fake := &fakeSunset{clock: sunsetDay}
	m := newTestNightlight(t, cfg, fake.env(t))
	chrome := widget.NewBox(widget.Row, 0, 0)
	m.setChrome(chrome)
	m.svc.toggle()
	if m.btn.Detail() != "" || widget.HasClass(chrome, "nightlight-refused") {
		t.Fatal("a clean apply shows a refusal")
	}
	refusal := &nightlight.RefusedError{Protocol: "zwlr_gamma_control_manager_v1", Output: "DP-1"}
	fake.refused = refusal
	fake.changed()
	if got, want := m.btn.Detail(), shelllocale.T("bar-nightlight-refused"); got != want {
		t.Errorf("tooltip = %q, want %q", got, want)
	}
	if !widget.HasClass(chrome, "nightlight-refused") {
		t.Error("no nightlight-refused class")
	}
	if m.icon.Name() != cfg.Nightlight.IconOff || m.btn.Label().Text() != "Off" {
		t.Errorf("refused shows icon %q label %q, want the off state", m.icon.Name(), m.btn.Label().Text())
	}
	m.svc.toggle()
	if m.btn.Detail() != "" || widget.HasClass(chrome, "nightlight-refused") {
		t.Error("turning the filter off kept the refusal")
	}
}

// A strength outside the documented ranges is refused, saying so in the
// tooltip and the range in the log, instead of being clamped.
func TestNightlightRejectsAnOutOfRangeStrength(t *testing.T) {
	cfg := sunsetConfig(false)
	cfg.Nightlight.Temperature = 500
	fake := &fakeSunset{clock: sunsetDay}
	logs := logtest.Capture(t)
	m := newTestNightlight(t, cfg, fake.env(t))
	m.svc.toggle()
	if fake.starts != 0 {
		t.Error("an out-of-range temperature reached the filter")
	}
	if tip := m.btn.Detail(); tip != shelllocale.T("dropdown-brightness-nightlight-invalid") {
		t.Errorf("tooltip = %q, want the strength said to be out of range", tip)
	}
	if !strings.Contains(logs.String(), "500K") {
		t.Errorf("log %q, want the rejected temperature", logs.String())
	}
}

func TestNightlightFailsWithoutAColourProtocol(t *testing.T) {
	env := (&fakeSunset{clock: sunsetDay}).env(t)
	env.open = func(func()) (colourFilter, error) { return nil, nightlight.ErrUnsupported }
	logs := logtest.Capture(t)
	m := newTestNightlight(t, sunsetConfig(false), env)
	if m.read {
		t.Error("a compositor without a colour protocol revealed the module")
	}
	if !strings.Contains(logs.String(), nightlight.ErrUnsupported.Error()) {
		t.Errorf("log = %q, want why the module stays hidden", logs.String())
	}
}

// A rebuilt bar must not leave the old module owning the display colours:
// the compositor would refuse the new one for as long as the shell runs, and
// its toggle would do nothing on the screen.
func TestRetiringTheBarLetsGoOfTheColoursBeforeTheNextMounts(t *testing.T) {
	fake := &fakeSunset{clock: sunsetDay}
	ctx := newTestContext(t, sunsetConfig(true))
	ctx.gen = newMountGen()
	env := fake.env(t)
	m := onHeadlessLoop(ctx.loop, func() *nightlightModule { return newNightlightWith(ctx, env) })
	m.svc.toggle()
	if !fake.running {
		t.Fatal("the toggle did not start the filter")
	}
	if fake.closed {
		t.Fatal("a live generation closed its filter")
	}
	ctx.gen.retire()
	if !fake.closed {
		t.Error("retire returned with the old module still owning the colours")
	}
	ctx.gen.retire()
}

// Outside a generation nothing retires, so nothing releases on its own.
func TestOnRetireOutsideAGenerationDoesNothing(t *testing.T) {
	ran := false
	ModuleContext{}.OnRetire(func() { ran = true })
	if ran {
		t.Error("release ran with no generation retiring")
	}
}

type heldSunset struct {
	*fakeSunset
	entered chan struct{}
	release chan struct{}
}

func (f *heldSunset) Apply(s nightlight.Setting) error {
	f.entered <- struct{}{}
	<-f.release
	return f.fakeSunset.Apply(s)
}

func TestNightlightToggleReturnsWhileTheFilterHolds(t *testing.T) {
	ctx, a := loopContext(t)
	ctx.Config = sunsetConfig(false)
	fake := &fakeSunset{}
	held := &heldSunset{fakeSunset: fake, entered: make(chan struct{}, 4), release: make(chan struct{})}
	t.Cleanup(sync.OnceFunc(func() { close(held.release) }))
	env := fake.env(t)
	env.open = func(func()) (colourFilter, error) { return held, nil }
	m := apptest.On(a, func() *nightlightModule { return newNightlightWith(ctx, env) })
	apptest.Until(t, a, "the filter connected", func() bool { return m.read })
	apptest.On(a, func() bool {
		m.RunAction(config.ClickAction{Kind: config.ClickShell, Command: ":toggle"})
		return m.svc.enabled
	})
	apptest.Answer(t, "the Apply reached the filter, off the loop", held.entered)
	if !apptest.On(a, func() bool { return m.svc.enabled }) {
		t.Error("the loop did not run while the filter held")
	}
}

func customHours(t *testing.T, from, to string) config.NightlightHours {
	t.Helper()
	var h config.NightlightHours
	if err := h.UnmarshalConfig(map[string]any{"from": from, "to": to}); err != nil {
		t.Fatal(err)
	}
	return h
}

func customConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg := unpinnedConfig()
	cfg.Nightlight.Schedule = config.NightlightScheduleCustom
	cfg.Nightlight.CustomHours = customHours(t, "21:00", "07:00")
	return cfg
}

func TestNightlightCustomHoursDriveTheFilter(t *testing.T) {
	fake := &fakeSunset{clock: time.Date(2024, 6, 21, 22, 0, 0, 0, time.UTC)}
	m := newTestNightlight(t, customConfig(t), fake.env(t))
	m.svc.evaluate()
	if !fake.running || fake.applied != m.svc.night {
		t.Fatalf("at 22:00 inside 21:00-07:00: running %v at %+v", fake.running, fake.applied)
	}
	fake.clock = time.Date(2024, 6, 22, 12, 0, 0, 0, time.UTC)
	m.svc.evaluate()
	if fake.running {
		t.Error("at noon outside 21:00-07:00 the filter stayed on")
	}
	fake.clock = time.Date(2024, 6, 23, 6, 0, 0, 0, time.UTC)
	m.svc.evaluate()
	if !fake.running {
		t.Error("at 06:00 the next morning, still inside the hours, the filter is off")
	}
}

func TestNightlightCustomHoursNeedNoLocation(t *testing.T) {
	fake := &fakeSunset{clock: time.Date(2024, 6, 21, 12, 0, 0, 0, time.UTC)}
	env := fake.env(t)
	var asked atomic.Int32
	env.locate = func() (geo.Coordinates, error) {
		asked.Add(1)
		return geo.Coordinates{}, errors.New("no time zone in this test")
	}
	m := newTestNightlight(t, customConfig(t), env)
	chrome := widget.NewBox(widget.Row, 0, 0)
	m.setChrome(chrome)
	m.svc.run()
	t.Cleanup(m.svc.stop)
	time.Sleep(quietWindow)
	release := holdLoop(t, m.ctx.loop)
	defer release()
	if n := asked.Load(); n != 0 {
		t.Errorf("the custom hours asked the time zone %d times", n)
	}
	if m.svc.stopTick == nil {
		t.Error("the custom hours armed no timer without a location")
	}
	m.svc.lookupFailed(errors.New("tz: down"))
	if m.btn.Detail() != "" || widget.HasClass(chrome, "nightlight-no-location") {
		t.Error("the custom hours show the no-location state")
	}
}

func TestNightlightFollowsOnlyTheChosenSchedule(t *testing.T) {
	sun := sunsetConfig(true)
	sun.Nightlight.CustomHours = customHours(t, "11:00", "13:00")
	fake := &fakeSunset{clock: sunsetDay}
	m := newTestNightlight(t, sun, fake.env(t))
	m.svc.evaluate()
	if fake.running {
		t.Error("the sun's schedule turned the filter on in the custom hours at noon")
	}
	custom := sunsetConfig(true)
	custom.Nightlight.Schedule = config.NightlightScheduleCustom
	custom.Nightlight.CustomHours = customHours(t, "11:00", "13:00")
	fake = &fakeSunset{clock: sunsetNight}
	m = newTestNightlight(t, custom, fake.env(t))
	m.svc.evaluate()
	if fake.running {
		t.Error("the custom hours turned the filter on at Copenhagen's night, outside 11:00-13:00")
	}
	fake.clock = sunsetDay
	m.svc.evaluate()
	if !fake.running {
		t.Error("the custom hours left the filter off at noon, inside 11:00-13:00")
	}
}

// A preview shows the temperature asked for, then the display goes back
// to what the night light showed: off, or on at its own strength. Only
// the latest preview's end puts it back, and a bad strength previews
// nothing.
func TestNightlightPreviewShowsATemperatureThenGoesBack(t *testing.T) {
	cfg := sunsetConfig(false)
	fake := &fakeSunset{clock: sunsetDay}
	m := newTestNightlight(t, cfg, fake.env(t))
	if err := m.svc.preview(3000); err != nil {
		t.Fatal(err)
	}
	if !fake.running || fake.applied.Temp() != 3000 || m.svc.enabled {
		t.Fatalf("previewing: running %v at %dK, enabled %v; want 3000K with the night light still off", fake.running, fake.applied.Temp(), m.svc.enabled)
	}
	if len(fake.timers) != 1 {
		t.Fatalf("%d preview timers, want 1", len(fake.timers))
	}
	fake.timers[0]()
	if fake.running {
		t.Error("the preview's end left the filter on although the night light is off")
	}

	m.RunAction(config.ParseClickAction(":toggle"))
	night := fake.applied
	if err := m.svc.preview(2000); err != nil {
		t.Fatal(err)
	}
	if err := m.svc.preview(5000); err != nil {
		t.Fatal(err)
	}
	fake.timers[1]()
	if fake.applied.Temp() != 5000 {
		t.Errorf("an earlier preview's end put back %dK over the later preview", fake.applied.Temp())
	}
	fake.timers[2]()
	if !fake.running || fake.applied != night {
		t.Errorf("after the preview the filter runs %v at %dK, want the night light's %dK", fake.running, fake.applied.Temp(), night.Temp())
	}

	starts := fake.starts
	if err := m.svc.preview(nightlightipc.MaxTemp + 1); err == nil {
		t.Error("an out-of-range temperature was not refused")
	}
	if fake.starts != starts || len(fake.timers) != 3 {
		t.Error("an out-of-range temperature was previewed")
	}
}
