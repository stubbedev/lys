package shellipc

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// fakeShell records what it is asked, and leaves the bus when it quits.
type fakeShell struct {
	conn    *dbus.Conn
	lockErr error
	asked   dbustest.Var[[]string]
}

func (s *fakeShell) record(what string) {
	s.asked.Update(func(asked []string) []string { return append(asked, what) })
}

func (s *fakeShell) Lock(context.Context) error {
	s.record("lock")
	return s.lockErr
}

func (s *fakeShell) Inspect() { s.record("inspect") }

func (s *fakeShell) Quit() {
	s.record("quit")
	_ = s.conn.Close()
}

func claim(t *testing.T, conn *dbus.Conn) {
	t.Helper()
	if claimed, err := Claim(conn); err != nil || !claimed {
		t.Fatalf("claim the application id: %v, %v", claimed, err)
	}
}

func TestTheClientAsksTheRunningShell(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	client := NewClient(bus.Conn(t))
	ctx := t.Context()
	if running, err := client.Running(ctx); err != nil || running {
		t.Errorf("without a shell: running %v, %v", running, err)
	}
	for what, ask := range map[string]func(context.Context) error{"lock": client.Lock, "inspect": client.Inspect, "stop": client.Stop} {
		if err := ask(ctx); !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("%s without a shell: %v, want %v", what, err, dbusx.ErrNotRunning)
		}
	}

	shell := &fakeShell{conn: conn}
	daemon := NewDaemon(shell)
	claim(t, conn)
	shellbustest.Serve(t, conn, daemon.Export)
	if running, err := client.Running(ctx); err != nil || !running {
		t.Errorf("with a shell: running %v, %v", running, err)
	}
	if started, err := client.Started(ctx); err != nil || started {
		t.Errorf("before the start is done: started %v, %v", started, err)
	}
	daemon.SetStarted()
	if started, err := client.Started(ctx); err != nil || !started {
		t.Errorf("once the start is done: started %v, %v", started, err)
	}
	if err := errors.Join(client.Lock(ctx), client.Inspect(ctx)); err != nil {
		t.Error(err)
	}
	if err := client.Stop(ctx); err != nil {
		t.Errorf("stop: %v", err)
	}
	if running, err := client.Running(ctx); err != nil || running {
		t.Errorf("once stopped: running %v, %v", running, err)
	}
	if got, want := shell.asked.Load(), []string{"lock", "inspect", "quit"}; !slices.Equal(got, want) {
		t.Errorf("the shell was asked to %q, want %q", got, want)
	}
}

func TestALockThatFailsAnswersWithWhy(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		wants string
	}{
		{"refused", dbusx.ErrRefused.Errorf("locking is off"), dbusx.NameRefused},
		{"not started", errors.New("no lock screen"), dbusx.NameFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := dbustest.Start(t)
			shellbustest.Serve(t, bus.Conn(t), NewDaemon(&fakeShell{lockErr: tc.err}).Export)
			err := NewClient(bus.Conn(t)).Lock(t.Context())
			if dbusxtest.ErrorName(err) != tc.wants || !strings.Contains(err.Error(), tc.err.Error()) {
				t.Errorf("lock: %v, want %s with %q", err, tc.wants, tc.err)
			}
			if refused := errors.Is(err, dbusx.ErrRefused); refused != (tc.wants == dbusx.NameRefused) {
				t.Errorf("a refusal %v for %v", refused, tc.err)
			}
		})
	}
}

func TestStopLeavesNoMatchRule(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	if err := NewClient(conn).Stop(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Fatalf("stop: %v", err)
	}
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Errorf("the match rules %q are left", rules)
	}
}

type stubborn struct{ fakeShell }

func (*stubborn) Quit() {}

func TestStoppingAShellThatStaysFails(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	claim(t, conn)
	shellbustest.Serve(t, conn, NewDaemon(&stubborn{}).Export)
	ctx, cancel := context.WithCancel(t.Context())
	client := bus.Conn(t)
	done := make(chan error, 1)
	go func() { done <- NewClient(client).Stop(ctx) }()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("stop: %v, want it to end with its context", err)
	}
}

func TestOnlyStartStartsTheShell(t *testing.T) {
	service, started := dbustest.Unstartable(t, shellbus.Name)
	client := NewClient(dbustest.Start(t, service).Conn(t))
	for what, ask := range map[string]func(context.Context) error{"lock": client.Lock, "inspect": client.Inspect, "stop": client.Stop} {
		if err := ask(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("%s: %v, want %v", what, err, dbusx.ErrNotRunning)
		}
	}
	if started() {
		t.Error("a call started the shell")
	}
	if err := client.Start(t.Context()); err == nil {
		t.Error("a shell that does not start was started")
	}
	if !started() {
		t.Error("start did not start the shell")
	}
}

func TestStartLeavesARunningShellAsItIs(t *testing.T) {
	service, started := dbustest.Unstartable(t, shellbus.Name)
	for _, bus := range []*dbustest.Bus{dbustest.Start(t, service), dbustest.Start(t)} {
		conn := bus.Conn(t)
		shell := &fakeShell{conn: conn}
		shellbustest.Serve(t, conn, NewDaemon(shell).Export)
		if err := NewClient(bus.Conn(t)).Start(t.Context()); err != nil || started() || len(shell.asked.Load()) != 0 {
			t.Errorf("start: %v, started another %v, the shell was asked %q", err, started(), shell.asked.Load())
		}
	}
}

func TestASessionHasOneShell(t *testing.T) {
	bus := dbustest.Start(t)
	first := bus.Conn(t)
	claim(t, first)
	claim(t, first)
	if claimed, err := Claim(bus.Conn(t)); err != nil || claimed {
		t.Errorf("a second shell claimed the application id: %v, %v", claimed, err)
	}
}

func TestAReadBeforeTheStartIsAnsweredBeforeTheStartIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	daemon := NewDaemon(&fakeShell{})
	export := func(conn *dbus.Conn, iface dbusx.Interface) (func(), error) {
		return dbusx.Export(conn, Address.Path, iface)
	}
	wire, held := dbusxtest.ExportHolding(t, bus, conn, Address.Path, daemon.served(), string(Started), export)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { daemon.SetStarted(); return nil },
		func() bool { return daemon.started.Wire() },
		false, true)
}
