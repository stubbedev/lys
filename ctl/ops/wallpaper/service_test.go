package wallpaper

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/service/wallpaper/extract"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	shellwallpaper "github.com/stubbedev/lys/shell/service/wallpaper"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
)

// serve is a shell with DP-1 and DP-2, by its connection.
func serve(t *testing.T) (*shellwallpaper.Service, *dbus.Conn) {
	t.Helper()
	conn := dbustest.SessionConn(t)
	svc := shellwallpaper.New(shellwallpaper.Options{Extractor: extract.Config{Tool: extract.None}})
	svc.AddOutput("DP-1")
	svc.AddOutput("DP-2")
	shellbustest.Serve(t, conn, wallpaperipc.NewDaemon(svc).Export)
	return svc, conn
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

// TestTheServiceOverWallpaper1 holds the adapter to the wallpaper service
// itself.
func TestTheServiceOverWallpaper1(t *testing.T) {
	dbustest.Session(t)
	serve(t)
	connections := connect(t)
	dir := t.TempDir()
	for _, name := range []string{"a.png", "b.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const still = "Cycling\tno\nDirectory\t\nEvery\t\nOrder\t\nColors from\tdefault\n"
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"set DIR/b.png -o DP-2 --fit center", done("")},
		{"status", done("DP-1\tfill\tnone set\nDP-2\tcenter\tDIR/b.png\n" + still)},
		{"set DIR/b.png -o DP-9", failed(1, "set", `the wallpaper service: no output is called "DP-9"`)},
		{"set DIR/c.png", failed(1, "set", "the wallpaper service: image not found: DIR/c.png")},
		{"next", failed(1, "next", "the wallpaper service: no wallpapers are cycling")},
		{"cycle DIR --every 0s", failed(2, "cycle", "the wallpapers cannot change every 0 seconds\nRun 'lysctl wallpaper cycle --help' for how to use it.")},
		{"cycle DIR --every 1.5s", failed(2, "cycle", "the interval 1.5s is not a number of whole seconds: invalid argument\nRun 'lysctl wallpaper cycle --help' for how to use it.")},
		{"cycle DIR --every 1h", done("")},
		{"next", done("")},
		{"fit fill", done("")},
		{"theming DP-2", done("DP-2\n")},
		{"status", done("DP-1\tfill\tDIR/b.png\nDP-2\tfill\tDIR/b.png\nCycling\tyes\nDirectory\tDIR\nEvery\t1h0m0s\nOrder\tsequential\nColors from\tDP-2\n")},
		{"previous", done("")},
		{"stop", done("")},
		{"theming default", done("default\n")},
		{"theming DP-9", failed(1, "theming", `the wallpaper service: no output is called "DP-9"`)},
		{"extract-colors", done("")},
		{"status", done("DP-1\tfill\tDIR/a.png\nDP-2\tfill\tDIR/a.png\n" + still)},
	} {
		got := clitest.Run(Noun(connections), append([]string{"wallpaper"}, strings.Fields(strings.ReplaceAll(tc.args, "DIR", dir))...)...)
		got.Out, got.Err = strings.ReplaceAll(got.Out, dir, "DIR"), strings.ReplaceAll(got.Err, dir, "DIR")
		if got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
}

func TestAWatchFollowsTheWallpapersUntilTheShellLeaves(t *testing.T) {
	dbustest.Session(t)
	svc, shell := serve(t)
	w, err := onWallpaper1(connect(t)).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for state, err := range w.Follow(t.Context()) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("the watch ended with %v, want ErrNotRunning", err)
			}
			break
		}
		seen++
		if seen == 1 {
			svc.RemoveOutput("DP-1")
			continue
		}
		if len(state.Outputs) != 1 || state.Outputs[0].Name != "DP-2" {
			t.Errorf("watched %+v after DP-1 left", state)
		}
		_ = shell.Close()
	}
	if seen != 2 {
		t.Errorf("watched %d states, want 2", seen)
	}
}

func TestOnlyAChangeStartsAStoppedShell(t *testing.T) {
	service, started := dbustest.Unstartable(t, wallpaperipc.Address.Name)
	dbustest.Start(t, service).UseAsSessionBus(t)
	connections := connect(t)
	for _, args := range [][]string{{"status"}, {"theming"}, {"watch"}} {
		got := clitest.Run(Noun(connections), append([]string{"wallpaper"}, args...)...)
		if got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "the wallpaper service is not running") {
			t.Errorf("%q: %+v, want status 3", args, got)
		}
	}
	if started() {
		t.Fatal("asking for the wallpapers started the shell")
	}
	if got := clitest.Run(Noun(connections), "wallpaper", "next"); got.Status == 0 {
		t.Errorf("next with a shell that cannot start: %+v", got)
	}
	if !started() {
		t.Error("a change did not start the shell")
	}
}
