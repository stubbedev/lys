// Package wltest helps tests run Wayland clients: a private runtime
// dir, a loopback display for wire-level tests with no compositor, a
// fake compositor serving linux-dmabuf feedback over one, and, against
// the headless compositor the test recipes boot, a client that puts
// solid-colored surfaces on screen for capture tests to find.
package wltest

import (
	"fmt"
	"image"
	"image/color"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/xdg"
)

// HeadlessEnv lets tests start a compositor. scripts/container.sh, the
// CI jobs and the VMs set it, and so do the recipes that are there to
// run such tests; a plain go test beside a desktop session does not.
const HeadlessEnv = "LYS_TEST_HEADLESS"

// SessionEnv is how a recipe that boots a session for a test run (a
// headless compositor, a VM's desktop) names it to the tests: the
// session's runtime directory. testhome then leaves that session in
// place and holds every endpoint to it, wherever the directory lies: in
// a VM it is /run/user/<uid>, which on a developer's machine is the
// desktop's.
const SessionEnv = "LYS_TEST_SESSION"

// Headless skips a test that starts a compositor unless the run lets it.
func Headless(t testing.TB) {
	t.Helper()
	if os.Getenv(HeadlessEnv) == "" {
		t.Skipf("%s is not set: a test that starts a compositor runs in the component's container (just docker), in CI or in a VM", HeadlessEnv)
	}
}

// Compositor is Headless and the path of program, a compositor the test
// starts. A run that lets it and has none fails: a skip would leave the
// tests out of the very runs that are there for them.
func Compositor(t testing.TB, program string) string {
	t.Helper()
	Headless(t)
	path, err := exec.LookPath(program)
	if err != nil {
		t.Fatalf("%s is set and %s is not installed (the nix dev shell carries it): %v", HeadlessEnv, program, err)
	}
	return path
}

// Require skips a test that joins the session a recipe booted when the
// run has none.
func Require(t testing.TB) {
	t.Helper()
	if os.Getenv(SessionEnv) == "" {
		t.Skipf("%s is not set; tests of a booted session run under just headless", SessionEnv)
	}
}

// RuntimeDir creates a private XDG_RUNTIME_DIR at the temp root and
// points the process env at it. It sits outside t.TempDir because the
// kernel caps a socket path at 107 bytes and CI's nested temp dirs push
// a t.TempDir path past that, so bind fails with EINVAL. The dir goes
// away at cleanup.
func RuntimeDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lys-rt-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv(xdg.RuntimeDirEnv, dir)
	return dir
}

// LoopbackDisplay binds a real unix socket as a wayland display the
// test process owns: the far end for wire-level and dead-peer tests,
// no compositor involved. The socket lives in a fresh RuntimeDir and
// the process env is pointed at the display, so wl.Connect("")
// reaches the listener. The caller closes the listener.
func LoopbackDisplay(t *testing.T, display string) *net.UnixListener {
	t.Helper()
	sock := filepath.Join(RuntimeDir(t), display)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(wldisplay.Env, display)
	return ln
}

// Eventually retries fn until it succeeds, failing the test with fn's
// last error when it still does not after waittest's limit.
func Eventually(t *testing.T, what string, fn func() error) {
	t.Helper()
	var err error
	defer func() {
		if err != nil {
			t.Logf("%s: %v", what, err)
		}
	}()
	waittest.Until(t, func() bool {
		err = fn()
		return err == nil
	}, what)
}

// WantColor checks one pixel of a captured frame.
func WantColor(img *image.RGBA, x, y int, want color.RGBA) error {
	if got := img.RGBAAt(x, y); got != want {
		return fmt.Errorf("pixel (%d,%d) = %v, want %v", x, y, got, want)
	}
	return nil
}
