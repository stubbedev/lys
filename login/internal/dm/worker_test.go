package dm

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/posixsh"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/uaccess"
	"github.com/stubbedev/lys/lib/userdb"
	"github.com/stubbedev/lys/lib/userdb/userdbtest"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestStopGroupStopsTheCompositorBeforeItsClients(t *testing.T) {
	dir := t.TempDir()
	childPid, verdict := filepath.Join(dir, "child"), filepath.Join(dir, "verdict")
	script := `trap 'if kill -0 "$(cat "$1")" 2>/dev/null; then echo alive; else echo gone; fi > "$2"; exit 0' TERM; sleep 30 & echo $! > "$1"; wait`
	cmd := exec.Command("sh", "-c", script, "compositor", childPid, verdict)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	var child int
	waittest.Until(t, func() bool {
		if b, err := os.ReadFile(childPid); err == nil {
			child, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
		return child != 0
	}, "the stand-in compositor to start its client")
	if err := stopGroup("the test", cmd, exited); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(verdict); err != nil || strings.TrimSpace(string(b)) != "alive" {
		t.Fatalf("the client was %q when the compositor got SIGTERM (%v), want still alive", b, err)
	}
	waittest.Until(t, func() bool { return syscall.Kill(child, 0) != nil }, "the compositor's client to end with the stopped group")
}

func TestALoginRegistersTheTypeOfTheSessionItStarts(t *testing.T) {
	o := WorkerOptions{VT: 7}
	for _, sessionType := range []string{"wayland", "x11"} {
		got, err := o.loginEnv([]string{posixlocale.LangEnv + "=C", logind.SessionTypeEnv + "=" + sessionType})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{logind.SessionTypeEnv + "=" + sessionType, "XDG_SESSION_CLASS=user", "XDG_SEAT=" + uaccess.DefaultSeat, "XDG_VTNR=7"}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", sessionType, got, want)
		}
	}
}

func TestTheLastSessionTypeInAStartRequestWins(t *testing.T) {
	got, err := WorkerOptions{VT: 1}.loginEnv([]string{logind.SessionTypeEnv + "=wayland", logind.SessionTypeEnv + "=x11"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, logind.SessionTypeEnv+"=x11") {
		t.Errorf("%q takes the first type, not the --env override after it", got)
	}
}

func TestAStartRequestWithoutASessionTypeIsRefused(t *testing.T) {
	if _, err := (WorkerOptions{VT: 1}).loginEnv([]string{posixlocale.LangEnv + "=C"}); err == nil || !strings.Contains(err.Error(), logind.SessionTypeEnv) {
		t.Fatalf("err = %v", err)
	}
}

func TestAnAccountIsItsUserRecordWithItsGroups(t *testing.T) {
	o := WorkerOptions{UserDB: userdbtest.Serve(t, userdbtest.DB{
		Users:       []userdb.User{{Name: "carol", UID: 70001, GID: 100, Home: "/home/carol", Shell: "/bin/zsh"}, {Name: "dave", UID: 70002, GID: 70002, Home: "/home/dave"}},
		Groups:      []userdb.Group{{Name: "users", GID: 100}, {Name: "wheel", GID: 1}, {Name: "video", GID: 26}},
		Memberships: map[string][]string{"carol": {"wheel", "users", "video"}},
	})}
	a, err := o.lookupAccount("carol")
	want := account{name: "carol", home: "/home/carol", shell: "/bin/zsh", uid: 70001, gid: 100, groups: []uint32{100, 1, 26}}
	if err != nil || !reflect.DeepEqual(a, want) {
		t.Errorf("carol = %+v, %v; want %+v", a, err, want)
	}
	a, err = o.lookupAccount("dave")
	want = account{name: "dave", home: "/home/dave", shell: posixsh.Path, uid: 70002, gid: 70002, groups: []uint32{70002}}
	if err != nil || !reflect.DeepEqual(a, want) {
		t.Errorf("dave = %+v, %v; want %+v, the default shell and only his primary group", a, err, want)
	}
}

func TestAnAccountThatCannotBeResolvedIsRefused(t *testing.T) {
	o := WorkerOptions{UserDB: userdbtest.Serve(t, userdbtest.DB{
		Users:       []userdb.User{{Name: "carol", UID: 70001, GID: 70001, Home: "/home/carol"}, {Name: "homeless", UID: 70003, GID: 70003}},
		Memberships: map[string][]string{"carol": {"gone"}},
	})}
	for name, want := range map[string]string{
		"mallory":  string(userdb.NoRecordFound),
		"homeless": "no home directory",
		"carol":    "carol's group gone",
	} {
		if a, err := o.lookupAccount(name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %+v, %v; want an error with %q", name, a, err, want)
		}
	}
}

func TestAnAccountWithoutTheUserDatabaseIsRefused(t *testing.T) {
	path := userdbtest.Missing(t)
	if a, err := (WorkerOptions{UserDB: path}).lookupAccount("carol"); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("lookupAccount = %+v, %v; want an error naming %s", a, err, path)
	}
}

