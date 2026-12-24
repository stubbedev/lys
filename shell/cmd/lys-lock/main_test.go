package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

func runCaptured(args ...string) (stdout, stderr string, code int) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return out.String(), errOut.String(), code
}

// noSession points the session at sockets that do not exist, so a run
// that connected would fail instead of printing.
func noSession(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(xdg.RuntimeDirEnv, dir)
	t.Setenv(wldisplay.Env, "no-such-wayland")
	t.Setenv(dbusx.SessionBusEnv, "unix:path="+dir+"/no-such-bus")
}

// -h, --help and --version print and exit 0 without the session.
func TestHelpAndVersionNeedNoSession(t *testing.T) {
	noSession(t)
	for _, tc := range []struct{ arg, want string }{
		{"-h", usage},
		{"--help", usage},
		{"--version", "lys-lock " + buildinfo.Version() + "\n"},
	} {
		stdout, stderr, code := runCaptured(tc.arg)
		if code != 0 || stderr != "" || stdout != tc.want {
			t.Errorf("lys-lock %s: code %d stderr %q stdout\n%s\nwant\n%s", tc.arg, code, stderr, stdout, tc.want)
		}
	}
}

// An argument the command does not take is a usage error, exit 2,
// before anything connects.
func TestUnknownArgumentIsAUsageError(t *testing.T) {
	noSession(t)
	stdout, stderr, code := runCaptured("--bogus")
	if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "lys-lock: unexpected arguments [\"--bogus\"]\n") {
		t.Errorf("lys-lock --bogus: code %d stdout %q stderr %q", code, stdout, stderr)
	}
}

type lockOnly struct{ err error }

func (l lockOnly) Lock(context.Context) error { return l.err }

func (lockOnly) Quit() {}

func (lockOnly) Inspect() {}

// A lock the shell refuses exits 1 and never claims the session is locked.
func TestTheExitStatusTellsALockFromARefusal(t *testing.T) {
	for _, tc := range []struct {
		name           string
		err            error
		code           int
		stdout, stderr string
	}{
		{"enabled", nil, 0, "Session locked\n", ""},
		{"disabled", lockclient.ErrDisabled, 1, "", "lys-lock: lock the session: " + lockclient.ErrDisabled.Error() + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dbustest.Session(t)
			shellbustest.Serve(t, dbustest.SessionConn(t), shellipc.NewDaemon(lockOnly{tc.err}).Export)
			if stdout, stderr, code := runCaptured(); code != tc.code || stdout != tc.stdout || stderr != tc.stderr {
				t.Errorf("lys-lock: code %d stdout %q stderr %q, want %d %q %q", code, stdout, stderr, tc.code, tc.stdout, tc.stderr)
			}
		})
	}
}

func TestWithoutABusOrAShellNothingIsLocked(t *testing.T) {
	for name, session := range map[string]func(*testing.T){
		"no bus":   noSession,
		"no shell": func(t *testing.T) { dbustest.Session(t) },
	} {
		t.Run(name, func(t *testing.T) {
			session(t)
			stdout, stderr, code := runCaptured()
			if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "lys-lock: lock the session: ") {
				t.Errorf("code %d stdout %q stderr %q", code, stdout, stderr)
			}
		})
	}
}
