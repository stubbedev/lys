// Package swaytest runs a private headless sway for tests, so Wayland
// clients connect to it instead of the developer's session.
package swaytest

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/i3ipc"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	logName     = "log"
	pidName     = "pid"
	answerBound = 5 * time.Second
)

// Start runs a private headless sway rendering with pixman, env
// overriding its environment (WLR_RENDERER=vulkan, a render node), and
// points WAYLAND_DISPLAY and XDG_RUNTIME_DIR at it for the test. It
// returns once sway has answered an IPC request, so its main loop runs:
// a listening socket alone is not that, since sway binds its sockets
// before it loads its config and cursor theme. It gets a private
// session bus: without one, nixpkgs' wrapper runs it under
// dbus-run-session, whose process is not sway's. Its log is shown when
// it fails to start. A run that does not let tests start a compositor
// (wltest.HeadlessEnv) skips the test.
func Start(t *testing.T, env ...string) *os.Process {
	t.Helper()
	sway := wltest.Compositor(t, "sway")
	dir := sockdir.Dir(t)
	config := filepath.Join(dir, "config")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(dir, logName)) //nolint:gosec // a file in the test's own directory
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd := exec.Command(sway, "-d", "-c", config) //nolint:gosec // sway from PATH, for a test
	cmd.Stdout, cmd.Stderr = log, log
	cmd.Env = append(testhome.WithoutSession(os.Environ()), xdg.RuntimeDirEnv+"="+dir, dbusx.SessionBusEnv+"="+dbustest.Start(t).Address, "WLR_BACKENDS=headless", "WLR_RENDERER=pixman", "WLR_LIBINPUT_NO_DEVICES=1")
	cmd.Env = append(cmd.Env, env...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	w := watchSway(cmd.Process.Pid, "sway started")
	if err := os.WriteFile(filepath.Join(dir, pidName), []byte(strconv.Itoa(cmd.Process.Pid)), 0o600); err != nil {
		t.Fatal(err)
	}
	socket := ipcSocket(dir, cmd.Process.Pid)
	var refusal error
	answered := false
	t.Cleanup(func() {
		if !answered {
			t.Logf("sway's last IPC refusal on %s: %v\n%s", socket, refusal, w.report(dir))
		}
	})
	waittest.UntilSlow(t, func() bool {
		refusal = answers(socket, time.Now().Add(answerBound))
		return refusal == nil
	}, "sway to answer IPC on "+socket)
	answered = true
	sockets, err := filepath.Glob(filepath.Join(dir, "wayland-*"))
	if err != nil {
		t.Fatal(err)
	}
	sockets = slices.DeleteFunc(sockets, func(s string) bool { return strings.HasSuffix(s, ".lock") })
	if len(sockets) == 0 {
		t.Fatalf("sway answers IPC but has no Wayland socket in %s\n%s", dir, w.report(dir))
	}
	t.Setenv(xdg.RuntimeDirEnv, dir)
	t.Setenv(wldisplay.Env, filepath.Base(sockets[0]))
	return cmd.Process
}

func ipcSocket(dir string, pid int) string {
	return filepath.Join(dir, fmt.Sprintf("sway-ipc.%d.%d.sock", os.Getuid(), pid))
}

func answers(socket string, deadline time.Time) (err error) {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("set a deadline on %s: %w", socket, err)
	}
	if err := i3ipc.Write(conn, i3ipc.GetVersion, nil); err != nil {
		return fmt.Errorf("ask %s for its version: %w", socket, err)
	}
	if _, _, err := i3ipc.Read(conn); err != nil {
		return fmt.Errorf("read the version of %s: %w", socket, err)
	}
	return nil
}

// Msg runs swaymsg with args against the sway Start ran for this test
// (its IPC socket in XDG_RUNTIME_DIR), failing the test when sway
// refuses the command, and returns its output. A failure reports sway's
// process and thread states, the CPU time it got while swaymsg waited,
// the host's load, a backtrace when eu-stack or gdb is on PATH, and its
// log.
func Msg(t *testing.T, args ...string) []byte {
	t.Helper()
	out, err := msg(os.Getenv(xdg.RuntimeDirEnv), args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func msg(dir string, args ...string) ([]byte, error) {
	pid, err := readPID(dir)
	if err != nil {
		return nil, err
	}
	socket := ipcSocket(dir, pid)
	w := watchSway(pid, "swaymsg started")
	out, err := exec.Command("swaymsg", append([]string{"-s", socket}, args...)...).CombinedOutput() //nolint:gosec // swaymsg from PATH, for a test
	if err != nil {
		return nil, fmt.Errorf("swaymsg %s: %w after %v: %s\n%s", strings.Join(args, " "), err, time.Since(w.began), out, w.report(dir))
	}
	return out, nil
}

func readPID(dir string) (int, error) {
	name := filepath.Join(dir, pidName)
	b, err := os.ReadFile(name) //nolint:gosec // a file in the test's own directory
	if err != nil {
		return 0, fmt.Errorf("read the pid of the sway swaytest.Start ran: %w", err)
	}
	pid, err := strconv.Atoi(string(b))
	if err != nil {
		return 0, fmt.Errorf("parse sway's pid in %s: %w", name, err)
	}
	return pid, nil
}
