package bar

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/focus"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	"github.com/stubbedev/lys/shell/service/recorder"
	"github.com/stubbedev/lys/shell/service/recorder/recordertest"
	"github.com/stubbedev/lys/shell/service/sessionctl"
	"github.com/stubbedev/lys/shell/shell/powermenu"
	"github.com/stubbedev/lys/ui/app"
)

// spawns has run record what reaches the shell instead of starting it.
func spawns(run *func(line string)) func() []string {
	var mu sync.Mutex
	var got []string
	*run = func(line string) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, line)
	}
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(got)
	}
}

// servicedContext is a module context with every service a default
// binding acts on.
func servicedContext(t *testing.T, cfg *config.Config) ModuleContext {
	t.Helper()
	ctx := newTestContext(t, cfg)
	ctx.Screenshot = func(config.ScreenshotMode, string) {}
	ctx.Brightness = backlighttest.NewSource()
	ctx.Pulse = &fakePulseSource{err: errors.New("no sink"), ticks: make(chan struct{})}
	ctx.IdleInhibit = idleinhibit.NewState(fakeclock.New(), inhibitduration.Duration{})
	ctx.Notifications = notifytest.NewService(t)
	ctx.Focus = focus.New(focus.Deps{Clock: ctx.Clock, DND: heldNothing{}, Blocker: heldNothing{}})
	ctx.Recorder = recorder.NewState(&recordertest.Engine{}, func() config.RecorderConfig { return cfg.Recorder }, recorder.Hooks{}, time.Now)
	t.Cleanup(ctx.Recorder.Stop)
	ctx.PowerProfiles = &fakePPSource{ticks: make(chan struct{})}
	ctx.Nightlight = onHeadlessLoop(ctx.loop, func() *nightlightService { return newNightlightService(ctx, (&fakeSunset{}).env(t), &serialWorker{}) })
	ctx.PowerMenu = powermenu.New(powermenu.Deps{
		Config: func() *config.Config { return cfg },
		Open: func(lc app.LayerConfig) (powermenu.Window, error) {
			return treetest.NewLayer(lc, render.Rect{W: 1600, H: 1000}), nil
		},
		Run:  func(powermenu.Action, config.PowerCommand) {},
		Font: ctx.Font,
	})
	return ctx
}

// dispatch runs a binding of module the way the bar's button does: a
// dropdown opens, the module's own verbs go to it, the rest run.
func dispatch(ctx ModuleContext, module Module, action config.ClickAction) {
	if action.Kind == config.ClickDropdown {
		return
	}
	onHeadlessLoop(ctx.loop, func() bool {
		if h, ok := module.(interface{ RunAction(config.ClickAction) }); ok {
			h.RunAction(action)
		} else {
			runClickAction(ctx, action)
		}
		return true
	})
}

// defaultBindingModule builds module name over ctx; keyboard-input, which
// needs a compositor to build, is its bare module, whose own verb waits
// for one.
func defaultBindingModule(ctx ModuleContext, name config.BarModule) (Module, error) {
	if name == config.ModuleKeyboardInput {
		return &keyboardLayout{ctx: ctx}, nil
	}
	return createOnHeadlessLoop(name, ctx)
}

