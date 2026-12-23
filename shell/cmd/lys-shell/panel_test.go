package main

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/baripc"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

// fakeShell is the running shell until it is asked to quit.
type fakeShell struct {
	conn    *dbus.Conn
	lockErr error
}

func (s fakeShell) Lock(context.Context) error { return s.lockErr }

func (fakeShell) Inspect() {}

func (s fakeShell) Quit() { _ = s.conn.Close() }

func serveFakeShell(t *testing.T) {
	t.Helper()
	serveFakeShellLocking(t, nil)
}

func serveFakeShellLocking(t *testing.T, lockErr error) {
	t.Helper()
	conn := dbustest.SessionConn(t)
	if claimed, err := shellipc.Claim(conn); err != nil || !claimed {
		t.Fatalf("claim the application id: %v %v", claimed, err)
	}
	shellbustest.Serve(t, conn, shellipc.NewDaemon(fakeShell{conn: conn, lockErr: lockErr}).Export)
}

// fakeBars has bars on DP-1 and DP-2, and a dashboard on DP-2.
type fakeBars struct{ asked dbustest.Var[[]string] }

func (b *fakeBars) ask(what, output string) error {
	if output != "" && output != "DP-1" && output != "DP-2" {
		return dbusx.ErrNotFound.Errorf("no output %q has a bar", output)
	}
	b.asked.Update(func(asked []string) []string { return append(asked, what+" "+output) })
	return nil
}

func (b *fakeBars) Show(output string) error { return b.ask("show", output) }

func (b *fakeBars) Hide(output string) error { return b.ask("hide", output) }

func (b *fakeBars) Toggle(output string) error { return b.ask("toggle", output) }

func (b *fakeBars) Reveal(output string) error { return b.ask("reveal", output) }

func (b *fakeBars) Focus(output string) error { return b.ask("focus", output) }

func (b *fakeBars) ToggleDashboard(output string) error {
	if output == "DP-1" {
		return dbusx.ErrUnavailable.Errorf("no dashboard module in the bar on DP-1")
	}
	return b.ask("dashboard", output)
}

func TestPanelBarCommands(t *testing.T) {
	dbustest.Session(t)
	verbs := []string{"hide", "show", "toggle", "reveal", "dashboard", "focus"}
	for _, verb := range verbs {
		runSteps(t, []step{{[]string{"panel", verb}, "Error: Shell service not running. Start lys-shell shell first.\n"}})
	}
	bars := &fakeBars{}
	shellbustest.Serve(t, dbustest.SessionConn(t), baripc.NewDaemon(bars).Export)
	runSteps(t, []step{
		{[]string{"panel", "hide"}, "All bars hidden\n"},
		{[]string{"panel", "hide", "DP-1"}, "Bar hidden on DP-1\n"},
		{[]string{"panel", "show"}, "All bars shown\n"},
		{[]string{"panel", "show", "DP-2"}, "Bar shown on DP-2\n"},
		{[]string{"panel", "toggle"}, "All bars toggled\n"},
		{[]string{"panel", "toggle", "DP-2"}, "Bar toggled on DP-2\n"},
		{[]string{"panel", "reveal"}, "All bars revealed\n"},
		{[]string{"panel", "reveal", "DP-2"}, "Bar revealed on DP-2\n"},
		{[]string{"panel", "dashboard"}, ""},
		{[]string{"panel", "dashboard", "DP-2"}, ""},
		{[]string{"panel", "dashboard", "DP-1"}, "Error: Failed to toggle dashboard: no dashboard module in the bar on DP-1\n"},
		{[]string{"panel", "focus"}, ""},
		{[]string{"panel", "focus", "DP-2"}, ""},
	})
	want := []string{
		"hide ", "hide DP-1", "show ", "show DP-2", "toggle ", "toggle DP-2", "reveal ", "reveal DP-2",
		"dashboard ", "dashboard DP-2", "focus ", "focus DP-2",
	}
	if got := bars.asked.Load(); !slices.Equal(got, want) {
		t.Errorf("the bars were asked to %q, want %q", got, want)
	}
	for _, verb := range verbs {
		if _, stderr, code := runCaptured(t, false, "panel", verb, "NOPE"); code != 1 || !strings.Contains(stderr, `no output "NOPE" has a bar`) {
			t.Errorf("%s on an unknown output: %d %q", verb, code, stderr)
		}
	}
}

func TestPanelLifecycleCommands(t *testing.T) {
	dbustest.Session(t)
	if stdout, _, code := runCaptured(t, false, "panel", "status"); code != 0 || stdout != "Panel is not running\n" {
		t.Errorf("status down: %d %q", code, stdout)
	}
	for _, cmd := range []string{"stop", "inspect"} {
		if _, stderr, code := runCaptured(t, false, "panel", cmd); code != 1 || stderr != "Error: Panel is not running\n" {
			t.Errorf("%s down: %d %q", cmd, code, stderr)
		}
	}

	serveFakeShell(t)
	if stdout, _, _ := runCaptured(t, false, "panel", "status"); stdout != "Panel is running\n" {
		t.Errorf("status up: %q", stdout)
	}
	if stdout, _, code := runCaptured(t, false, "panel", "start"); code != 0 || stdout != "Panel is already running\n" {
		t.Errorf("start while running: %d %q", code, stdout)
	}
	if stdout, stderr, code := runCaptured(t, false, "panel", "inspect"); code != 0 || stdout != "Inspector opened\n" {
		t.Errorf("inspect: %d %q %q", code, stdout, stderr)
	}
	if stdout, stderr, code := runCaptured(t, false, "panel", "stop"); code != 0 || stdout != "Panel stopped\n" {
		t.Errorf("stop: %d %q %q", code, stdout, stderr)
	}
	if stdout, _, _ := runCaptured(t, false, "panel", "status"); stdout != "Panel is not running\n" {
		t.Errorf("status after stop: %q", stdout)
	}
}

func TestShellRefusesASecondInstance(t *testing.T) {
	dbustest.Session(t)
	started := 0
	start := func(*dbus.Conn) error { started++; return nil }
	var stderr bytes.Buffer
	if err := runShell(&stderr, start); err != nil || started != 1 || stderr.Len() != 0 {
		t.Fatalf("first shell: %v started=%d %q", err, started, stderr.String())
	}
	serveFakeShell(t)
	if err := runShell(&stderr, start); err != nil || started != 1 || stderr.String() != "lys-shell shell is already running\n" {
		t.Fatalf("second shell: %v started=%d %q", err, started, stderr.String())
	}
	// A start failure is the shell's error.
	stderr.Reset()
	dbustest.Session(t)
	if err := runShell(&stderr, func(*dbus.Conn) error { return errors.New("no output") }); err == nil {
		t.Error("start error swallowed")
	}
}
