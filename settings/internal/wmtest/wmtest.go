// Package wmtest runs a headless lys-wm in a private runtime directory for
// tests: its real parser, its real reload and its real Wayland globals,
// never the desktop session's.
package wmtest

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xdisplay"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

// Bound limits one command run against lys-wm, and how long lys-wm gets
// to stop before it is killed.
const Bound = 60 * time.Second

// Need skips t outside `just test`, which sets LYS_SETTINGS_HEADLESS away
// from the desktop session, and puts lys-wm and lysctl, built from this
// source tree, first on PATH.
func Need(t *testing.T) {
	t.Helper()
	if os.Getenv("LYS_SETTINGS_HEADLESS") == "" {
		t.Skip("set by `just test`, which runs away from the desktop session")
	}
	lyswmtest.OnPath(t)
}

// Private points HOME, the config home and the runtime directory at a
// fresh temporary directory and cuts the display and bus variables, so
// nothing reaches the session; it returns the config home and the runtime
// directory.
func Private(t *testing.T) (config, runtime string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "lys-settings-wm-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Logf("remove lys-wm's private home: %v", err)
		}
	})
	config = filepath.Join(dir, "config")
	runtime = filepath.Join(dir, "run")
	if err := os.Mkdir(runtime, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv(xdg.ConfigHomeEnv, config)
	t.Setenv(xdg.RuntimeDirEnv, runtime)
	t.Setenv(wldisplay.Env, "")
	t.Setenv(xdisplay.Env, "")
	t.Setenv(wmipc.SocketEnv, "")
	t.Setenv(dbusx.SessionBusEnv, "unix:path="+filepath.Join(dir, "no-bus"))
	return config, runtime
}

// Session is a running headless lys-wm.
type Session struct {
	t *testing.T
	// Path is the config file lys-wm reads.
	Path string
	// Runtime is its runtime directory.
	Runtime string
	logs    syncBuffer
	stop    func()
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Start writes config as lys-wm's config file in a private home and runs a
// headless lys-wm there until the test ends.
func Start(t *testing.T, config string) *Session {
	t.Helper()
	Need(t)
	home, runtime := Private(t)
	s := &Session{t: t, Path: filepath.Join(home, wmipc.Program, configfile.Main), Runtime: runtime}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(wmipc.Program, "-backend", "headless", "-renderer", "soft") //nolint:gosec // the compositor by its name, with fixed arguments
	cmd.Stdout, cmd.Stderr = &s.logs, &s.logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	stopped := false
	s.stop = func() {
		if stopped {
			return
		}
		stopped = true
		if err := cmd.Process.Signal(os.Interrupt); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Logf("interrupt lys-wm: %v", err)
		}
		var err error
		select {
		case <-exited:
			err = waitErr
		case <-time.After(Bound):
			err = cmd.Process.Kill()
			<-exited
			err = errors.Join(err, waitErr)
		}
		if err != nil {
			t.Logf("lys-wm ended: %v", err)
		}
	}
	t.Cleanup(s.stop)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("lys-wm said:\n%s", s.logs.String())
		}
	})
	waittest.UntilSlow(t, func() bool {
		select {
		case <-exited:
			t.Fatalf("lys-wm exited: %v\n%s", waitErr, s.logs.String())
		default:
		}
		_, err := s.Ctl("compositor", "binary")
		return err == nil
	}, "lys-wm to answer")
	return s
}

// Stop ends lys-wm before the test does.
func (s *Session) Stop() { s.stop() }

// Ctl runs lysctl against this lys-wm and returns its trimmed output.
func (s *Session) Ctl(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), Bound)
	defer cancel()
	out, err := wmconfig.Exec(ctx, append([]string{identity.Name}, args...)...)
	return strings.TrimSpace(string(out)), err
}

// Display points WAYLAND_DISPLAY at this lys-wm's socket.
func (s *Session) Display() {
	s.t.Helper()
	displays, err := filepath.Glob(filepath.Join(s.Runtime, "wayland-*"))
	if err != nil {
		s.t.Fatal(err)
	}
	for _, d := range displays {
		if !strings.HasSuffix(d, ".lock") {
			s.t.Setenv(wldisplay.Env, filepath.Base(d))
			return
		}
	}
	s.t.Fatalf("no display in %s", s.Runtime)
}
