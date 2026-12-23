package bar

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/baripc"
)

// shown is the bars of a shell: one, on DP-1, and without a dashboard.
type shown struct{ asked dbustest.Var[[]string] }

func (s *shown) record(does, output string) error {
	if output != "" && output != desk.Name {
		return dbusx.ErrNotFound.Errorf("no bar on output %q", output)
	}
	s.asked.Update(func(asked []string) []string { return append(asked, does+" "+output) })
	return nil
}

func (s *shown) Show(output string) error   { return s.record("show", output) }
func (s *shown) Hide(output string) error   { return s.record("hide", output) }
func (s *shown) Toggle(output string) error { return s.record("toggle", output) }
func (s *shown) Reveal(output string) error { return s.record("reveal", output) }
func (s *shown) Focus(output string) error  { return s.record("focus", output) }

func (s *shown) ToggleDashboard(string) error {
	return dbusx.ErrUnavailable.Errorf("the bar has no dashboard")
}

func serve(t *testing.T) (*shown, *baripc.Daemon, *dbus.Conn) {
	t.Helper()
	s := &shown{}
	daemon := baripc.NewDaemon(s)
	daemon.SetOutputs([]baripc.Output{desk, laptop})
	conn := dbustest.SessionConn(t)
	shellbustest.Serve(t, conn, daemon.Export)
	return s, daemon, conn
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func run(on *dial.Connections, args string) clitest.Outcome {
	return clitest.Run(Noun(on), append([]string{"bar"}, strings.Fields(args)...)...)
}

func TestTheServiceOverBar1(t *testing.T) {
	dbustest.Session(t)
	s, _, _ := serve(t)
	connections := connect(t)
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"list", done("DP-1\tshown\neDP-1\thidden\n")},
		{"show", done("")},
		{"hide DP-1", done("")},
		{"toggle DP-1", done("")},
		{"reveal", done("")},
		{"focus", done("")},
		{"hide HDMI-1", failed(1, "hide", `the bar: no bar on output "HDMI-1"`)},
		{"dashboard", failed(1, "dashboard", "the bar: the bar has no dashboard")},
	} {
		if got := run(connections, tc.args); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
	if got, want := s.asked.Load(), []string{"show ", "hide DP-1", "toggle DP-1", "reveal ", "focus "}; !slices.Equal(got, want) {
		t.Errorf("the shell was asked to %q, want %q", got, want)
	}
}

func TestAWatchFollowsTheBarsUntilTheShellLeaves(t *testing.T) {
	dbustest.Session(t)
	_, daemon, shell := serve(t)
	c, err := onBar1(connect(t)).Dial(t.Context())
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
			daemon.SetOutputs([]baripc.Output{laptop})
		case 3:
			_ = shell.Close()
		}
	}
	if want := []Change{{Output: desk}, {Output: laptop}, {Output: desk, Gone: true}}; !slices.Equal(got, want) {
		t.Errorf("watched %v, want %v", got, want)
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, operation := range Noun(connections).Operations() {
		if got := run(connections, operation.Verb); got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "the bar is not running") {
			t.Errorf("%s: %+v, want status 3", operation.Verb, got)
		}
	}
}
