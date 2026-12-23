package shell

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

// served is a shell that leaves the bus when it quits.
type served struct {
	conn  *dbus.Conn
	asked dbustest.Var[[]string]
}

func (s *served) record(what string) {
	s.asked.Update(func(asked []string) []string { return append(asked, what) })
}

func (s *served) Lock(context.Context) error { return nil }

func (s *served) Inspect() { s.record("inspect") }

func (s *served) Quit() {
	s.record("quit")
	_ = s.conn.Close()
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func run(on *dial.Connections, verb string) clitest.Outcome {
	return clitest.Run(Noun(on), "shell", verb)
}

func TestTheServiceOverShell1(t *testing.T) {
	dbustest.Session(t)
	conn := dbustest.SessionConn(t)
	shell := &served{conn: conn}
	daemon := shellipc.NewDaemon(shell)
	connections := connect(t)
	expect := func(verb, out string) {
		t.Helper()
		if got := run(connections, verb); got != done(out) {
			t.Errorf("%s: got %+v, want %q", verb, got, out)
		}
	}
	expect("status", "stopped\n")
	if claimed, err := shellipc.Claim(conn); err != nil || !claimed {
		t.Fatalf("claim the application id: %v, %v", claimed, err)
	}
	expect("status", "starting\n")
	shellbustest.Serve(t, conn, daemon.Export)
	expect("status", "starting\n")
	daemon.SetStarted()
	expect("status", "running\n")
	expect("start", "")
	expect("inspect", "")
	if got := run(connections, "restart"); got.Status != 1 || !strings.Contains(got.Err, "no service file") {
		t.Errorf("restart where the bus cannot start a shell: %+v, want status 1", got)
	}
	expect("stop", "")
	expect("status", "stopped\n")
	if got, want := shell.asked.Load(), []string{"inspect", "quit"}; !slices.Equal(got, want) {
		t.Errorf("the shell was asked to %q, want %q", got, want)
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, verb := range []string{"stop", "inspect"} {
		if got := run(connections, verb); got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "the shell is not running") {
			t.Errorf("%s: %+v, want status 3", verb, got)
		}
	}
	for _, verb := range []string{"start", "restart"} {
		if got := run(connections, verb); got.Status != 1 || got.Out != "" || strings.Contains(got.Err, "is not running") {
			t.Errorf("%s without a service file: %+v, want status 1 and why", verb, got)
		}
	}
}

func TestAShellThatDoesNotStartIsAFailure(t *testing.T) {
	service, started := dbustest.Unstartable(t, shellbus.Name)
	dbustest.Start(t, service).UseAsSessionBus(t)
	connections := connect(t)
	for _, verb := range []string{"status", "stop", "inspect"} {
		run(connections, verb)
	}
	if started() {
		t.Fatal("a command other than start and restart started the shell")
	}
	for _, verb := range []string{"start", "restart"} {
		if got := run(connections, verb); got.Status != 1 || got.Out != "" || got.Err == "" {
			t.Errorf("%s: %+v, want status 1", verb, got)
		}
	}
	if !started() {
		t.Error("the shell was not started")
	}
}
