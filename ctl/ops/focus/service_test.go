package focus

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/focusipc"
)

// shellSessions is the shell's side of Focus1 with the profile Deep Work.
type shellSessions struct {
	session dbustest.Var[focusipc.Session]
	changes chan struct{}
}

func newShellSessions() *shellSessions { return &shellSessions{changes: make(chan struct{}, 8)} }

func (s *shellSessions) Start(profile string, ends time.Time) error {
	if profile != "" && profile != "Deep Work" {
		return dbusx.ErrNotFound.Errorf("no Focus profile is called %q", profile)
	}
	started := time.Now()
	if !ends.After(started) {
		return dbusx.ErrInvalidArgs.Errorf("a Focus session ending at a time that has passed")
	}
	s.session.Store(focusipc.Session{Running: true, Profile: "Deep Work", Started: started, Ends: ends})
	s.changes <- struct{}{}
	return nil
}

func (s *shellSessions) End() bool {
	ran := s.Current().Running
	s.session.Store(focusipc.Session{})
	s.changes <- struct{}{}
	return ran
}

func (s *shellSessions) Current() focusipc.Session { return s.session.Load() }

func (s *shellSessions) Changes() (<-chan struct{}, func()) {
	return s.changes, func() { close(s.changes) }
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func TestTheServiceOverFocus1(t *testing.T) {
	dbustest.Session(t)
	shell := newShellSessions()
	shellbustest.Serve(t, dbustest.SessionConn(t), focusipc.NewDaemon(shell, []string{"Deep Work"}).Export)
	connections := connect(t)
	run := func(args ...string) clitest.Outcome {
		return clitest.Run(Noun(connections), append([]string{"focus"}, args...)...)
	}
	if got := run("list"); got != done("*\tDeep Work\n") {
		t.Errorf("list: %+v", got)
	}
	if got := run("stop"); got != done("no Focus session was running\n") {
		t.Errorf("stop with none running: %+v", got)
	}
	if got := run("start", "--for", "2h"); got.Status != 0 || !strings.HasPrefix(got.Out, "on\tDeep Work\t") {
		t.Errorf("start: %+v", got)
	}
	lasting := shell.Current()
	if length := lasting.Ends.Sub(lasting.Started); length <= 119*time.Minute || length > 2*time.Hour {
		t.Errorf("a session of two hours lasts %v", length)
	}
	for _, refused := range []struct {
		args   []string
		status op.Kind
		why    string
	}{
		{[]string{"start", "Nap"}, op.Failed, `no Focus profile is called "Nap"`},
		{[]string{"start", "--for", "-5m"}, op.Misused, "a time that has passed"},
	} {
		if got := run(refused.args...); got.Status != int(refused.status) || got.Out != "" || !strings.Contains(got.Err, refused.why) {
			t.Errorf("%q: %+v, want status %d and %q", refused.args, got, refused.status, refused.why)
		}
	}
	if shell.Current() != lasting {
		t.Error("a refused start changed the session that runs")
	}
	if got := run("stop"); got != done("off\n") || shell.Current().Running {
		t.Errorf("stop: %+v, and the session is %+v", got, shell.Current())
	}
}

func TestAWatchFollowsTheSessionUntilTheShellLeaves(t *testing.T) {
	dbustest.Session(t)
	shell, conn := newShellSessions(), dbustest.SessionConn(t)
	shellbustest.Serve(t, conn, focusipc.NewDaemon(shell, nil).Export)
	f, err := onFocus1(connect(t)).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var ran []bool
	for now, err := range f.Follow(t.Context()) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("the watch ended with %v, want ErrNotRunning", err)
			}
			break
		}
		ran = append(ran, now.Running)
		if len(ran) > 1 {
			_ = conn.Close()
		} else if err := shell.Start("", time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if len(ran) != 2 || ran[0] || !ran[1] {
		t.Errorf("watched %v, want none and then a session", ran)
	}
}

func TestAShellThatIsNotRunningIsToldFromOneWithoutFocusSessions(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	requireAll := func(status op.Kind, why string) {
		t.Helper()
		for _, operation := range Noun(connections).Operations() {
			got := clitest.Run(Noun(connections), operation.Path()...)
			if got.Status != int(status) || got.Out != "" || !strings.Contains(got.Err, why) {
				t.Errorf("%s: %+v, want status %d and %q", operation.Verb, got, status, why)
			}
		}
	}
	requireAll(op.NotRunning, "the Focus service is not running (lys-shell provides it)")
	shellbustest.Own(t, dbustest.SessionConn(t))
	requireAll(op.Failed, "the Focus service: ")
}
