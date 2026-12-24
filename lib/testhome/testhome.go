// Package testhome runs a test binary against a scratch home and no
// session but its own, so no test, and no application or daemon it
// starts, reads or writes the real user's files or reaches the session
// of whoever runs it: the session bus, the system bus, the compositor,
// the sound server. Nor does it read the language of whoever runs it:
// its messages are in the fallback language, en-US. A TestMain calls
// Run (or Main, around work of its own), and one test of the package
// calls RequireNoHostSession, which fails where a host endpoint is
// still within reach.
package testhome

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/isolation"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/pipewire/remote"
	"github.com/stubbedev/lys/lib/pulse/native"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xdisplay"
)

// SessionEnv is how a recipe that boots a session for a test run (a
// headless compositor, a VM's desktop) names it to the tests: the
// session's runtime directory. Main then leaves that session in place,
// and RequireNoHostSession holds every endpoint to it, wherever the
// directory lies: in a VM it is /run/user/<uid>, which on a developer's
// machine is the desktop's.
const SessionEnv = "LYS_TEST_SESSION"

const (
	tmpEnv      = "TMPDIR"
	goTmpEnv    = "GOTMPDIR"
	languageEnv = "LANGUAGE"

	probeTimeout     = 2 * time.Second
	toolchainTimeout = 30 * time.Second
)

// sessionEnv are the variables that advertise a running compositor,
// display, desktop or media server.
var sessionEnv = [...]string{
	wmipc.SocketEnv,
	wldisplay.Env,
	wldisplay.SocketEnv,
	xdisplay.Env,
	compositor.HyprlandSocketEnv,
	compositor.NiriSocketEnv,
	compositor.MangoSocketEnv,
	compositor.SwaySocketEnv,
	"I3SOCK",
	xdg.CurrentDesktopEnv,
	xdg.ActivationTokenEnv,
	remote.Env,
	remote.RuntimeDirEnv,
	native.RuntimePathEnv,
	native.CookieEnv,
}

// testLanguage is the language every isolated test binary reads its
// messages in: en-US, the one every catalogue falls back to and the one
// tests compare their text against.
const testLanguage = "en_US"

// toolchainEnv are the go command's settings whose defaults lie under
// the user's home and configuration directory.
var toolchainEnv = [...]string{"GOENV", "GOCACHE", "GOMODCACHE", "GOPATH"}

// Run isolates the test binary in a fresh temp directory, runs the
// tests, removes the directory, and exits with their code. Call it
// from TestMain. See Main for what isolating does.
func Run(m *testing.M) { os.Exit(Main(m.Run)) }

// scratchFS is the tmpfs every isolated test binary's files live on.
const scratchFS = kernfs.SharedMemory

// Main is Run for a TestMain with work of its own around the tests: it
// isolates the process, calls run, and returns its code.
//
// Isolating points HOME and the XDG per-user directories under a fresh
// temp directory, and the system bus at a socket there that nothing
// serves: a test that needs a system bus starts its own and points the
// process at it (dbustest's UseAsSystemBus). Outside a headless run it
// also unsets every variable that advertises a running compositor,
// display, desktop or media server, and points the runtime directory,
// which it creates with mode 0700, the session bus and the sound
// server at sockets under the temp directory, where only a test's own
// fake can be. In a headless run (wltest.HeadlessEnv), or with a session
// a recipe named (SessionEnv), the session in the environment is the
// one the recipe booted for the tests, and stays: only the system bus
// and the sound server are pinned, the latter to the recipe's runtime
// directory, and a session bus the recipe did not name, to a socket
// under the temp directory, so that no client guesses one.
// The home and every temporary directory lie on the tmpfs at /dev/shm,
// which must be one: TMPDIR, and GOTMPDIR, which testing's TempDir and
// the go command's work directories take before TMPDIR. The go
// command's caches and configuration, whose defaults lie under the home
// that moved, stay where they were, so a go build a test runs starts
// warm.
//
// Isolating also sets LANGUAGE, which a message catalogue reads before
// LC_ALL, LC_MESSAGES and LANG, to en-US, so a test's text reads the
// same on any host, and leaves the categories that format times,
// numbers and units as they are. A test that wants another language
// sets its own.
//
// A test binary started by an isolated test (a helper process, the
// binary run again as the program under test) runs as it is: its
// environment, its language too, is the one its parent made for it.
func Main(run func() int) int { return mainOn(scratchFS, run) }

