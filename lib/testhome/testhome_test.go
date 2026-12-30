package testhome

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/isolation"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/pipewire/remote"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/pulse/pulsetest"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestMain(m *testing.M) { Run(m) }

var isolatedKeys = []string{"HOME", xdg.ConfigHomeEnv, xdg.DataHomeEnv, xdg.StateHomeEnv, xdg.CacheHomeEnv, xdg.RuntimeDirEnv, dbusx.SessionBusEnv, dbusx.SystemBusEnv, native.ServerEnv, isolation.Env}

func restoreAfter(t *testing.T) {
	t.Helper()
	for _, k := range slices.Concat(isolatedKeys, sessionEnv[:], toolchainEnv[:], []string{wltest.SessionEnv, tmpEnv, goTmpEnv, languageEnv}) {
		v, set := os.LookupEnv(k)
		t.Setenv(k, v)
		if !set {
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
}

type verdict struct {
	testing.TB
	errs []string
}

func (v *verdict) Helper() {}

func (v *verdict) Errorf(format string, args ...any) {
	v.errs = append(v.errs, fmt.Sprintf(format, args...))
}

func guard(t *testing.T) []string {
	t.Helper()
	t.Setenv(wltest.SessionEnv, "")
	return verdictOf(t)
}

func verdictOf(t *testing.T) []string {
	t.Helper()
	v := &verdict{TB: t}
	RequireNoHostSession(v)
	return v.errs
}

func wantOnly(t *testing.T, errs []string, about string) {
	t.Helper()
	if len(errs) != 1 || !strings.Contains(errs[0], about) {
		t.Errorf("the guard said %q, want one failure about %q", errs, about)
	}
}

func hostRuntimeDir() string { return xdg.LoginRuntimeDir(os.Getuid()) }

func TestTheIsolatedTestBinaryReachesNoHostSession(t *testing.T) {
	RequireNoHostSession(t)
	if errs := guard(t); len(errs) != 0 {
		t.Errorf("the guard says %q", errs)
	}
}

func TestIsolatePointsEveryUserDirAndBusUnderHome(t *testing.T) {
	restoreAfter(t)
	t.Setenv(wltest.SessionEnv, "")
	for _, k := range isolatedKeys {
		t.Setenv(k, "/real/"+k)
	}
	home := t.TempDir()
	if err := isolate(home); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"HOME": home, xdg.ConfigHomeEnv: home + "/config", xdg.DataHomeEnv: home + "/data",
		xdg.StateHomeEnv: home + "/state", xdg.CacheHomeEnv: home + "/cache", xdg.RuntimeDirEnv: home + "/run",
		dbusx.SessionBusEnv: busAddress(home + "/run/bus"), dbusx.SystemBusEnv: busAddress(home + "/system-bus"),
		native.ServerEnv: "unix:" + home + "/run/pulse/native", isolation.Env: home,
	}
	for _, k := range isolatedKeys {
		if got := os.Getenv(k); got != want[k] {
			t.Errorf("%s = %q, want %q", k, got, want[k])
		}
	}
	if info, err := os.Stat(filepath.Join(home, "run")); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("runtime dir = %v, %v; want a 0700 directory", info, err)
	}
	if errs := guard(t); len(errs) != 0 {
		t.Errorf("the guard fails an isolated process: %q", errs)
	}
}

func TestIsolateFailsWhereTheRuntimeDirCannotBeMade(t *testing.T) {
	restoreAfter(t)
	t.Setenv(wltest.SessionEnv, "")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := isolate(file); err == nil {
		t.Error("a home that is a file isolated without error")
	}
}

