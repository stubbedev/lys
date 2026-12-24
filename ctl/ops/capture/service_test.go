package capture

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/recorderipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

// served is the screenshots and the recorder as lys-shell serves them, with
// a user who cancels when cancels is set.
type served struct {
	screenshotipc.Screenshots
	cancels bool
	status  dbustest.Var[recorderipc.Status]
	changed feed.Tick
}

func (s *served) answer(text string) (string, error) {
	if s.cancels {
		return "", dbusx.ErrCancelled
	}
	return text, nil
}

func (s *served) Capture(_ portaldialogs.Caller, shot screenshotipc.Shot) (string, error) {
	return s.answer("/p/" + string(shot.Mode) + shot.Target + ".png")
}

func (s *served) Read(_ portaldialogs.Caller, kind config.ScreenReading) (string, error) {
	return s.answer("a " + string(kind))
}

func (s *served) PickColorText(_ portaldialogs.Caller, pick screenshotipc.Pick) (string, error) {
	return s.answer(string(pick.Format))
}

func (s *served) Status() recorderipc.Status { return s.status.Load() }

func (s *served) set(state recorderipc.State, replay recorderipc.Replay) {
	s.status.Store(recorderipc.Status{State: state, Replay: replay})
	feed.Notify(&s.changed)
}

func (s *served) Watch(changed func()) func() {
	ticks, stop := s.changed.Subscribe()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		for range ticks {
			changed()
		}
	}()
	return func() { stop(); <-ended }
}

func (s *served) Start() (string, error) {
	file, err := s.answer("/v/a.mp4")
	if err == nil {
		s.set(recorderipc.Recording, recorderipc.ReplayOff)
	}
	return file, err
}

func (s *served) Stop() (string, error) {
	if s.Status().State == recorderipc.Idle {
		return "", dbusx.ErrNotFound.Errorf("nothing is recording")
	}
	s.set(recorderipc.Idle, recorderipc.ReplayOff)
	return "/v/a.mp4", nil
}

func (s *served) Pause() error  { return nil }
func (s *served) Resume() error { return nil }

func (s *served) StartReplay() error {
	s.set(s.Status().State, recorderipc.ReplayArmed)
	return nil
}

func (s *served) StopReplay() error {
	s.set(s.Status().State, recorderipc.ReplayOff)
	return nil
}

func (s *served) SaveReplay() (string, error) { return "/v/replay.mp4", nil }

func serve(t *testing.T) (*served, *dbus.Conn) {
	t.Helper()
	s := &served{}
	return s, serveAs(t, s)
}

// serveAs serves s, which is set up in full: its handlers read it on the
// bus's goroutines from here on.
func serveAs(t *testing.T, s *served) *dbus.Conn {
	t.Helper()
	conn := dbustest.SessionConn(t)
	s.status.Store(idle())
	shellbustest.Serve(t, conn, screenshotipc.NewDaemon(s).Export, recorderipc.NewDaemon(s).Export)
	return conn
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func run(connections *dial.Connections, args string) clitest.Outcome {
	return clitest.Run(Noun(connections), append([]string{"capture"}, strings.Fields(args)...)...)
}

func TestTheServiceOverScreenshot1AndRecorder1(t *testing.T) {
	dbustest.Session(t)
	serve(t)
	connections := connect(t)
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"region", done("/p/region.png\n")},
		{"output DP-1", done("/p/outputDP-1.png\n")},
		{"window 7", done("/p/windowlys-wm-7.png\n")},
		{"text", done("a text\n")},
		{"color -f hsl", done("hsl\n")},
		{"stop", failed(1, "stop", "the recorder: stop the recording: nothing is recording")},
		{"toggle", done("/v/a.mp4\n")},
		{"status", done("State\trecording\nFile\t\nRecorded\t0s\nReplay\toff\nReplay memory\t0 B\n")},
		{"toggle", done("/v/a.mp4\n")},
		{"replay on", done("on\n")},
		{"replay", done("on\n")},
		{"save-replay", done("/v/replay.mp4\n")},
		{"replay off", done("off\n")},
	} {
		if got := run(connections, tc.args); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
}

func TestWhatTheUserCancelsIsRefused(t *testing.T) {
	dbustest.Session(t)
	serveAs(t, &served{cancels: true})
	connections := connect(t)
	for _, args := range []string{"region", "text", "qr", "color", "start"} {
		if got := run(connections, args); got.Status != 4 || got.Out != "" || !strings.HasSuffix(got.Err, "cancelled\n") {
			t.Errorf("%s: %+v, want status 4", args, got)
		}
	}
}

func TestAWatchFollowsTheRecorderUntilTheShellLeaves(t *testing.T) {
	dbustest.Session(t)
	s, conn := serve(t)
	r, err := reached(connect(t)).recorder.Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var states []recorderipc.State
	for now, err := range r.Follow(t.Context()) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("ended with %v, want ErrNotRunning", err)
			}
			break
		}
		if len(states) != 0 && states[len(states)-1] == now.State {
			continue
		}
		states = append(states, now.State)
		if now.State == recorderipc.Idle {
			s.set(recorderipc.Recording, recorderipc.ReplayOff)
		} else {
			_ = conn.Close()
		}
	}
	if want := []recorderipc.State{recorderipc.Idle, recorderipc.Recording}; !slices.Equal(states, want) {
		t.Errorf("saw %q, want %q", states, want)
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, args := range append(everything(), "watch") {
		if got := run(connections, args); got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "is not running") {
			t.Errorf("%s: %+v, want status 3", args, got)
		}
	}
}

func TestAShellThatCapturesNothing(t *testing.T) {
	dbustest.Session(t)
	shellbustest.Serve(t, dbustest.SessionConn(t))
	connections := connect(t)
	for _, args := range append(everything(), "watch") {
		if got := run(connections, args); got.Status != 1 || got.Out != "" {
			t.Errorf("%s: %+v, want status 1", args, got)
		}
	}
}
