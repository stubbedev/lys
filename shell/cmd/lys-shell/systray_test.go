package main

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

type fakeTray struct {
	trayipc.Tray
	items     []trayipc.Item
	activated dbustest.Var[[]string]
}

func (f *fakeTray) Items() []trayipc.Item { return f.items }

func (*fakeTray) Changes() (<-chan struct{}, func()) {
	ticks := make(chan struct{})
	return ticks, func() { close(ticks) }
}

func (f *fakeTray) Activate(_ context.Context, id string) error {
	if !slices.ContainsFunc(f.items, func(it trayipc.Item) bool { return it.ID == id }) {
		return fmt.Errorf("tray item %q: %w", id, dbusx.ErrNotFound)
	}
	f.activated.Update(func(ids []string) []string { return append(ids, id) })
	return nil
}

func serveTray(t *testing.T, items ...trayipc.Item) *fakeTray {
	t.Helper()
	tray := &fakeTray{items: items}
	shellbustest.Serve(t, dbustest.SessionConn(t), func(conn *dbus.Conn) (func(), error) { return trayipc.Export(conn, tray) })
	return tray
}

func TestSystrayCommands(t *testing.T) {
	dbustest.Session(t)
	tray := serveTray(t,
		trayipc.Item{ID: "nm-applet", Title: "Network", Icon: "nm-signal-75", Status: trayipc.Active},
		trayipc.Item{ID: "steam", Title: "steam", Status: trayipc.Passive},
	)
	stdout, stderr, code := runCaptured(t, false, "systray", "list")
	want := "System tray items:\n  nm-applet \"Network\" (nm-signal-75) [active]\n  steam [passive]\n"
	if code != 0 || stdout != want {
		t.Errorf("list: code %d %q %q", code, stdout, stderr)
	}
	stdout, _, _ = runCaptured(t, false, "systray", "status")
	if stdout != "Tray items: 2\n" {
		t.Errorf("status: %q", stdout)
	}
	stdout, _, code = runCaptured(t, false, "systray", "activate", "steam")
	if code != 0 || stdout != "Activated: steam\n" || !slices.Equal(tray.activated.Load(), []string{"steam"}) {
		t.Errorf("activate: code %d %q %v", code, stdout, tray.activated.Load())
	}
}

func TestSystrayErrors(t *testing.T) {
	dbustest.Session(t)
	if _, stderr, code := runCaptured(t, false, "systray", "list"); code != 1 || stderr != "Error: System tray service not running. Start lys-shell shell first.\n" {
		t.Errorf("not running: code %d %q", code, stderr)
	}
	serveTray(t)
	if stdout, _, code := runCaptured(t, false, "systray", "list"); code != 0 || stdout != "No system tray items\n" {
		t.Errorf("empty: code %d %q", code, stdout)
	}
	if _, stderr, code := runCaptured(t, false, "systray", "activate", "ghost"); code != 1 || stderr != "Error: Failed to activate tray item: tray item \"ghost\": not found\n" {
		t.Errorf("unknown id: code %d %q", code, stderr)
	}
}