func TestIsolateUnsetsEverySessionVariable(t *testing.T) {
	restoreAfter(t)
	t.Setenv(wltest.SessionEnv, "")
	for _, k := range sessionEnv {
		t.Setenv(k, "host-"+k)
	}
	if err := isolate(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for _, k := range sessionEnv {
		if v, set := os.LookupEnv(k); set {
			t.Errorf("%s = %q survived isolation", k, v)
		}
	}
}

func TestIsolateKeepsTheSessionAHeadlessRecipeBooted(t *testing.T) {
	restoreAfter(t)
	recipe := t.TempDir()
	t.Setenv(wltest.SessionEnv, recipe)
	t.Setenv(xdg.RuntimeDirEnv, recipe)
	t.Setenv(dbusx.SessionBusEnv, "unix:path="+recipe+"/bus")
	t.Setenv(dbusx.SystemBusEnv, "unix:path=/run/dbus/system_bus_socket")
	for _, k := range sessionEnv {
		t.Setenv(k, filepath.Join(recipe, k))
	}
	home := t.TempDir()
	if err := isolate(home); err != nil {
		t.Fatal(err)
	}
	for _, k := range sessionEnv {
		if got := os.Getenv(k); got != filepath.Join(recipe, k) {
			t.Errorf("%s = %q, want the recipe's %q", k, got, filepath.Join(recipe, k))
		}
	}
	for k, want := range map[string]string{
		xdg.RuntimeDirEnv: recipe, dbusx.SessionBusEnv: "unix:path=" + recipe + "/bus", native.ServerEnv: "unix:" + recipe + "/pulse/native",
		dbusx.SystemBusEnv: busAddress(home + "/system-bus"), "HOME": home, xdg.ConfigHomeEnv: home + "/config",
	} {
		if got := os.Getenv(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if errs := verdictOf(t); len(errs) != 0 {
		t.Errorf("the guard fails a headless run on the recipe's session: %q", errs)
	}
}

func fakeGo(t *testing.T, script string) (marker string) {
	t.Helper()
	dir := t.TempDir()
	marker = filepath.Join(dir, "ran")
	fdtest.WriteExecutable(t, filepath.Join(dir, "go"), []byte("#!/bin/sh\n: > "+marker+"\n"+script+"\n"))
	t.Setenv("PATH", dir)
	return marker
}

func TestIsolateKeepsTheGoCommandsCachesWhereTheyWere(t *testing.T) {
	restoreAfter(t)
	real := t.TempDir()
	telemetry := filepath.Join(real, "config", "go", "telemetry")
	if err := os.MkdirAll(telemetry, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(telemetry, "mode"), []byte("off"), 0o600); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"HOME": real, xdg.ConfigHomeEnv: real + "/config", xdg.CacheHomeEnv: real + "/cache", "GOENV": "", "GOCACHE": "", "GOMODCACHE": "", "GOPATH": real + "/gopath"} {
		t.Setenv(k, v)
	}
	if err := isolate(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"GOENV": real + "/config/go/env", "GOCACHE": real + "/cache/go-build", "GOMODCACHE": real + "/gopath/pkg/mod", "GOPATH": real + "/gopath"} {
		if got := os.Getenv(k); got != want {
			t.Errorf("%s = %q after the home moved, want %q: what the go command resolved it to before", k, got, want)
		}
	}
}

func TestIsolateAsksTheGoCommandOnlyForWhatTheEnvironmentLeavesOpen(t *testing.T) {
	restoreAfter(t)
	for _, k := range toolchainEnv {
		t.Setenv(k, "/pinned/"+k)
	}
	marker := fakeGo(t, "exit 1")
	if err := isolate(t.TempDir()); err != nil {
		t.Fatalf("isolate with every go setting already in the environment: %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the go command ran with nothing to resolve")
	}
	for _, k := range toolchainEnv {
		if got := os.Getenv(k); got != "/pinned/"+k {
			t.Errorf("%s = %q, want it left as it was", k, got)
		}
	}

	t.Setenv("GOCACHE", "")
	t.Setenv("GOPATH", "")
	fakeGo(t, `[ "$*" = "env GOCACHE GOPATH" ] && printf '/asked/cache\n/asked/path\n'`)
	if err := isolate(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if cache, path := os.Getenv("GOCACHE"), os.Getenv("GOPATH"); cache != "/asked/cache" || path != "/asked/path" {
		t.Errorf("GOCACHE = %q and GOPATH = %q, want what the go command printed for the two that were open", cache, path)
	}
}

func TestIsolateWithoutAGoCommandHasNoCachesToKeep(t *testing.T) {
	restoreAfter(t)
	t.Setenv("GOCACHE", "")
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	if err := isolate(home); err != nil {
		t.Fatalf("isolate with no go command on PATH: %v", err)
	}
	if got := os.Getenv("GOCACHE"); got != "" {
		t.Errorf("GOCACHE = %q with no go command to ask", got)
	}
	if got := os.Getenv("HOME"); got != home {
		t.Errorf("HOME = %q, want %q", got, home)
	}
}

func TestIsolateFailsWhenTheGoCommandCannotSay(t *testing.T) {
	restoreAfter(t)
	t.Setenv("GOCACHE", "")
	before := os.Getenv("HOME")
	fakeGo(t, "echo broken >&2; exit 3")
	err := isolate(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "go env") || !strings.Contains(err.Error(), "broken") {
		t.Errorf("isolate = %v, want the go command's failure with what it wrote", err)
	}
	if got := os.Getenv("HOME"); got != before {
		t.Errorf("HOME moved to %q although isolation failed", got)
	}
	fakeGo(t, "echo one-line")
	t.Setenv("GOPATH", "")
	if err := isolate(t.TempDir()); err == nil || !strings.Contains(err.Error(), "printed 1 lines") {
		t.Errorf("isolate = %v, want it to refuse an answer of the wrong length", err)
	}
}

func TestMainIsolatesRunsAndRemovesTheHome(t *testing.T) {
	restoreAfter(t)
	t.Setenv(isolation.Env, "")
	t.Setenv(wltest.SessionEnv, "")
	outer := os.Getenv("HOME")
	var home string
	code := Main(func() int {
		home = os.Getenv("HOME")
		if info, err := os.Stat(filepath.Join(home, "run")); err != nil || !info.IsDir() {
			t.Errorf("the runtime dir during the run: %v, %v", info, err)
		}
		if got := os.Getenv(isolation.Env); got != home {
			t.Errorf("%s = %q during the run, want the home %q", isolation.Env, got, home)
		}
		return 7
	})
	if code != 7 {
		t.Errorf("Main = %d, want the run's 7", code)
	}
	if home == "" || home == outer {
		t.Fatalf("the run saw HOME=%q, want a fresh one (outside it is %q)", home, outer)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("the home %s after Main: %v, want it removed", home, err)
	}
}

func TestMainKeepsTheHomeAndEveryTemporaryOnATmpfs(t *testing.T) {
	restoreAfter(t)
	t.Setenv(isolation.Env, "")
	t.Setenv(wltest.SessionEnv, "")
	t.Setenv(goTmpEnv, os.TempDir())
	var scratch string
	code := Main(func() int {
		for _, dir := range []string{os.Getenv("HOME"), os.TempDir(), os.Getenv(goTmpEnv)} {
			var st unix.Statfs_t
			if err := unix.Statfs(dir, &st); err != nil || st.Type != unix.TMPFS_MAGIC {
				t.Errorf("%q during the run: statfs %v, type %#x, want a tmpfs", dir, err, st.Type)
			}
		}
		scratch = filepath.Dir(os.TempDir())
		return 0
	})
	if code != 0 {
		t.Fatalf("Main = %d", code)
	}
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Errorf("the scratch directory %s after Main: %v, want it removed", scratch, err)
	}
}

func TestMainRefusesAScratchFileSystemThatIsNoTmpfs(t *testing.T) {
	restoreAfter(t)
	t.Setenv(isolation.Env, "")
	ran := false
	if code := mainOn(kernfs.Proc, func() int { ran = true; return 0 }); code == 0 || ran {
		t.Fatalf("mainOn(/proc) = %d, ran %v: want a failure before the tests run", code, ran)
	}
}

func TestAScratchFileSystemMustBeAnExecutableTmpfs(t *testing.T) {
	for _, c := range []struct {
		name string
		st   unix.Statfs_t
		ok   bool
	}{
		{"an executable tmpfs", unix.Statfs_t{Type: unix.TMPFS_MAGIC, Flags: unix.ST_NOSUID | unix.ST_NODEV}, true},
		{"a noexec tmpfs", unix.Statfs_t{Type: unix.TMPFS_MAGIC, Flags: unix.ST_NOSUID | unix.ST_NODEV | unix.ST_NOEXEC}, false},
		{"a btrfs", unix.Statfs_t{Type: unix.BTRFS_SUPER_MAGIC}, false},
	} {
		if err := scratchUsable("/scratch", c.st); (err == nil) != c.ok {
			t.Errorf("%s: scratchUsable = %v, want ok %v", c.name, err, c.ok)
		}
	}
}

func TestMainRunsTheChildOfAnIsolatedTestAsItIs(t *testing.T) {
	restoreAfter(t)
	parent := t.TempDir()
	t.Setenv(isolation.Env, parent)
	t.Setenv("HOME", parent)
	t.Setenv(wldisplay.Env, "wayland-of-the-parent")
	before := os.Environ()
	code := Main(func() int {
		if got := os.Environ(); !slices.Equal(got, before) {
			t.Errorf("the environment of an isolated test's child changed:\n%q\nwant\n%q", got, before)
		}
		return 3
	})
	if code != 3 {
		t.Errorf("Main = %d, want the run's 3", code)
	}
	if _, err := os.Stat(parent); err != nil {
		t.Errorf("the parent's home after the child ran: %v", err)
	}
}

func TestMainReadsEnglishWhateverTheHostSpeaks(t *testing.T) {
	restoreAfter(t)
	t.Setenv(isolation.Env, "")
	t.Setenv(wltest.SessionEnv, "")
	t.Setenv(languageEnv, "de_DE:fr")
	var during string
	if code := Main(func() int { during = os.Getenv(languageEnv); return 0 }); code != 0 {
		t.Fatalf("Main = %d, want the run's 0", code)
	}
	if during != testLanguage {
		t.Errorf("%s = %q during the run on a German host, want %q", languageEnv, during, testLanguage)
	}
}

func TestMainKeepsTheLanguageAnIsolatedParentChose(t *testing.T) {
	restoreAfter(t)
	t.Setenv(isolation.Env, t.TempDir())
	t.Setenv(languageEnv, "fr")
	var during string
	if code := Main(func() int { during = os.Getenv(languageEnv); return 0 }); code != 0 {
		t.Fatalf("Main = %d, want the run's 0", code)
	}
	if during != "fr" {
		t.Errorf("%s = %q in the child of an isolated test, want the parent's fr", languageEnv, during)
	}
}

func TestTheIsolatedTestBinaryReadsEnglish(t *testing.T) {
	if got := os.Getenv(languageEnv); got != testLanguage {
		t.Errorf("%s = %q in an isolated test binary, want %q", languageEnv, got, testLanguage)
	}
}

func TestWithoutSessionKeepsOnlyTheRest(t *testing.T) {
	environ := []string{"PATH=/bin", wldisplay.Env + "=wayland-1", wmipc.SocketEnv + "=/run/lys.sock", "WAYLAND_DISPLAYS=x", compositor.SwaySocketEnv, remote.Env + "=pipewire-0", "HOME=/home/u"}
	got := WithoutSession(environ)
	if want := []string{"PATH=/bin", "WAYLAND_DISPLAYS=x", "HOME=/home/u"}; !slices.Equal(got, want) {
		t.Errorf("WithoutSession = %q, want %q", got, want)
	}
	if environ[1] != wldisplay.Env+"=wayland-1" {
		t.Errorf("WithoutSession changed its argument: %q", environ)
	}
}

func TestTheGuardFailsASessionBusThatAnswers(t *testing.T) {
	dbustest.Session(t)
	wantOnly(t, guard(t), "a session bus answers")
}

func TestTheGuardFailsASystemBusThatAnswers(t *testing.T) {
	dbustest.Start(t).UseAsSystemBus(t)
	wantOnly(t, guard(t), "a system bus answers")
}

func TestTheGuardFailsACompositorThatAnswers(t *testing.T) {
	ln := wltest.LoopbackDisplay(t, "wayland-host")
	defer func() { _ = ln.Close() }()
	errs := guard(t)
	if len(errs) != 2 || !strings.Contains(errs[0], "names a display") || !strings.Contains(errs[1], "a compositor answers at wayland-host") {
		t.Errorf("the guard said %q, want the display named and answering", errs)
	}
}

func TestTheGuardFailsASoundServerThatAnswers(t *testing.T) {
	t.Setenv(native.ServerEnv, pulsetest.New(t).Addr())
	wantOnly(t, guard(t), "a sound server answers")
}

func TestTheGuardFailsAnEndpointLeftToGuess(t *testing.T) {
	for _, k := range []string{xdg.RuntimeDirEnv, dbusx.SessionBusEnv, dbusx.SystemBusEnv, native.ServerEnv} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, "")
			wantOnly(t, guard(t), k+" is unset")
		})
	}
}