const workerSession logind.SessionID = "42"

// watchedSession is a fake logind with workerSession, the manager a
// worker waits on, and the activations it watches from before PAM opens
// the session.
func watchedSession(t *testing.T) (*logindtest.Logind, logind.Manager, *logind.Activations) {
	t.Helper()
	fake := logindtest.Start(t, logindtest.Config{Own: workerSession})
	m := logind.NewManager(fake.Bus.Conn(t))
	activations, err := m.WatchActivations(t.Context())
	if err != nil {
		t.Fatalf("WatchActivations: %v", err)
	}
	t.Cleanup(func() { _ = activations.Stop() })
	return fake, m, activations
}

func TestTheCompositorWaitsUntilItsSessionIsActive(t *testing.T) {
	fake, m, activations := watchedSession(t)
	if !fake.SetActive(t, workerSession, false) {
		t.FailNow()
	}
	done := make(chan error, 1)
	go func() {
		done <- (&activeWatch{m: m, activations: activations}).awaitActive(t.Context(), workerSession, time.Hour)
	}()
	fake.SetActive(t, workerSession, true)
	if err := waittest.For(t, done, "the wait to end once the session is active"); err != nil {
		t.Fatalf("awaitActive = %v, want nil once the session is active", err)
	}
}

// logind answers Active true for the seat's new foreground session
// before udev has granted it the seat's devices, and announces it
// active only once udev has: a compositor started on the answer found
// /dev/udmabuf still closed to it.
func TestTheCompositorWaitsForLogindToAnnounceItsSessionActive(t *testing.T) {
	fake, m, activations := watchedSession(t)
	err := (&activeWatch{m: m, activations: activations}).awaitActive(t.Context(), workerSession, 50*time.Millisecond)
	want := "logind session 42 was not announced active within 50ms: it is active"
	if err == nil || err.Error() != want {
		t.Fatalf("awaitActive before logind announced the session active = %v, want %q", err, want)
	}
	done := make(chan error, 1)
	go func() {
		done <- (&activeWatch{m: m, activations: activations}).awaitActive(t.Context(), workerSession, time.Hour)
	}()
	fake.AnnounceProperty(t, workerSession, "Active", true)
	if err := waittest.For(t, done, "the wait to end once logind announces the session active"); err != nil {
		t.Fatalf("awaitActive = %v, want nil once the session is announced active", err)
	}
}

func TestASessionThatNeverBecomesActiveFailsNamingItsState(t *testing.T) {
	fake, m, activations := watchedSession(t)
	if !fake.SetActive(t, workerSession, false) {
		t.FailNow()
	}
	err := (&activeWatch{m: m, activations: activations}).awaitActive(t.Context(), workerSession, 50*time.Millisecond)
	want := "logind session 42 was not announced active within 50ms: it is online"
	if err == nil || err.Error() != want {
		t.Fatalf("awaitActive = %v, want %q", err, want)
	}
}

