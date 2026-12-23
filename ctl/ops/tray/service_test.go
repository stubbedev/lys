package tray

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

// shown is the tray of a shell. Its steam cannot be activated.
type shown struct {
	changes feed.Tick
	items   dbustest.Var[[]trayipc.Item]
	invoked dbustest.Var[[]int32]
}

func (s *shown) Items() []trayipc.Item              { return s.items.Load() }
func (s *shown) Changes() (<-chan struct{}, func()) { return s.changes.Subscribe() }

func (s *shown) Activate(_ context.Context, id string) error {
	if id == steam.ID {
		return dbusx.ErrUnavailable.Errorf("tray item %q does not offer it", id)
	}
	return nil
}

func (s *shown) Menu(_ context.Context, id string) ([]trayipc.Entry, error) {
	if id != network.ID {
		return nil, dbusx.ErrUnavailable.Errorf("tray item %q has no menu", id)
	}
	return networkMenu(), nil
}

func (s *shown) Invoke(_ context.Context, _ string, entry int32) error {
	if entry == 7 {
		return dbusx.ErrUnavailable.Errorf("entry 7 cannot be chosen")
	}
	s.invoked.Update(func(ids []int32) []int32 { return append(ids, entry) })
	return nil
}

func serve(t *testing.T) (*shown, *dbus.Conn) {
	t.Helper()
	s := &shown{}
	s.items.Store([]trayipc.Item{network, steam})
	conn := dbustest.SessionConn(t)
	shellbustest.Serve(t, conn, func(conn *dbus.Conn) (func(), error) { return trayipc.Export(conn, s) })
	return s, conn
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func run(on *dial.Connections, args string) clitest.Outcome {
	return clitest.Run(Noun(on), append([]string{"tray"}, strings.Fields(args)...)...)
}

func TestTheServiceOverTray1(t *testing.T) {
	dbustest.Session(t)
	s, _ := serve(t)
	connections := connect(t)
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"list", done("nm-applet\tNetwork\tactive\tyes\tnm-signal-75\nsteam\tGames\tpassive\tno\t\n")},
		{"activate network", done("")},
		{"activate steam", failed(1, "activate", `the tray: activate the tray item: tray item "steam" does not offer it`)},
		{"menu nm-applet", done("1\tEnable Wi-Fi\tyes\n4\tVPN > Office\tyes\n6\tVPN > Home > Edit\tyes\n7\tEdit\tno\n8\t1\tyes\n")},
		{"menu steam", failed(1, "menu", `the tray: read the menu of the tray item: tray item "steam" has no menu`)},
		{"choose nm-applet Office", done("")},
		{"choose nm-applet 7", failed(1, "choose", "the tray: choose from the menu of the tray item: entry 7 cannot be chosen")},
	} {
		if got := run(connections, tc.args); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
	if got, want := s.invoked.Load(), []int32{4}; !slices.Equal(got, want) {
		t.Errorf("chose %v, want %v", got, want)
	}
}

func TestAWatchFollowsTheItemsUntilTheShellLeaves(t *testing.T) {
	dbustest.Session(t)
	s, shell := serve(t)
	c, err := onTray1(connect(t)).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []Change
	for change, err := range changes(c.Follow(t.Context())) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("the watch ended with %v, want ErrNotRunning", err)
			}
			break
		}
		switch got = append(got, change); len(got) {
		case 2:
			s.items.Store([]trayipc.Item{steam})
			feed.Notify(&s.changes)
		case 3:
			_ = shell.Close()
		}
	}
	if want := []Change{{Item: network}, {Item: steam}, {Item: network, Gone: true}}; !slices.Equal(got, want) {
		t.Errorf("watched %v, want %v", got, want)
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, args := range []string{"list", "activate steam", "menu steam", "choose steam 1", "watch"} {
		if got := run(connections, args); got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "the tray is not running") {
			t.Errorf("%s: %+v, want status 3", args, got)
		}
	}
}