func mainOn(fsDir string, run func() int) int {
	if os.Getenv(isolation.Env) != "" {
		return run()
	}
	scratch, err := scratchDir(fsDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testhome:", err)
		return 1
	}
	code := 1
	if err := isolateIn(scratch); err != nil {
		fmt.Fprintln(os.Stderr, "testhome:", err)
	} else {
		code = run()
	}
	if err := os.RemoveAll(scratch); err != nil {
		fmt.Fprintln(os.Stderr, "testhome:", err)
		return 1
	}
	return code
}

func scratchDir(fsDir string) (string, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(fsDir, &st); err != nil {
		return "", fmt.Errorf("the scratch file system %s: %w", fsDir, err)
	}
	if err := scratchUsable(fsDir, st); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(fsDir, "lys-test-")
	if err != nil {
		return "", fmt.Errorf("create the scratch directory in %s: %w", fsDir, err)
	}
	return dir, nil
}

func scratchUsable(fsDir string, st unix.Statfs_t) error {
	if st.Type != unix.TMPFS_MAGIC {
		return fmt.Errorf("the scratch file system %s is not a tmpfs (type %#x): the tests keep their files on one", fsDir, st.Type)
	}
	if st.Flags&unix.ST_NOEXEC != 0 {
		return fmt.Errorf("the scratch file system %s is mounted noexec: tests run the binaries they build from their temporary directories, so mount it with exec (docker: --tmpfs /dev/shm:rw,nosuid,nodev,exec)", fsDir)
	}
	return nil
}

func isolateIn(scratch string) error {
	home, tmp := filepath.Join(scratch, "home"), filepath.Join(scratch, "tmp")
	for _, dir := range []string{home, tmp} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	for _, key := range []string{tmpEnv, goTmpEnv} {
		if err := os.Setenv(key, tmp); err != nil {
			return fmt.Errorf("set %s: %w", key, err)
		}
	}
	return isolate(home)
}

func isolate(home string) error {
	env, err := toolchain()
	if err != nil {
		return err
	}
	env = append(env,
		[2]string{"HOME", home},
		[2]string{xdg.ConfigHomeEnv, filepath.Join(home, "config")},
		[2]string{xdg.DataHomeEnv, filepath.Join(home, "data")},
		[2]string{xdg.StateHomeEnv, filepath.Join(home, "state")},
		[2]string{xdg.CacheHomeEnv, filepath.Join(home, "cache")},
		[2]string{dbusx.SystemBusEnv, busAddress(filepath.Join(home, "system-bus"))},
		[2]string{isolation.Env, home},
		[2]string{languageEnv, testLanguage},
	)
	runtime := os.Getenv(xdg.RuntimeDirEnv)
	switch {
	case !sessionProvided():
		for _, key := range sessionEnv {
			if err := os.Unsetenv(key); err != nil {
				return fmt.Errorf("unset %s: %w", key, err)
			}
		}
		runtime = filepath.Join(home, "run")
		if err := os.MkdirAll(runtime, 0o700); err != nil {
			return fmt.Errorf("create the runtime dir: %w", err)
		}
		env = append(env,
			[2]string{xdg.RuntimeDirEnv, runtime},
			[2]string{dbusx.SessionBusEnv, busAddress(filepath.Join(runtime, "bus"))},
		)
	case os.Getenv(dbusx.SessionBusEnv) == "":
		env = append(env, [2]string{dbusx.SessionBusEnv, busAddress(filepath.Join(home, "session-bus"))})
	}
	env = append(env, [2]string{native.ServerEnv, "unix:" + filepath.Join(runtime, "pulse", "native")})
	for _, kv := range env {
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return fmt.Errorf("set %s: %w", kv[0], err)
		}
	}
	return nil
}