func TestNoDefaultBindingStartsAProcess(t *testing.T) {
	logtest.Capture(t)
	cfg := config.Defaults()
	cfg.Recorder.OutputDirectory = t.TempDir()
	ctx := servicedContext(t, cfg)
	spawned := spawns(&ctx.RunShell)
	for _, name := range config.BuiltinModules {
		clicks := moduleBinding(name, cfg)
		actions := []config.ClickAction{clicks.LeftClick, clicks.RightClick, clicks.MiddleClick, clicks.ScrollUp, clicks.ScrollDown}
		if !slices.ContainsFunc(actions, func(a config.ClickAction) bool { return a.Kind != config.ClickNone && a.Kind != config.ClickDropdown }) {
			continue
		}
		module, err := defaultBindingModule(ctx, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, a := range actions {
			dispatch(ctx, module, a)
			if got := spawned(); len(got) != 0 {
				t.Fatalf("%s's default %q started %v", name, a, got)
			}
		}
	}
}

func TestNoDefaultPowerCommandStartsAProcess(t *testing.T) {
	t.Setenv(wmipc.SocketEnv, "")
	fake := logindtest.Start(t, logindtest.Config{Display: "2"})
	r := powerRunner{session: sessionctl.Session{System: sessionctl.On(fake.Bus.Conn(t)), WM: wmclient.New("")}, sleep: func() config.SleepAction { return config.SleepActionSuspend }, invoke: func(fn func()) { fn() }}
	spawned := spawns(&r.runShell)
	p := config.DefaultsPower()
	for _, a := range []powermenu.Action{powermenu.Lock, powermenu.LogOut, powermenu.Suspend, powermenu.Reboot, powermenu.ShutDown} {
		b, ok := a.Command(p).Builtin()
		if !ok {
			t.Fatalf("the default %s command is not a built-in", a.Label())
		}
		if err := r.builtin(t.Context(), b); err != nil {
			t.Errorf("the default %s command: %v", a.Label(), err)
		}
	}
	want := []string{"Manager.LockSession", "Manager.GetSession", "Session.Terminate", "Manager.Suspend", "Manager.Reboot", "Manager.PowerOff"}
	if methods := fake.Methods(); slices.ContainsFunc(want, func(m string) bool { return !slices.Contains(methods, m) }) {
		t.Errorf("logind heard %v, want every one of %v", methods, want)
	}
	if got := spawned(); len(got) != 0 {
		t.Errorf("the default power commands started %v", got)
	}
}

func TestEveryPowerBuiltinIsRun(t *testing.T) {
	r := powerRunner{session: sessionctl.Session{System: sessionctl.On(nil), WM: wmclient.New("")}, sleep: func() config.SleepAction { return config.SleepActionAuto }}
	for _, b := range config.PowerBuiltins() {
		if err := r.builtin(t.Context(), b); !errors.Is(err, sessionctl.ErrNoSystemBus) {
			t.Errorf("%s without a system bus: %v, want %v", b, err, sessionctl.ErrNoSystemBus)
		}
	}
}

func TestThePowerMenusSuspendSleepsTheWayTheLiveIdleConfigSays(t *testing.T) {
	t.Setenv(wmipc.SocketEnv, "")
	fake := logindtest.Start(t, logindtest.Config{Display: "2"})
	cfg := config.Defaults()
	cfg.Idle.SuspendAction = config.SleepActionSuspendThenHibernate
	r := powerRunner{session: sessionctl.Session{System: sessionctl.On(fake.Bus.Conn(t)), WM: wmclient.New("")}, sleep: func() config.SleepAction { return cfg.Idle.SuspendAction }, invoke: func(fn func()) { fn() }}
	b, _ := powermenu.Suspend.Command(cfg.Power).Builtin()
	if err := r.builtin(t.Context(), b); err != nil {
		t.Fatalf("suspend as suspend-then-hibernate: %v", err)
	}
	fake.PrepareForSleep(t, false)
	cfg.Idle.SuspendAction = config.SleepActionSuspend
	if err := r.builtin(t.Context(), b); err != nil {
		t.Fatalf("suspend as suspend: %v", err)
	}
	if got, want := fake.Events.Load(), []logindtest.Event{logindtest.EventSuspendThenHibernate, logindtest.EventSuspend}; !slices.Equal(got, want) {
		t.Errorf("logind events %v, want %v: the menu's suspend follows idle.suspend-action as it is now", got, want)
	}
}

func TestAUserPowerCommandRunsThroughTheShell(t *testing.T) {
	r := powerRunner{session: sessionctl.Session{System: sessionctl.On(nil), WM: wmclient.New("")}, invoke: func(fn func()) { fn() }}
	spawned := spawns(&r.runShell)
	r.run(powermenu.Lock, config.ShellPowerCommand("swaylock -f"))
	r.run(powermenu.Lock, config.PowerCommand{})
	if got := spawned(); !slices.Equal(got, []string{"swaylock -f"}) {
		t.Errorf("ran %v, want the user's command alone", got)
	}
}

func TestARefusedBuiltinIsToasted(t *testing.T) {
	logtest.Capture(t)
	t.Setenv(wmipc.SocketEnv, "")
	fake := logindtest.Start(t, logindtest.Config{Display: "2"})
	fake.Refuse("Manager.Reboot", dbus.NewError(dbusx.NameAccessDenied, []any{"access denied"}))
	toasts := make(chan [2]string, 1)
	r := powerRunner{session: sessionctl.Session{System: sessionctl.On(fake.Bus.Conn(t)), WM: wmclient.New("")}, sleep: func() config.SleepAction { return config.SleepActionSuspend }, invoke: func(fn func()) { fn() }, toast: func(label, icon string) { toasts <- [2]string{label, icon} }}
	r.run(powermenu.Reboot, config.BuiltinPowerCommand(config.PowerBuiltinReboot))
	got := waittest.For(t, toasts, "the refused reboot's toast")
	if want := [2]string{shelllocale.T("launcher-failed", i18n.Str("what", powermenu.Reboot.Label())), powermenu.Reboot.Icon()}; got != want {
		t.Errorf("toasted %q, want %q", got, want)
	}
	if got := fake.Events.Load(); len(got) != 0 {
		t.Errorf("logind events %v after the refusal", got)
	}
}

func TestTheIdleBuiltinsToggleTheInhibitor(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.IdleInhibit = idleinhibit.NewState(fakeclock.New(), inhibitduration.Duration{})
	runBuiltin(ctx, config.ShellBuiltinIdleToggleIndefinite)
	if !ctx.IdleInhibit.Status().Indefinite() {
		t.Fatalf("indefinite toggle: %+v", ctx.IdleInhibit.Status())
	}
	runBuiltin(ctx, config.ShellBuiltinIdleToggle)
	if ctx.IdleInhibit.Active() {
		t.Fatal("a second toggle left the inhibitor on")
	}
}

func TestTheIdleBuiltinRunsForTheStoredDuration(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	clock := fakeclock.New()
	ctx.IdleInhibit = idleinhibit.NewState(clock, inhibitMinutes(t, 30))
	runBuiltin(ctx, config.ShellBuiltinIdleToggle)
	if got, want := ctx.IdleInhibit.Status().Remaining(clock.Now()), 30*time.Minute; got != want {
		t.Fatalf("a timed toggle runs for %v, want %v", got, want)
	}
}

func TestTheDndBuiltinTogglesDoNotDisturb(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = notifytest.NewService(t)
	runBuiltin(ctx, config.ShellBuiltinDndToggle)
	if !ctx.Notifications.DND() {
		t.Fatal("the toggle left do-not-disturb off")
	}
	runBuiltin(ctx, config.ShellBuiltinDndToggle)
	if ctx.Notifications.DND() {
		t.Fatal("a second toggle left do-not-disturb on")
	}
}

func TestTheRecorderBuiltinsDriveTheRecorder(t *testing.T) {
	cfg := config.Defaults()
	cfg.Recorder.OutputDirectory = t.TempDir()
	cfg.Recorder.StartDelayMs = 0
	ctx := newTestContext(t, cfg)
	ctx.Recorder = recorder.NewState(&recordertest.Engine{}, func() config.RecorderConfig { return cfg.Recorder }, recorder.Hooks{}, time.Now)
	t.Cleanup(ctx.Recorder.Stop)
	runBuiltin(ctx, config.ShellBuiltinRecorderToggle)
	waittest.Until(t, func() bool { return ctx.Recorder.Snapshot().Status == recorder.StatusRecording }, "the toggle to start recording")
	runBuiltin(ctx, config.ShellBuiltinRecorderToggle)
	waittest.Until(t, func() bool { return ctx.Recorder.Snapshot().Status == recorder.StatusIdle }, "the toggle to stop recording")
}

func TestTheFocusBuiltinEndsTheSessionRunning(t *testing.T) {
	ctx := servicedContext(t, config.Defaults())
	if _, err := ctx.Focus.Start(focus.Profile{Name: "Deep Work"}, ctx.Clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	spawned := spawns(&ctx.RunShell)
	runClickAction(ctx, config.DefaultsFocus().LeftClick)
	if _, running := ctx.Focus.Current(); running {
		t.Error("the focus module's default click left the session running")
	}
	if got := spawned(); len(got) != 0 {
		t.Errorf("ending the session started %v", got)
	}
	runClickAction(ctx, config.DefaultsFocus().LeftClick)
	if _, running := ctx.Focus.Current(); running {
		t.Error("a second click started a session")
	}
}

func TestABuiltinWithoutItsServiceDoesNothing(t *testing.T) {
	log := logtest.Capture(t)
	ctx := newTestContext(t, config.Defaults())
	spawned := spawns(&ctx.RunShell)
	for _, b := range config.ShellBuiltins() {
		runBuiltin(ctx, b)
	}
	if got := spawned(); len(got) != 0 {
		t.Errorf("builtins without their service started %v", got)
	}
	for _, b := range config.ShellBuiltins() {
		if !strings.Contains(log.String(), "click: "+b.String()+": no ") {
			t.Errorf("%s left no word of its missing service: %q", b, log.String())
		}
	}
}