func TestAWaitForAnUnknownSessionFails(t *testing.T) {
	_, m, activations := watchedSession(t)
	err := (&activeWatch{m: m, activations: activations}).awaitActive(t.Context(), "9", time.Hour)
	if derr, ok := errors.AsType[dbus.Error](err); !ok || derr.Name != logind.ErrNoSuchSession {
		t.Fatalf("awaitActive of an unknown session = %v, want logind's %s", err, logind.ErrNoSuchSession)
	}
}

func TestTheOpenedSessionIsTheOnePAMNames(t *testing.T) {
	got, err := openedSession([]string{logind.SessionIDEnv + "=3", posixlocale.LangEnv + "=C", logind.SessionIDEnv + "=42"})
	if err != nil || got != workerSession {
		t.Errorf("openedSession = %q, %v; want %q, the last XDG_SESSION_ID", got, err, workerSession)
	}
	if got, err := openedSession([]string{posixlocale.LangEnv + "=C"}); err == nil || !strings.Contains(err.Error(), logind.SessionIDEnv) {
		t.Errorf("openedSession without XDG_SESSION_ID = %q, %v; want an error naming it", got, err)
	}
}

// The splash's leave fade is slow and the greeter's PAM open needs none of it,
// so the worker starts the fade and returns a wait for its answer: this pins
// that the wait is the fade's, and that nothing else is waited for twice.
func TestTheGreeterWorkerStartsTheSplashLeavingAndWaitsForIt(t *testing.T) {
	dir := t.TempDir()
	answered := filepath.Join(dir, "answered")
	splash := filepath.Join(dir, "lys-splash")
	script := "#!/bin/sh\necho \"$@\" > " + filepath.Join(dir, "args") + "\nsleep 0.2\ntouch " + answered + "\n"
	if err := os.WriteFile(splash, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	o := WorkerOptions{Splash: splash}
	before := time.Now()
	began, left := o.leaveSplash()
	if began.Before(before) || began.After(time.Now()) {
		t.Errorf("the fade began at %v, want the moment leaveSplash started it", began)
	}
	// The fade runs while the caller does its own work.
	if _, err := os.Stat(answered); err == nil {
		t.Fatal("the splash was already gone when leaveSplash returned: the fade did not run beside the caller")
	}
	if err := left(); err != nil {
		t.Fatalf("waiting for the splash = %v", err)
	}
	if _, err := os.Stat(answered); err != nil {
		t.Fatalf("the wait returned before the splash answered: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "args")); err != nil || strings.TrimSpace(string(got)) != "deactivate" {
		t.Errorf("the splash ran with %q, %v; want deactivate", got, err)
	}
}

func TestAGreeterWorkerWithoutASplashWaitsForNothing(t *testing.T) {
	began, left := (WorkerOptions{}).leaveSplash()
	if !began.IsZero() {
		t.Errorf("with no splash a fade began at %v, want none", began)
	}
	if err := left(); err != nil {
		t.Errorf("leaving no splash = %v, want nothing", err)
	}
}

// A machine whose splash is gone from the disk still logs in: the compositor
// draws what the splash would have.
func TestASplashThatIsNotThereLeavesTheScreenAnyway(t *testing.T) {
	o := WorkerOptions{Splash: filepath.Join(t.TempDir(), "lys-splash")}
	_, left := o.leaveSplash()
	if err := left(); err != nil {
		t.Errorf("leaving a splash that is not there = %v, want it logged and left", err)
	}
}

func TestASplashThatRefusesIsLoggedAndLeft(t *testing.T) {
	dir := t.TempDir()
	splash := filepath.Join(dir, "lys-splash")
	if err := os.WriteFile(splash, []byte("#!/bin/sh\necho 'no daemon' >&2\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, left := (WorkerOptions{Splash: splash}).leaveSplash()
	if err := left(); err != nil {
		t.Errorf("leaving a refusing splash = %v, want the login to go on", err)
	}
}

// The session's PAM open waits for the daemon's open, which comes only once
// the greeter's PAM session is closed; a cancel in its place ends the login,
// and anything else is a daemon this worker does not understand.
func TestASessionOpensOnlyWhenTheDaemonSaysSo(t *testing.T) {
	requests := func(in ...incoming) <-chan incoming {
		ch := make(chan incoming, len(in))
		for _, i := range in {
			ch <- i
		}
		close(ch)
		return ch
	}
	if open, err := awaitOpen(requests(incoming{req: request{Op: opOpen}})); !open || err != nil {
		t.Errorf("after open = %v, %v; want it to open", open, err)
	}
	if open, err := awaitOpen(requests(incoming{req: request{Op: opCancel}})); open || err != nil {
		t.Errorf("after cancel = %v, %v; want the login ended, no error", open, err)
	}
	if open, err := awaitOpen(requests()); open || !errors.Is(err, errClosed) {
		t.Errorf("after the daemon went away = %v, %v; want %v", open, err, errClosed)
	}
	if open, err := awaitOpen(requests(incoming{req: request{Op: opStart, Cmd: []string{"niri"}}})); open || err == nil || !strings.Contains(err.Error(), `"start"`) {
		t.Errorf("after a second start = %v, %v; want an error naming it", open, err)
	}
}

func TestASessionThatCannotBePreparedSaysWhy(t *testing.T) {
	o := WorkerOptions{VT: 7, UserDB: userdbtest.Serve(t, userdbtest.DB{Users: []userdb.User{{Name: "carol", UID: 70001, GID: 70001, Home: "/home/carol"}}})}
	if _, err := o.prepareSession("the session of carol", "carol", []string{posixlocale.LangEnv + "=C"}); err == nil || !strings.Contains(err.Error(), logind.SessionTypeEnv) {
		t.Errorf("preparing a session of no type = %v, want an error naming XDG_SESSION_TYPE", err)
	}
	if _, err := o.prepareSession("the session of mallory", "mallory", []string{logind.SessionTypeEnv + "=wayland"}); err == nil || !strings.Contains(err.Error(), "mallory") {
		t.Errorf("preparing the session of an unknown user = %v, want an error naming them", err)
	}
}

func TestASignalThatStopsNothingIsLoggedUnlessItsTargetEnded(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		logged bool
	}{
		"delivered":       {nil, false},
		"ended":           {os.ErrProcessDone, false},
		"no such process": {syscall.ESRCH, false},
		"not permitted":   {syscall.EPERM, true},
	} {
		t.Run(name, func(t *testing.T) {
			logs := logtest.Capture(t)
			logUnstopped("the greeter", tc.err)
			if got := strings.Contains(logs.String(), "stop the greeter"); got != tc.logged {
				t.Errorf("logged %q, want a line: %v", logs.String(), tc.logged)
			}
		})
	}
}

func TestACancelThatDoesNotReachItsWorkerIsLoggedUnlessTheWorkerEnded(t *testing.T) {
	for name, tc := range map[string]struct {
		breakOff func(mine, theirs *os.File) error
		logged   bool
	}{
		"read by the worker": {func(_, _ *os.File) error { return nil }, false},
		"the worker ended":   {func(_, theirs *os.File) error { return theirs.Close() }, false},
		"not sent":           {func(mine, _ *os.File) error { return mine.SetWriteDeadline(time.Unix(1, 0)) }, true},
	} {
		t.Run(name, func(t *testing.T) {
			pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, 0)
			if err != nil {
				t.Fatal(err)
			}
			mine, theirs := os.NewFile(uintptr(pair[0]), "dm"), os.NewFile(uintptr(pair[1]), "worker")
			t.Cleanup(func() { _ = theirs.Close() })
			cmd := exec.Command("true")
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if err := tc.breakOff(mine, theirs); err != nil {
				t.Fatal(err)
			}
			logs := logtest.Capture(t)
			(&worker{proc: cmd.Process, ch: newChannel(mine), f: mine}).cancel()
			if got := strings.Contains(logs.String(), "drop its login"); got != tc.logged {
				t.Errorf("logged %q, want a line: %v", logs.String(), tc.logged)
			}
		})
	}
}
