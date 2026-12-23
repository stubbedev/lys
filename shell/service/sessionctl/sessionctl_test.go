package sessionctl

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

func on(conn *dbus.Conn) Session { return Session{System: On(conn), WM: wmclient.New("")} }

const display logind.SessionID = "2"

// action is one thing a Session does, asked of logind.
type action struct {
	name    string
	run     func(Session, context.Context) error
	method  string
	event   logindtest.Event
	refusal string
}

func suspend(s Session, ctx context.Context) error { return s.Suspend(ctx, logind.Suspend) }

var actions = []action{
	{"lock", Session.SignalLock, "Manager.LockSession", logindtest.EventLock, `lock: logind Manager.LockSession("auto") on /org/freedesktop/login1: access denied`},
	{"logout", Session.Logout, "Session.Terminate", "", `log out: logind Session.Terminate() on /org/freedesktop/login1/session/_32: access denied`},
	{"suspend", suspend, "Manager.Suspend", logindtest.EventSuspend, `suspend: logind Manager.Suspend(true) on /org/freedesktop/login1: access denied`},
	{"reboot", Session.Reboot, "Manager.Reboot", logindtest.EventReboot, `reboot: logind Manager.Reboot(true) on /org/freedesktop/login1: access denied`},
	{"poweroff", Session.PowerOff, "Manager.PowerOff", logindtest.EventPowerOff, `poweroff: logind Manager.PowerOff(true) on /org/freedesktop/login1: access denied`},
}

func TestAnActionAsksLogind(t *testing.T) {
	for _, c := range actions {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(wmipc.SocketEnv, "")
			fake := logindtest.Start(t, logindtest.Config{Display: display})
			if err := c.run(on(fake.Bus.Conn(t)), t.Context()); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			if got := fake.CallsTo(c.method); len(got) != 1 {
				t.Errorf("%s: %s calls %v, want one", c.name, c.method, got)
			}
			if c.event == "" {
				if got := fake.CallsTo("Session.Terminate"); got[0].Path != logind.SessionPath(display) {
					t.Errorf("logout terminated %s, want %s", got[0].Path, logind.SessionPath(display))
				}
				return
			}
			if got := fake.Events.Load(); !slices.Equal(got, []logindtest.Event{c.event}) {
				t.Errorf("%s: logind events %v, want [%s]", c.name, got, c.event)
			}
		})
	}
}

func TestALogindRefusalIsTheActionsError(t *testing.T) {
	for _, c := range actions {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(wmipc.SocketEnv, "")
			fake := logindtest.Start(t, logindtest.Config{Display: display})
			fake.Refuse(c.method, dbus.NewError(dbusx.NameAccessDenied, []any{"access denied"}))
			err := c.run(on(fake.Bus.Conn(t)), t.Context())
			if err == nil || err.Error() != c.refusal {
				t.Fatalf("%s: err %v, want %q", c.name, err, c.refusal)
			}
			if got := fake.Events.Load(); len(got) != 0 {
				t.Errorf("%s: logind events %v after the refusal", c.name, got)
			}
		})
	}
}

func TestSuspendSleepsTheWayItIsTold(t *testing.T) {
	for _, c := range []struct {
		how    logind.PowerAction
		can    string
		method string
		event  logindtest.Event
	}{
		{logind.Suspend, "yes", "Manager.Suspend", logindtest.EventSuspend},
		{logind.Hibernate, "yes", "Manager.Hibernate", logindtest.EventHibernate},
		{logind.HybridSleep, "yes", "Manager.HybridSleep", logindtest.EventHybridSleep},
		{logind.SuspendThenHibernate, "yes", "Manager.SuspendThenHibernate", logindtest.EventSuspendThenHibernate},
		{logind.AutoSleep, "yes", "Manager.SuspendThenHibernate", logindtest.EventSuspendThenHibernate},
		{logind.AutoSleep, "challenge", "Manager.Suspend", logindtest.EventSuspend},
	} {
		t.Run(c.how.String()+"/"+c.can, func(t *testing.T) {
			fake := logindtest.Start(t, logindtest.Config{Display: display, Can: map[string]string{"CanSuspendThenHibernate": c.can}})
			if err := on(fake.Bus.Conn(t)).Suspend(t.Context(), c.how); err != nil {
				t.Fatalf("suspend as %s: %v", c.how, err)
			}
			if got := fake.Events.Load(); !slices.Equal(got, []logindtest.Event{c.event}) {
				t.Errorf("suspend as %s: logind events %v, want [%s]", c.how, got, c.event)
			}
			if got := fake.CallsTo(c.method); len(got) != 1 {
				t.Errorf("suspend as %s: %s calls %v, want one", c.how, c.method, got)
			}
		})
	}
}

