package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/posixsh"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xdg"
)

const testMainEnv = "LYS_LOGIN_DAEMON_TEST_MAIN"

var realHome, realCacheHome = os.Getenv("HOME"), os.Getenv(xdg.CacheHomeEnv)

// TestMain lets the test binary be lys-login-daemon: the tests re-exec it
// with testMainEnv set, against a scratch home either way.
func TestMain(m *testing.M) {
	if os.Getenv(testMainEnv) == "1" {
		main()
		os.Exit(0)
	}
	if mode := os.Getenv(mainThreadProbeEnv); mode != "" {
		os.Exit(probeMainThread(mode))
	}
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheDaemonLinksNoScreen(t *testing.T) {
	const lys = "github.com/stubbedev/lys/"
	deps := testbuild.Dependencies(t, ".", "HOME="+realHome, xdg.CacheHomeEnv+"="+realCacheHome)
	for _, dep := range deps {
		if slices.ContainsFunc([]string{"ui", "lib/gpu", "desktop/imagedecode", "desktop/styling", "desktop/i18n", "login/internal/greeter", "login/internal/lock"}, func(screen string) bool {
			return dep == lys+screen || strings.HasPrefix(dep, lys+screen+"/")
		}) {
			t.Errorf("lys-login-daemon links %s", dep)
		}
	}
	if !slices.Contains(deps, lys+"login/internal/dm") {
		t.Error("lys-login-daemon does not link login/internal/dm: the check above lists nothing")
	}
}

func TestADaemonWithNothingToLogIntoSaysSo(t *testing.T) {
	empty := t.TempDir()
	code, out := runSelf(t, "run", "--vt", "7", "--compositor", "/nonexistent/lys-wm", "--", "--config", filepath.Join(empty, "none.yaml"), "--state", filepath.Join(empty, "last"), "--sessions", empty, "--xsessions", empty)
	if code != 2 || !strings.Contains(out, "no sessions to log into") || !strings.Contains(out, empty) || !strings.Contains(out, "no `-- <argv>` fallback session") {
		t.Errorf("exit %d: %s; want 2 and the empty session dirs named", code, out)
	}
}

func TestADaemonWithoutTheLoginScreenBesideItDoesNotStart(t *testing.T) {
	code, out := runSelf(t, "run", "--runtime-dir", filepath.Join(t.TempDir(), "run"), "--", "--", posixsh.Path)
	if code != 1 || !strings.Contains(out, "the greeter's program") || !strings.Contains(out, "/lys-login") {
		t.Errorf("exit %d: %s; want 1 and the missing lys-login named", code, out)
	}
}

func TestAnUnknownModeIsAUsageError(t *testing.T) {
	for _, args := range [][]string{nil, {"daemon"}, {"greet"}} {
		if code, out := runSelf(t, args...); code != 2 || !strings.Contains(out, usage) {
			t.Errorf("lys-login-daemon %q: exit %d: %s", args, code, out)
		}
	}
}