func sessionProvided() bool {
	return os.Getenv(wltest.HeadlessEnv) != "" || os.Getenv(SessionEnv) != ""
}

func busAddress(socket string) string {
	return "unix:path=" + dbus.EscapeBusAddressValue(socket)
}

// toolchain is what the go command on PATH resolves toolchainEnv to
// now, for the settings the environment does not already name: once
// the home has moved it would resolve them to empty caches under the
// scratch one. With no go command on PATH there is none to keep warm.
func toolchain() ([][2]string, error) {
	unset := slices.DeleteFunc(slices.Clone(toolchainEnv[:]), func(key string) bool { return os.Getenv(key) != "" })
	if len(unset) == 0 {
		return nil, nil
	}
	goTool, err := exec.LookPath("go")
	if errors.Is(err, exec.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find the go command: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), toolchainTimeout)
	defer cancel()
	asked := "go env " + strings.Join(unset, " ")
	cmd := exec.CommandContext(ctx, goTool, append([]string{"env"}, unset...)...) //nolint:gosec // the go command on PATH, with a fixed subcommand and setting names
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		var stderr []byte
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			stderr = exit.Stderr
		}
		return nil, fmt.Errorf("%s: %w\n%s", asked, err, stderr)
	}
	values := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(values) != len(unset) {
		return nil, fmt.Errorf("%s printed %d lines, want one per setting: %q", asked, len(values), out)
	}
	env := make([][2]string, len(unset), len(unset)+10)
	for i, key := range unset {
		env[i] = [2]string{key, values[i]}
	}
	return env, nil
}

// WithoutSession returns environ, in os.Environ's KEY=value form, minus
// every variable that advertises a running compositor, display, desktop
// or media server, for a child a test starts as a session of its own.
func WithoutSession(environ []string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(kv string) bool {
		key, _, _ := strings.Cut(kv, "=")
		return slices.Contains(sessionEnv[:], key)
	})
}

// RequireNoHostSession fails t when the test process could reach the
// session or the system bus of the host it runs on: when the runtime
// directory, the session bus, the system bus or the sound server it
// would dial is unset, leaving a client to guess the host's; when one
// of them, the Wayland display or a media server's socket lies in the
// host's runtime directory; when a system bus answers at all, which
// only a bus the calling test itself started may; and, outside a
// headless run, when a display is named or a session bus, a compositor
// or a sound server answers. Every package whose tests build
// applications or dial a bus calls it from a test of its own, under a
// TestMain that calls Run.
//
// Where a recipe named the session it booted (SessionEnv), the process
// is held to exactly that session instead: the runtime directory is the
// one named, and the session bus, the system bus, the sound server, an
// absolute Wayland display and a media server's socket each lie in it
// or in the test home Main made. The system bus still answers to none.
func RequireNoHostSession(t testing.TB) {
	t.Helper()
	if session := os.Getenv(SessionEnv); session != "" {
		requireSession(t, filepath.Clean(session))
		return
	}
	host := xdg.LoginRuntimeDir(os.Getuid())
	reachable := false
	for _, key := range []string{xdg.RuntimeDirEnv, dbusx.SessionBusEnv, dbusx.SystemBusEnv, native.ServerEnv} {
		if os.Getenv(key) == "" {
			reachable = true
			t.Errorf("%s is unset: a client guesses the host's", key)
		}
	}
	for _, key := range []string{xdg.RuntimeDirEnv, dbusx.SessionBusEnv, dbusx.SystemBusEnv, native.ServerEnv, wldisplay.Env, remote.Env, remote.RuntimeDirEnv, native.RuntimePathEnv} {
		if v := os.Getenv(key); v == host || strings.Contains(v, host+"/") {
			reachable = true
			t.Errorf("%s=%q is in the host's runtime directory %s", key, v, host)
		}
	}
	if reachable {
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), probeTimeout)
	defer cancel()
	if conn, err := dbusx.DialSystem(ctx, probeTimeout); err == nil {
		_ = conn.Close()
		t.Errorf("a system bus answers at %s", os.Getenv(dbusx.SystemBusEnv))
	}
	if os.Getenv(wltest.HeadlessEnv) != "" {
		return
	}
	for _, key := range []string{wldisplay.Env, wldisplay.SocketEnv, xdisplay.Env} {
		if v, set := os.LookupEnv(key); set {
			t.Errorf("%s=%q names a display the tests did not start", key, v)
		}
	}
	if conn, err := dbusx.DialSession(ctx, probeTimeout); err == nil {
		_ = conn.Close()
		t.Errorf("a session bus answers at %s", os.Getenv(dbusx.SessionBusEnv))
	}
	if display, err := wl.Connect(""); err == nil {
		_ = display.Context().Close()
		t.Errorf("a compositor answers at %s in %s", cmp.Or(os.Getenv(wldisplay.Env), wldisplay.Default), os.Getenv(xdg.RuntimeDirEnv))
	}
	if conn, err := native.Dial(ctx, os.Getenv, native.Options{ClientName: "lys testhome", Timeout: probeTimeout}); err == nil {
		_ = conn.Close()
		t.Errorf("a sound server answers at %s", os.Getenv(native.ServerEnv))
	}
}

