package idle

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
)

// serve is the shell with the idle inhibition, by its state and its
// connection.
func serve(t *testing.T) (*idleinhibit.State, *dbus.Conn) {
	t.Helper()
	conn := dbustest.SessionConn(t)
	state := idleinhibit.NewState(fakeclock.New(), newFakeInhibition().now.Duration)
	shellbustest.Serve(t, conn, idleinhibit.NewDaemon(state).Export)
	return state, conn
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

// TestTheServiceOverIdleInhibit1 holds the adapter to the shell's idle
// inhibition itself.
func TestTheServiceOverIdleInhibit1(t *testing.T) {
	dbustest.Session(t)
	state, _ := serve(t)
	state.AddHold(idleinhibit.Hold{Owner: ":1.99", App: "VLC", Reason: "Film"})
	connections := connect(t)
	for _, step := range []struct{ args, want string }{
		{"on", "on\t30m0s\n"},
		{"duration", "30m0s\n"},
		{"toggle", "off\n"},
		{"duration 45m", "45m0s\n"},
		{"toggle", "on\t45m0s\n"},
		{"off", "off\n"},
		{"on forever", "on\tforever\n"},
		{"status", "Kept awake\ton\nEnds\tforever\nRemaining\t\nDuration\t45m0s\nApps\tVLC\n"},
		{"holds", "VLC\tFilm\t1\n"},
	} {
		if got := clitest.Run(Noun(connections), append([]string{"idle"}, strings.Fields(step.args)...)...); got != done(step.want) {
			t.Errorf("%s: got %+v, want %q", step.args, got, step.want)
		}
	}
	if !state.Active() {
		t.Error("the shell lets the desktop go idle after the last on")
	}
}

func TestAWatchFollowsTheInhibitionUntilTheShellLeaves(t *testing.T) {
	dbustest.Session(t)
	state, shell := serve(t)
	i, err := onIdleInhibit1(connect(t)).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var awake []bool
	for now, err := range i.Follow(t.Context()) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("the watch ended with %v, want ErrNotRunning", err)
			}
			break
		}
		awake = append(awake, now.Active)
		if len(awake) == 1 {
			state.Enable(newFakeInhibition().now.Duration)
		} else {
			_ = shell.Close()
		}
	}
	if len(awake) != 2 || awake[0] || !awake[1] {
		t.Errorf("watched %v, want off and then on", awake)
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, operation := range Noun(connections).Operations() {
		got := clitest.Run(Noun(connections), operation.Path()...)
		if got.Status != int(op.NotRunning) || got.Out != "" || !strings.Contains(got.Err, "the idle inhibition is not running (lys-shell provides it)") {
			t.Errorf("%s: %+v, want status %d", operation.Verb, got, op.NotRunning)
		}
	}
}
