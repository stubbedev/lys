package settings

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

type fakeDND struct {
	state  dndState
	setErr error
	sets   []bool
	closed bool
}

func (f *fakeDND) read(context.Context) (dndState, error) { return f.state, nil }

func (f *fakeDND) changes(context.Context) (<-chan struct{}, error) {
	return make(chan struct{}), nil
}

func (f *fakeDND) set(_ context.Context, on bool) error {
	f.sets = append(f.sets, on)
	if f.setErr != nil {
		return f.setErr
	}
	f.state = dndState{On: on, Reason: notificationsipc.FocusOff}
	if on {
		f.state.Reason = notificationsipc.FocusManual
	}
	return nil
}

func (f *fakeDND) close() error {
	f.closed = true
	return nil
}

func dndPanelOf(t *testing.T, f *fakeDND) *dndPanel {
	t.Helper()
	k := testKit(t, "")
	k.dnd = func() (dndControl, error) { return f, nil }
	p := newDNDPanel(k)
	t.Cleanup(p.close)
	return p
}

func dndStatusOf(status dndStatus, at string) string {
	return locale.T().Get("settings-dnd-status", i18n.Str("status", string(status)), i18n.Str("time", at))
}

func TestTheDoNotDisturbSwitchShowsAndSetsTheShellsState(t *testing.T) {
	f := &fakeDND{state: dndState{Reason: notificationsipc.FocusOff}}
	p := dndPanelOf(t, f)
	if p.toggle.On() || !p.toggle.Enabled() || p.root.Description() != dndStatusOf(dndOff, "") {
		t.Fatalf("off reads on %v enabled %v %q", p.toggle.On(), p.toggle.Enabled(), p.root.Description())
	}
	p.toggle.SetOn(true)
	if len(f.sets) != 1 || !f.sets[0] {
		t.Fatalf("switching on asked lys-shell for %v", f.sets)
	}
	if !p.toggle.On() || p.root.Description() != dndStatusOf(dndManual, "") || p.status.root.Visible() {
		t.Fatalf("after switching On: on %v %q, problem %q", p.toggle.On(), p.root.Description(), p.status.Text())
	}
	p.close()
	if !f.closed {
		t.Error("closing the page left the bus connection open")
	}
}

func TestARefusedDoNotDisturbSwitchSaysSoAndKeepsTheState(t *testing.T) {
	f := &fakeDND{state: dndState{Reason: notificationsipc.FocusOff}, setErr: errors.New("access denied")}
	p := dndPanelOf(t, f)
	p.toggle.SetOn(true)
	if p.status.kind != stateError || p.status.Text() != locale.T().Get("settings-dnd-refused") || p.toggle.On() {
		t.Fatalf("a refusal shows %q (%v), switch on %v", p.status.Text(), p.status.root.Visible(), p.toggle.On())
	}
}

func TestWithoutLysShellTheDoNotDisturbSwitchStaysOff(t *testing.T) {
	k := testKit(t, "")
	p := newDNDPanel(k)
	want := locale.T().Get("settings-dnd-unavailable")
	if p.toggle.Enabled() || p.status.kind != stateUnavailable || p.status.Text() != want || p.status.detail.Text() != "no lys-shell in the tests" || p.root.TooltipText() != "" {
		t.Fatalf("without lys-shell the switch is enabled %v, says %v %q over %q, tooltip %q", p.toggle.Enabled(), p.status.kind, p.status.Text(), p.status.detail.Text(), p.root.TooltipText())
	}
	p.toggle.SetOn(true)
}