func requireSession(t testing.TB, session string) {
	t.Helper()
	owned := []string{session, dbus.EscapeBusAddressValue(session)}
	if home := os.Getenv(isolation.Env); home != "" {
		owned = append(owned, home, dbus.EscapeBusAddressValue(home))
	}
	ok := true
	fail := func(format string, args ...any) {
		ok = false
		t.Errorf(format, args...)
	}
	if runtime := os.Getenv(xdg.RuntimeDirEnv); filepath.Clean(runtime) != session {
		fail("%s=%q is not the session %s names, %s", xdg.RuntimeDirEnv, runtime, SessionEnv, session)
	}
	for _, key := range []string{dbusx.SessionBusEnv, dbusx.SystemBusEnv, native.ServerEnv} {
		if os.Getenv(key) == "" {
			fail("%s is unset: a client guesses the host's", key)
		}
	}
	for _, key := range []string{dbusx.SessionBusEnv, dbusx.SystemBusEnv, native.ServerEnv, remote.Env, remote.RuntimeDirEnv, native.RuntimePathEnv} {
		if v := os.Getenv(key); v != "" && !slices.ContainsFunc(owned, func(dir string) bool { return liesIn(v, dir) }) {
			fail("%s=%q lies outside the session %s names (%s) and the test home", key, v, SessionEnv, session)
		}
	}
	if display := os.Getenv(wldisplay.Env); filepath.IsAbs(display) && !liesIn(display, session) {
		fail("%s=%q lies outside the session %s names, %s", wldisplay.Env, display, SessionEnv, session)
	}
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), probeTimeout)
	defer cancel()
	if conn, err := dbusx.DialSystem(ctx, probeTimeout); err == nil {
		_ = conn.Close()
		t.Errorf("a system bus answers at %s", os.Getenv(dbusx.SystemBusEnv))
	}
}

func liesIn(endpoint, dir string) bool {
	for rest := endpoint; ; {
		i := strings.Index(rest, dir)
		if i < 0 {
			return false
		}
		start := len(endpoint) - len(rest) + i
		end := start + len(dir)
		atPathStart := start == 0 || endpoint[start-1] == '=' || endpoint[start-1] == ':'
		atPathEnd := end == len(endpoint) || endpoint[end] == '/' || endpoint[end] == ','
		if atPathStart && atPathEnd {
			return true
		}
		rest = rest[i+1:]
	}
}