func TestTheGuardFailsAnEndpointInTheHostsRuntimeDir(t *testing.T) {
	host := hostRuntimeDir()
	for _, c := range [][2]string{
		{xdg.RuntimeDirEnv, host},
		{dbusx.SessionBusEnv, "unix:path=" + host + "/bus"},
		{dbusx.SystemBusEnv, "unix:path=" + host + "/system-bus"},
		{native.ServerEnv, "unix:" + host + "/pulse/native"},
		{wldisplay.Env, host + "/wayland-1"},
		{remote.Env, host + "/pipewire-0"},
		{remote.RuntimeDirEnv, host},
		{native.RuntimePathEnv, host + "/pulse"},
	} {
		t.Run(c[0], func(t *testing.T) {
			t.Setenv(c[0], c[1])
			wantOnly(t, guard(t), c[0]+"="+strconv.Quote(c[1])+" is in the host's runtime directory")
		})
	}
}

func TestARunThatMayStartCompositorsKeepsNoSessionOfTheHosts(t *testing.T) {
	restoreAfter(t)
	t.Setenv(wltest.SessionEnv, "")
	t.Setenv(wltest.HeadlessEnv, "1")
	t.Setenv(xdg.RuntimeDirEnv, hostRuntimeDir())
	t.Setenv(wldisplay.Env, "wayland-host")
	wantOnly(t, verdictOf(t), "is in the host's runtime directory")
	if err := isolate(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if errs := verdictOf(t); len(errs) != 0 {
		t.Errorf("isolated, the guard says %q", errs)
	}
}

func recipeSession(t *testing.T, dir string, env map[string]string) (home string) {
	t.Helper()
	restoreAfter(t)
	for _, k := range slices.Concat(sessionEnv[:], []string{dbusx.SessionBusEnv}) {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(wltest.SessionEnv, dir)
	t.Setenv(xdg.RuntimeDirEnv, dir)
	for k, v := range env {
		t.Setenv(k, v)
	}
	home = t.TempDir()
	if err := isolate(home); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestASessionARecipeNamedStaysAndPassesTheGuardWhereverItLies(t *testing.T) {
	for _, c := range []struct{ name, dir string }{
		{"a directory of the recipe's", t.TempDir()},
		{"the runtime directory of the user, as in a VM", hostRuntimeDir()},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := recipeSession(t, c.dir, map[string]string{wldisplay.Env: "wayland-1", compositor.HyprlandSocketEnv: "recipe"})
			for k, want := range map[string]string{
				xdg.RuntimeDirEnv: c.dir, wldisplay.Env: "wayland-1", compositor.HyprlandSocketEnv: "recipe",
				dbusx.SessionBusEnv: busAddress(home + "/session-bus"), dbusx.SystemBusEnv: busAddress(home + "/system-bus"),
				native.ServerEnv: "unix:" + c.dir + "/pulse/native", "HOME": home,
			} {
				if got := os.Getenv(k); got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
			if errs := verdictOf(t); len(errs) != 0 {
				t.Errorf("the guard fails the session the recipe named: %q", errs)
			}
		})
	}
}

func TestIsolateKeepsTheSessionBusARecipeNamed(t *testing.T) {
	dir := t.TempDir()
	bus := "unix:path=" + dir + "/bus,guid=0123"
	recipeSession(t, dir, map[string]string{dbusx.SessionBusEnv: bus})
	if got := os.Getenv(dbusx.SessionBusEnv); got != bus {
		t.Errorf("%s = %q, want the recipe's %q", dbusx.SessionBusEnv, got, bus)
	}
	if errs := verdictOf(t); len(errs) != 0 {
		t.Errorf("the guard fails the recipe's own session bus: %q", errs)
	}
}

func TestTheGuardHoldsEveryEndpointToTheSessionARecipeNamed(t *testing.T) {
	host := hostRuntimeDir()
	for _, c := range []struct {
		key, value, want string
	}{
		{xdg.RuntimeDirEnv, host, xdg.RuntimeDirEnv + "=" + strconv.Quote(host) + " is not the session"},
		{dbusx.SessionBusEnv, "unix:path=" + host + "/bus", "lies outside the session"},
		{dbusx.SystemBusEnv, "unix:path=/run/dbus/system_bus_socket", "lies outside the session"},
		{native.ServerEnv, "unix:" + host + "/pulse/native", "lies outside the session"},
		{wldisplay.Env, host + "/wayland-0", "lies outside the session"},
		{remote.Env, host + "/pipewire-0", "lies outside the session"},
		{remote.RuntimeDirEnv, host, "lies outside the session"},
		{native.RuntimePathEnv, host + "/pulse", "lies outside the session"},
		{dbusx.SessionBusEnv, "", dbusx.SessionBusEnv + " is unset"},
		{dbusx.SystemBusEnv, "", dbusx.SystemBusEnv + " is unset"},
		{native.ServerEnv, "", native.ServerEnv + " is unset"},
	} {
		t.Run(c.key+"="+c.value, func(t *testing.T) {
			dir := t.TempDir()
			recipeSession(t, dir, nil)
			t.Setenv(c.key, c.value)
			wantOnly(t, verdictOf(t), c.want)
		})
	}
}

func TestTheGuardTakesASessionDirectoryThatOnlyStartsLikeTheNamedOneForAnother(t *testing.T) {
	dir := t.TempDir()
	recipeSession(t, dir, nil)
	t.Setenv(dbusx.SessionBusEnv, "unix:path="+dir+"-of-the-desktop/bus")
	wantOnly(t, verdictOf(t), "lies outside the session")
	t.Setenv(dbusx.SessionBusEnv, "unix:path=/elsewhere"+dir+"/bus")
	wantOnly(t, verdictOf(t), "lies outside the session")
}

func TestTheGuardFailsASystemBusThatAnswersInASessionARecipeNamed(t *testing.T) {
	dir := sockdir.Dir(t)
	recipeSession(t, dir, nil)
	t.Setenv(dbusx.SystemBusEnv, dbustest.StartAt(t, filepath.Join(dir, "system-bus")).Address)
	wantOnly(t, verdictOf(t), "a system bus answers")
}

func TestASessionARecipeNamedWithNoTestHomeOwnsOnlyItsDirectory(t *testing.T) {
	dir := t.TempDir()
	recipeSession(t, dir, nil)
	t.Setenv(isolation.Env, "")
	errs := verdictOf(t)
	if len(errs) != 2 || !strings.Contains(errs[0], dbusx.SessionBusEnv) || !strings.Contains(errs[1], dbusx.SystemBusEnv) {
		t.Errorf("without a test home the guard said %q, want the buses Main pinned there refused", errs)
	}
}

func TestAloneRunsTheTestInAProcessOfItsOwn(t *testing.T) {
	if !Alone(t) {
		return
	}
	if os.Getenv(aloneEnv) != t.Name() {
		t.Fatal("the test went on outside its own process")
	}
}

const aloneProbeEnv = "LYS_TEST_ALONE_PROBE"

func TestAloneProbeThatFails(t *testing.T) {
	if os.Getenv(aloneProbeEnv) == "" {
		t.Skip("run by TestAloneFailsWhenTheTestFailsAlone")
	}
	if !Alone(t) {
		return
	}
	t.Fatal("failing on purpose")
}

func TestAloneFailsWhenTheTestFailsAlone(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestAloneProbeThatFails$", "-test.count=1")
	cmd.Env = append(os.Environ(), aloneProbeEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "in a process of its own") || !strings.Contains(string(out), "failing on purpose") {
		t.Fatalf("a test failing alone gave %v:\n%s", err, out)
	}
}
