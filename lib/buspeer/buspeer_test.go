package buspeer

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestAFlatpakAppIsItsAppID(t *testing.T) {
	info := "[Instance]\nname=org.not.This\n\n[Application]\nname=org.gnome.Fractal\nruntime=runtime/org.gnome.Platform\n"
	if app, err := flatpakApp([]byte(info)); err != nil || app != "org.gnome.Fractal" {
		t.Errorf("flatpakApp = %q, %v", app, err)
	}
	if app, err := flatpakApp([]byte("[Instance]\nname=org.not.This\n")); err == nil {
		t.Errorf("an info naming no application = %q", app)
	}
}

func process(t *testing.T, root string, pid uint32, exe, flatpakInfo string) {
	t.Helper()
	proc := filepath.Join(root, strconv.FormatUint(uint64(pid), 10))
	if err := os.MkdirAll(filepath.Join(proc, "root"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(proc, "exe")); err != nil {
		t.Fatal(err)
	}
	if flatpakInfo != "" {
		if err := os.WriteFile(filepath.Join(proc, "root", ".flatpak-info"), []byte(flatpakInfo), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAPeerIsTheProgramItsProcessRuns(t *testing.T) {
	proc := t.TempDir()
	process(t, proc, 42, "/usr/bin/git", "")
	process(t, proc, 43, "/app/bin/fractal", "[Application]\nname=org.gnome.Fractal\n")
	process(t, proc, 44, "/app/bin/nameless", "[Instance]\n")
	for name, c := range map[string]struct {
		creds map[string]dbus.Variant
		err   error
		want  Peer
		why   string
	}{
		"a program":        {creds: map[string]dbus.Variant{dbusx.CredentialPID: dbus.MakeVariant(uint32(42))}, want: Peer{Program: "/usr/bin/git", PID: 42}},
		"a Flatpak":        {creds: map[string]dbus.Variant{dbusx.CredentialPID: dbus.MakeVariant(uint32(43))}, want: Peer{Program: "flatpak:org.gnome.Fractal", PID: 43}},
		"a bad Flatpak":    {creds: map[string]dbus.Variant{dbusx.CredentialPID: dbus.MakeVariant(uint32(44))}, want: Peer{Program: "", PID: 44}, why: "names no application"},
		"no process":       {creds: map[string]dbus.Variant{dbusx.CredentialPID: dbus.MakeVariant(uint32(45))}, want: Peer{Program: "", PID: 45}, why: "process 45"},
		"no pid":           {why: "names no process"},
		"a bus that fails": {err: errors.New("no answer"), why: "no answer"},
		"an ended pidfd":   {creds: map[string]dbus.Variant{dbusx.CredentialPID: dbus.MakeVariant(uint32(42)), dbusx.CredentialPIDFD: dbus.MakeVariant(ended(t))}, want: Peer{Program: "", PID: 42}, why: "ended while it was named"},
		"a running pidfd":  {creds: map[string]dbus.Variant{dbusx.CredentialPID: dbus.MakeVariant(uint32(42)), dbusx.CredentialPIDFD: dbus.MakeVariant(pidfdOf(t, os.Getpid()))}, want: Peer{Program: "/usr/bin/git", PID: 42}},
	} {
		t.Run(name, func(t *testing.T) {
			asked := 0
			var failed []error
			peers := New(func(context.Context, string) (map[string]dbus.Variant, error) { asked++; return c.creds, c.err }, proc, func(err error) { failed = append(failed, err) })
			if got := peers.Identify(":1.7"); got != c.want {
				t.Errorf("identified %+v, want %+v", got, c.want)
			}
			if got := peers.Identify(":1.7"); got != c.want || asked != 1 {
				t.Errorf("again %+v, having asked the bus %d times", got, asked)
			}
			if c.why == "" && len(failed) != 0 || c.why != "" && (len(failed) != 1 || !strings.Contains(failed[0].Error(), c.why)) {
				t.Errorf("failed with %v, want %q once", failed, c.why)
			}
			if name == "a running pidfd" {
				return
			}
			peers.Forget(":1.7")
			peers.Identify(":1.7")
			if asked != 2 {
				t.Errorf("a forgotten peer was looked up %d times, want 2", asked)
			}
		})
	}
}

func pidfdOf(t *testing.T, pid int) dbus.UnixFD {
	t.Helper()
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		t.Fatal(err)
	}
	return dbus.UnixFD(fd)
}

func ended(t *testing.T) dbus.UnixFD {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	fd := pidfdOf(t, cmd.Process.Pid)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	return fd
}

func TestTheBusNamesTheProcessOfAPeer(t *testing.T) {
	bus := dbustest.Start(t)
	peer := bus.Conn(t)
	peers := New(FromBus(bus.Conn(t)), kernfs.Proc, func(err error) { t.Error(err) })
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := peers.Identify(peer.Names()[0]), (Peer{Program: Program(exe), PID: uint32(os.Getpid())}); got != want {
		t.Errorf("identified %+v, want %+v", got, want)
	}
}

func TestAPeerThatLeftTheBusIsNoFailureAndIsNotKept(t *testing.T) {
	bus := dbustest.Start(t)
	gone := bus.Conn(t)
	name := gone.Names()[0]
	if err := gone.Close(); err != nil {
		t.Fatal(err)
	}
	conn := bus.Conn(t)
	waittest.Until(t, func() bool {
		_, err := dbusx.Credentials(t.Context(), conn, name)
		return dbusx.Unowned(err)
	}, "the bus to see it leave")
	peers := New(FromBus(conn), kernfs.Proc, func(err error) { t.Error(err) })
	if got, want := peers.Identify(name), (Peer{Left: true}); got != want {
		t.Errorf("identified %+v, want %+v", got, want)
	}
	if len(peers.known) != 0 {
		t.Errorf("kept %v", peers.known)
	}
}
