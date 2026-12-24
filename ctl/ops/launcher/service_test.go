package launcher

import (
	"context"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/sockdir"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/shell/service/launcheripc"
)

// served is the launcher of a shell, on the bus and on its socket.
type served struct {
	launcherbus.Launcher
	cleared dbustest.Var[bool]
}

func (*served) Search(_ context.Context, query string, limit uint32) ([]launcherbus.Row, error) {
	if query != "fire" || limit != defaultLimit {
		return nil, nil
	}
	return found(), nil
}

func (*served) History(_ context.Context, mode string) ([]string, error) {
	if mode != defaultMode {
		return nil, dbusx.ErrNotFound.Errorf("no mode is called %q", mode)
	}
	return []string{"firefox.desktop"}, nil
}

func (s *served) ClearHistory(context.Context) error {
	s.cleared.Store(true)
	return nil
}

func (*served) Open(s *launcheripc.Session) {
	switch *s.Options.Run {
	case "apps/app:firefox.desktop":
		s.Reply(launcheripc.Result(0, nil, ""))
	case "system/system:poweroff":
		s.Reply(launcheripc.Cancelled())
	default:
		s.Reply(launcheripc.NoRow(launcheripc.NoRowGone))
	}
}

func (*served) ClientGone(uint64) {}

func serve(t *testing.T) *served {
	t.Helper()
	s := &served{}
	shellbustest.Serve(t, dbustest.SessionConn(t), func(conn *dbus.Conn) (func(), error) { return launcherbus.Export(conn, s) })
	stop, err := launcheripc.NewServer(s).Listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return s
}

func onABus(t *testing.T) func(args string) clitest.Outcome {
	t.Helper()
	dbustest.Session(t)
	t.Setenv(xdg.RuntimeDirEnv, sockdir.Dir(t))
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return func(args string) clitest.Outcome {
		return clitest.Run(Noun(connections), append([]string{"launcher"}, strings.Fields(args)...)...)
	}
}

func TestTheServiceOverTheShell(t *testing.T) {
	run := onABus(t)
	s := serve(t)
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"search fire", done("apps/app:firefox.desktop\tFirefox\tWeb Browser\tApps\n\t84\t12 * 7\tCalculator\n")},
		{"search fire -n 1", clitest.Outcome{Err: "Nothing was found.\n"}},
		{"run apps/app:firefox.desktop", done("")},
		{"run system/system:poweroff", failed(4, "run", "the launcher: cancelled")},
		{"run apps/app:gone.desktop", failed(1, "run", "the launcher: row apps/app:gone.desktop: its source no longer lists it")},
		{"history", done("firefox.desktop\n")},
		{"history nothing", failed(1, "history", `the launcher: read the launcher history: no mode is called "nothing"`)},
		{"clear --yes", done("")},
	} {
		if got := run(tc.args); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
	if !s.cleared.Load() {
		t.Error("the history was not cleared")
	}
}

func TestWithoutTheShell(t *testing.T) {
	run := onABus(t)
	for _, args := range []string{"search a", "run apps/a", "history", "clear --yes"} {
		if got := run(args); got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "the launcher is not running") {
			t.Errorf("%s: %+v, want status 3", args, got)
		}
	}
}