func TestTheDoNotDisturbStatusSaysWhyAndUntilWhen(t *testing.T) {
	now := time.Date(2026, time.November, 19, 14, 5, 0, 0, time.UTC)
	tonight, tomorrow := time.Date(2026, time.November, 19, 22, 0, 0, 0, time.UTC), time.Date(2026, time.November, 20, 7, 0, 0, 0, time.UTC)
	k := testKit(t, "modules:\n  clock:\n    format: \"%H:%M\"\n")
	for name, c := range map[string]struct {
		state dndState
		want  string
	}{
		"off":                   {dndState{Reason: notificationsipc.FocusOff}, dndStatusOf(dndOff, "")},
		"by hand":               {dndState{On: true, Reason: notificationsipc.FocusManual}, dndStatusOf(dndManual, "")},
		"until tonight":         {dndState{On: true, Reason: notificationsipc.FocusUntil, Until: tonight}, dndStatusOf(dndUntil, "22:00")},
		"scheduled to tomorrow": {dndState{On: true, Reason: notificationsipc.FocusScheduled, Until: tomorrow}, dndStatusOf(dndScheduled, "Fri 07:00")},
		"sharing":               {dndState{On: true, Reason: notificationsipc.FocusSharing}, dndStatusOf(dndSharing, "")},
		"fullscreen":            {dndState{On: true, Reason: notificationsipc.FocusFullscreen}, dndStatusOf(dndFullscreen, "")},
		"held on":               {dndState{On: true, Reason: notificationsipc.FocusOverride, Until: tonight}, dndStatusOf(dndHeldOn, "22:00")},
		"held on, open":         {dndState{On: true, Reason: notificationsipc.FocusOverride}, dndStatusOf(dndHeldOnOpen, "")},
		"held off":              {dndState{Reason: notificationsipc.FocusOverride, Until: tonight}, dndStatusOf(dndHeldOff, "22:00")},
		"held off, open":        {dndState{Reason: notificationsipc.FocusOverride}, dndStatusOf(dndHeldOffOpen, "")},
	} {
		if got, err := dndStatusText(k, c.state, now); err != nil || got != c.want {
			t.Errorf("%s reads %q, %v, want %q", name, got, err, c.want)
		}
	}
	if dndStatusOf(dndHeldOn, "22:00") == dndStatusOf(dndHeldOff, "22:00") || dndStatusOf(dndOff, "") == dndStatusOf(dndManual, "") {
		t.Error("on and off read the same")
	}
}

// A switch whose time the clock's format cannot show says so on its
// status, the error behind the disclosure, with the words it has in the
// description; once the time shows again, the status clears.
func TestASwitchWhoseTimeCannotBeShownSaysWhy(t *testing.T) {
	k := testKit(t, "")
	k.dnd = func() (dndControl, error) { return &fakeDND{state: dndState{Reason: notificationsipc.FocusOff}}, nil }
	unclocked := errors.New("read the clock format \"%Q\": unknown directive")
	spec := dndSwitch
	spec.words = func(*kit, dndState) (string, error) { return "Off until 22:00", unclocked }
	p := newShellSwitch(k, spec)
	t.Cleanup(p.close)
	if p.root.Description() != "Off until 22:00" {
		t.Errorf("the description reads %q", p.root.Description())
	}
	wantClosedFailure(t, "the switch with an unshown time", p.status.stateParts, p.status.Text(), locale.T().Get("settings-clock-format-unread"), "unknown directive")
	unclocked = nil
	p.configChanged()
	if p.status.root.Visible() {
		t.Errorf("with the time shown again the status says %q", p.status.Text())
	}
}

func TestTheDoNotDisturbClientFollowsLysShellOnItsBus(t *testing.T) {
	t.Setenv(xdg.StateHomeEnv, t.TempDir())
	bus := dbustest.Start(t)
	svc := notifications.NewService(fakeclock.New())
	t.Cleanup(func() { svc.FlushWrites(10 * time.Second) })
	shellbustest.Serve(t, bus.Conn(t), func(conn *dbus.Conn) (func(), error) { return notifications.ServeDaemon(conn, svc) })
	ctl, err := openDND(func() (*dbus.Conn, error) { return bus.Conn(t), nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ctl.close() })
	ctx := t.Context()
	if st, err := ctl.read(ctx); err != nil || st.On || st.Reason != notificationsipc.FocusOff {
		t.Fatalf("at the start do-not-disturb reads %+v (%v)", st, err)
	}
	ticks, err := ctl.changes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctl.set(ctx, true); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, ticks, "the change settings made")
	if st, err := ctl.read(ctx); err != nil || !st.On || st.Reason != notificationsipc.FocusManual || !svc.DND() {
		t.Fatalf("after switching on do-not-disturb reads %+v (%v), the shell has it %v", st, err, svc.DND())
	}
	svc.SetDND(false)
	waittest.For(t, ticks, "the change the bar made")
	if st, err := ctl.read(ctx); err != nil || st.On {
		t.Fatalf("after the shell switched it off do-not-disturb reads %+v (%v)", st, err)
	}
}

func TestTheDoNotDisturbClientSaysWhenLysShellIsNotThere(t *testing.T) {
	bus := dbustest.Start(t)
	ctl, err := openDND(func() (*dbus.Conn, error) { return bus.Conn(t), nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ctl.close() })
	if _, err := ctl.read(t.Context()); err == nil {
		t.Error("do-not-disturb read without lys-shell on the bus")
	}
	if err := ctl.set(t.Context(), true); err == nil {
		t.Error("do-not-disturb set without lys-shell on the bus")
	}
}