var powerCases = []action{
	{"suspend", suspend, "Manager.Suspend", logindtest.EventSuspend, "suspend: logind Manager.Suspend(true) on /org/freedesktop/login1: Access denied"},
	{"reboot", Session.Reboot, "Manager.Reboot", logindtest.EventReboot, "reboot: logind Manager.Reboot(true) on /org/freedesktop/login1: Access denied"},
	{"poweroff", Session.PowerOff, "Manager.PowerOff", logindtest.EventPowerOff, "poweroff: logind Manager.PowerOff(true) on /org/freedesktop/login1: Access denied"},
}

func runAsync(ctx context.Context, conn *dbus.Conn, run func(Session, context.Context) error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- run(on(conn), ctx) }()
	return done
}

func TestAPowerActionWaitsForPolkitsPromptAndGoesOnOnceAuthorised(t *testing.T) {
	for _, c := range powerCases {
		t.Run(c.name, func(t *testing.T) {
			fake := logindtest.Start(t, logindtest.Config{Display: display})
			prompts := fake.Challenge(c.method)
			done := runAsync(t.Context(), fake.Bus.Conn(t), c.run)
			prompt := waittest.For(t, prompts, "polkit's prompt for "+c.method)
			if got := fake.Events.Load(); len(got) != 0 {
				t.Errorf("%s: logind events %v before the prompt was answered", c.name, got)
			}
			prompt.Authorize()
			if err := waittest.For(t, done, c.name+" once authorised"); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			if got := fake.Events.Load(); !slices.Equal(got, []logindtest.Event{c.event}) {
				t.Errorf("%s: logind events %v, want [%s]", c.name, got, c.event)
			}
		})
	}
}

func TestAPowerActionWhosePromptIsDeniedFails(t *testing.T) {
	for _, c := range powerCases {
		t.Run(c.name, func(t *testing.T) {
			fake := logindtest.Start(t, logindtest.Config{Display: display})
			prompts := fake.Challenge(c.method)
			done := runAsync(t.Context(), fake.Bus.Conn(t), c.run)
			waittest.For(t, prompts, "polkit's prompt for "+c.method).Deny()
			if err := waittest.For(t, done, "the denied "+c.name); err == nil || err.Error() != c.refusal {
				t.Fatalf("%s: err %v, want %q", c.name, err, c.refusal)
			}
			if got := fake.Events.Load(); len(got) != 0 {
				t.Errorf("%s: logind events %v after the denial", c.name, got)
			}
		})
	}
}

func TestAPowerActionStopsWaitingWhenItsContextEnds(t *testing.T) {
	fake := logindtest.Start(t, logindtest.Config{Display: display})
	prompts := fake.Challenge("Manager.PowerOff")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := runAsync(ctx, fake.Bus.Conn(t), Session.PowerOff)
	waittest.For(t, prompts, "polkit's prompt for Manager.PowerOff")
	cancel()
	if err := waittest.For(t, done, "the cancelled poweroff"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v, want context.Canceled", err)
	}
	if got := fake.Events.Load(); len(got) != 0 {
		t.Errorf("logind events %v after the cancel", got)
	}
}

func TestAnActionWithoutASystemBusFails(t *testing.T) {
	for _, c := range actions {
		if err := c.run(on(nil), t.Context()); !errors.Is(err, ErrNoSystemBus) {
			t.Errorf("%s with no system bus: %v, want ErrNoSystemBus", c.name, err)
		}
	}
}

func TestLogoutExitsLysWMWithoutLogind(t *testing.T) {
	wm := lyswmtest.Start(t)
	if err := (Session{System: On(nil), WM: wm.Client()}).Logout(t.Context()); err != nil {
		t.Fatalf("logout under lys-wm: %v", err)
	}
	wm.ExpectDispatch(t, "exit")
}

func TestLogoutLysWMRejectionIsTheError(t *testing.T) {
	wm := lyswmtest.Start(t)
	wm.Reject(wmipc.KindDispatch, errors.New("exit refused"))
	err := Session{System: On(nil), WM: wm.Client()}.Logout(t.Context())
	if want := "log out: lys-wm: dispatch: exit refused"; err == nil || err.Error() != want {
		t.Fatalf("err %v, want %q", err, want)
	}
}
