package lyswmtest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
)

const headlessConfig = "xwayland:\n  enabled: false\nanimations:\n  enabled: false\n"

// Headless runs a real lys-wm on its headless backend with the software
// renderer in a private runtime directory, without Xwayland or a session
// bus, and points WAYLAND_DISPLAY, XDG_RUNTIME_DIR and the lys-wm socket
// at it for the test. Its log is shown when the test fails. lys-wm is
// the one Binaries builds. The returned client asks it. A run that does
// not let tests start a compositor (wltest.HeadlessEnv) skips the test.
func Headless(t *testing.T) *wmclient.Client {
	t.Helper()
	return HeadlessWith(t, "")
}

// HeadlessWith is Headless with config, more top-level keys of lys-wm's
// configuration, after its own.
func HeadlessWith(t *testing.T, config string) *wmclient.Client {
	t.Helper()
	wltest.Headless(t)
	wm := filepath.Join(Binaries(t), wmipc.Program)
	dir := sockdir.Dir(t)
	path := filepath.Join(dir, configfile.Main)
	if err := os.WriteFile(path, []byte(headlessConfig+config), 0o600); err != nil {
		t.Fatal(err)
	}
	var (
		mu   sync.Mutex
		logs bytes.Buffer
	)
	out := writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return logs.Write(p)
	})
	cmd := exec.Command(wm, "-backend", "headless", "-renderer", "soft", "-config", path) //nolint:gosec // the lys-wm Binaries built, for a test
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Env = append(testhome.WithoutSession(os.Environ()), xdg.RuntimeDirEnv+"="+dir, dbusx.SessionBusEnv+"=unix:path="+filepath.Join(dir, "no-bus"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var waitErr error
	exited := make(chan struct{})
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		select {
		case <-exited:
		case <-time.After(stopGrace):
			_ = cmd.Process.Kill()
			<-exited
		}
		if t.Failed() {
			mu.Lock()
			t.Logf("lys-wm said:\n%s", logs.String())
			mu.Unlock()
		}
	})
	var client *wmclient.Client
	waittest.UntilSlow(t, func() bool {
		select {
		case <-exited:
			t.Fatalf("lys-wm exited: %v", waitErr)
		default:
		}
		sockets, _ := filepath.Glob(filepath.Join(dir, wmipc.Program, "*.sock"))
		if len(sockets) == 0 {
			return false
		}
		t.Setenv(xdg.RuntimeDirEnv, dir)
		t.Setenv(wmipc.SocketEnv, sockets[0])
		t.Setenv(wldisplay.Env, strings.TrimSuffix(filepath.Base(sockets[0]), ".sock"))
		client = wmclient.New(sockets[0])
		_, err := client.Outputs(t.Context())
		return err == nil
	}, "lys-wm to answer on its socket")
	return client
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
