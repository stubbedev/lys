package session

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

func run(t *testing.T, args ...string) clitest.Outcome {
	t.Helper()
	connections := dial.New()
	defer func() {
		if err := connections.Close(); err != nil {
			t.Error(err)
		}
	}()
	return clitest.Run(Noun(connections), append([]string{"session"}, args...)...)
}

type lockScreen struct {
	shellipc.Shell

	err dbustest.Var[error]
}

func (l *lockScreen) Lock(context.Context) error { return l.err.Load() }

func TestLockAnswersWhatTheShellSays(t *testing.T) {
	system := logindtest.StartUnit(t, logindtest.Config{Display: "2"})
	bus := dbustest.Session(t)
	if got := run(t, "lock"); got.Status != 3 || !strings.Contains(got.Err, identity.Name) {
		t.Errorf("without a shell: %+v, want status 3 naming lys-shell", got)
	}
	screen := &lockScreen{}
	screen.err.Store(dbusx.ErrRefused.Errorf("locking is disabled"))
	shellbustest.Serve(t, bus.Conn(t), shellipc.NewDaemon(screen).Export)
	if got := run(t, "lock"); got.Status != 4 || !strings.Contains(got.Err, "locking is disabled") {
		t.Errorf("refused: %+v, want status 4 and why", got)
	}
	screen.err.Store(nil)
	if got := run(t, "lock"); got != (clitest.Outcome{}) {
		t.Errorf("locked: %+v, want nothing said", got)
	}
	if got := system.Events.Load(); len(got) != 0 {
		t.Errorf("logind was asked for %v", got)
	}
}

func TestTheMachineIsAskedOfLogind(t *testing.T) {
	fake := logindtest.StartUnit(t, logindtest.Config{Display: "2", Can: map[string]string{"CanSuspendThenHibernate": "no"}})
	for _, tc := range []struct {
		args  []string
		event logindtest.Event
	}{
		{[]string{"suspend"}, logindtest.EventSuspend},
		{[]string{"reboot", "--yes"}, logindtest.EventReboot},
		{[]string{"shutdown", "--yes"}, logindtest.EventPowerOff},
	} {
		before := len(fake.Events.Load())
		if got := run(t, tc.args...); got != (clitest.Outcome{}) {
			t.Errorf("%v: %+v, want nothing said", tc.args, got)
		}
		if got := fake.Events.Load()[before:]; !slices.Equal(got, []logindtest.Event{tc.event}) {
			t.Errorf("%v: logind events %v, want %s", tc.args, got, tc.event)
		}
	}
	fake.Refuse("Manager.Reboot", dbus.NewError(dbusx.NameAccessDenied, []any{"access denied"}))
	if got := run(t, "reboot", "--yes"); got.Status != 4 || !strings.Contains(got.Err, "access denied") {
		t.Errorf("a refused reboot: %+v, want status 4 and why", got)
	}
}

func TestLogoutEndsTheSessionOnce(t *testing.T) {
	t.Setenv(wmipc.SocketEnv, "")
	fake := logindtest.StartUnit(t, logindtest.Config{Display: "2"})
	if got := run(t, "logout", "--yes"); got != (clitest.Outcome{}) || len(fake.CallsTo("Session.Terminate")) != 1 {
		t.Errorf("without lys-wm: %+v and %d sessions terminated, want one", got, len(fake.CallsTo("Session.Terminate")))
	}
	wm := lyswmtest.Start(t)
	if got := run(t, "logout", "--yes"); got != (clitest.Outcome{}) {
		t.Errorf("under lys-wm: %+v, want nothing said", got)
	}
	wm.ExpectDispatch(t, "exit")
	wm.Reject(wmipc.KindDispatch, errors.New("exit refused"))
	if got := run(t, "logout", "--yes"); got.Status != 4 || !strings.Contains(got.Err, "exit refused") {
		t.Errorf("refused by lys-wm: %+v, want status 4 and why", got)
	}
	if got := len(fake.CallsTo("Session.Terminate")); got != 1 {
		t.Errorf("logind terminated %d sessions, want none under lys-wm", got-1)
	}
}

func TestLogoutWithoutAnyoneToAsk(t *testing.T) {
	t.Setenv(wmipc.SocketEnv, "")
	t.Setenv(dbusx.SystemBusEnv, "unix:path="+os.DevNull)
	if got := run(t, "logout", "--yes"); got.Status != 3 {
		t.Errorf("got %+v, want status 3", got)
	}
}
