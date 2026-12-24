package greeteroptions

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/internal/greeterstate"
)

func envOf(vars map[string]string) xdg.Env {
	return func(name string) string { return vars[name] }
}

func TestParse(t *testing.T) {
	greetd := UserDefaults(envOf(map[string]string{"HOME": "/var/lib/greetd"}))
	o, err := Parse(greetd, []string{"--", "niri", "--session"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(o.Command, []string{"niri", "--session"}) || o.ConfigPath != config.GreeterConfigPath || o.RuntimePath != config.GreeterRuntimePath {
		t.Errorf("command after --: %+v", o)
	}
	if !slices.Equal(o.SessionDirs, []string{"/usr/local/share/wayland-sessions", "/usr/share/wayland-sessions"}) ||
		!slices.Equal(o.XSessionDirs, []string{"/usr/local/share/xsessions", "/usr/share/xsessions"}) {
		t.Errorf("default dirs: %v %v", o.SessionDirs, o.XSessionDirs)
	}

	o, err = Parse(UserDefaults(envOf(map[string]string{xdg.DataDirsEnv: "/data", xdg.StateHomeEnv: "/state", "HOME": "/home/g"})), []string{
		"--config", "/tmp/c.yaml", "--runtime", "/tmp/r.yaml", "--env", logind.SessionTypeEnv + "=wayland",
		"--sessions", "/a", "--sessions", "/b", "--xsessions", "/x", "--state", "/run/g/last", "--", "sway",
	})
	if err != nil {
		t.Fatal(err)
	}
	if o.ConfigPath != "/tmp/c.yaml" || o.RuntimePath != "/tmp/r.yaml" || !reflect.DeepEqual(o.Env, []string{logind.SessionTypeEnv + "=wayland"}) ||
		!reflect.DeepEqual(o.SessionDirs, []string{"/a", "/b"}) || !reflect.DeepEqual(o.XSessionDirs, []string{"/x"}) ||
		o.StatePath != "/run/g/last" || !reflect.DeepEqual(o.Command, []string{"sway"}) {
		t.Errorf("full parse: %+v", o)
	}
	if greeterstate.LastUserPath(o.StatePath) != "/run/g/last-user" {
		t.Errorf("last-user path = %s", greeterstate.LastUserPath(o.StatePath))
	}

	o, err = Parse(greetd, []string{"--system-account", "spare", "--system-account", "temp_root"})
	if err != nil || !slices.Equal(o.SystemAccounts, []string{"spare", "temp_root"}) {
		t.Errorf("system accounts: %+v, %v", o.SystemAccounts, err)
	}

	for _, bad := range [][]string{{"--config"}, {"--runtime"}, {"--env", "NOEQUALS"}, {"--bogus"}, {"--sessions"}, {"--state"}, {"--system-account"}, {"--system-account", ""}} {
		requireUsageError(t, greetd, bad, "")
	}
}

func requireUsageError(t *testing.T, d Defaults, args []string, naming string) {
	t.Helper()
	_, err := Parse(d, args)
	var usage UsageError
	if !errors.As(err, &usage) || !strings.Contains(err.Error(), "usage: lys-login greet") || !strings.Contains(err.Error(), naming) {
		t.Errorf("Parse(%q) = %v, want a usage error naming %q", args, err, naming)
	}
}

func TestAGreeterOfItsOwnAccountKeepsItsStateUnderItsStateDirectory(t *testing.T) {
	for _, c := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{xdg.StateHomeEnv, map[string]string{xdg.StateHomeEnv: "/state", "HOME": "/var/lib/greetd"}, "/state/lys-greeter/last-session"},
		{"HOME", map[string]string{"HOME": "/var/lib/greetd"}, "/var/lib/greetd/.local/state/lys-greeter/last-session"},
		{"a relative XDG_STATE_HOME", map[string]string{xdg.StateHomeEnv: "state", "HOME": "/var/lib/greetd"}, "/var/lib/greetd/.local/state/lys-greeter/last-session"},
	} {
		o, err := Parse(UserDefaults(envOf(c.env)), nil)
		if err != nil || o.StatePath != c.want {
			t.Errorf("%s: state default = %s, %v; want %s", c.name, o.StatePath, err, c.want)
		}
	}
}

func TestAGreeterWithNoStateDirectoryIsRefusedUnlessStateIsGiven(t *testing.T) {
	for _, env := range []map[string]string{nil, {xdg.StateHomeEnv: "state", "HOME": "greetd"}} {
		homeless := UserDefaults(envOf(env))
		requireUsageError(t, homeless, nil, "--state is not given, and neither XDG_STATE_HOME nor HOME holds an absolute path")
		o, err := Parse(homeless, []string{"--state", "/var/lib/lys-greeter/last-session"})
		if err != nil || o.StatePath != "/var/lib/lys-greeter/last-session" {
			t.Errorf("%v with --state: %+v, %v", env, o, err)
		}
	}
}

func TestTheDisplayManagersGreeterKeepsItsStateInItsOwnAccountsDirectory(t *testing.T) {
	for _, env := range []map[string]string{nil, {"HOME": "/root", xdg.StateHomeEnv: "/root/.local/state"}} {
		o, err := Parse(SystemDefaults(envOf(env)), nil)
		if err != nil || o.StatePath != "/var/lib/lys-greeter/last-session" {
			t.Errorf("%v: state default = %s, %v; want the greeter account's, never the display manager's own", env, o.StatePath, err)
		}
	}
}

func TestTheSessionDefaultsAreTheSystemDataDirectories(t *testing.T) {
	env := envOf(map[string]string{
		xdg.DataDirsEnv: "/run/current-system/sw/share:relative::/usr/share",
		xdg.DataHomeEnv: "/var/lib/greetd/data",
		"HOME":          "/var/lib/greetd",
	})
	for name, d := range map[string]Defaults{"its own account's": UserDefaults(env), "the display manager's": SystemDefaults(env)} {
		o, err := Parse(d, nil)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"/run/current-system/sw/share/wayland-sessions", "/usr/share/wayland-sessions"}; !slices.Equal(o.SessionDirs, want) {
			t.Errorf("%s Wayland session dirs %q, want %q: the system data directories alone, the absolute ones", name, o.SessionDirs, want)
		}
		if want := []string{"/run/current-system/sw/share/xsessions", "/usr/share/xsessions"}; !slices.Equal(o.XSessionDirs, want) {
			t.Errorf("%s X11 session dirs %q, want %q", name, o.XSessionDirs, want)
		}
	}
}

func TestNoSessionDirectoriesCanBeSaid(t *testing.T) {
	d := SystemDefaults(envOf(map[string]string{xdg.DataDirsEnv: "/data"}))
	o, err := Parse(d, []string{"--no-sessions", "--xsessions", "/x", "--", "sway"})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.SessionDirs) != 0 || !slices.Equal(o.XSessionDirs, []string{"/x"}) {
		t.Errorf("--no-sessions: %q %q, want no Wayland session dirs and /x", o.SessionDirs, o.XSessionDirs)
	}
	o, err = Parse(d, []string{"--no-xsessions"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(o.SessionDirs, []string{"/data/wayland-sessions"}) || len(o.XSessionDirs) != 0 {
		t.Errorf("--no-xsessions: %q %q, want the default Wayland session dirs and no X11 ones", o.SessionDirs, o.XSessionDirs)
	}
	requireUsageError(t, d, []string{"--no-sessions", "--sessions", "/a"}, "--no-sessions contradicts --sessions /a")
	requireUsageError(t, d, []string{"--xsessions", "/x", "--no-xsessions"}, "--no-xsessions contradicts --xsessions /x")
}

func TestARelativePathIsRefused(t *testing.T) {
	d := SystemDefaults(envOf(nil))
	for _, flag := range []string{"--config", "--runtime", "--sessions", "--xsessions", "--state"} {
		requireUsageError(t, d, []string{flag, "relative/path"}, flag+` requires an absolute path, not "relative/path"`)
	}
}

func TestTheCommandLineAnOptionsWritesParsesBackToItInAnyEnvironment(t *testing.T) {
	daemon := SystemDefaults(envOf(nil))
	greeters := map[string]Defaults{
		"the display manager's environment": daemon,
		"a PAM session's environment": UserDefaults(envOf(map[string]string{
			xdg.DataDirsEnv: "/run/current-system/sw/share", "HOME": "/var/empty", xdg.StateHomeEnv: "/var/empty/state",
		})),
		"an environment with no home": UserDefaults(envOf(nil)),
	}
	for _, args := range [][]string{
		nil,
		{"--", "sway", "--unsupported-gpu"},
		{"--no-sessions", "--no-xsessions", "--", "sway"},
		{"--config", "/etc/c.yaml", "--runtime", "/var/lib/l/runtime.yaml", "--state", "/var/lib/g/last", "--sessions", "/a", "--sessions", "/b", "--no-xsessions", "--env", "A=b", "--env", "C=d e", "--system-account", "spare", "--system-account", "temp_root", "--hand-over"},
	} {
		want, err := Parse(daemon, args)
		if err != nil {
			t.Fatal(err)
		}
		for name, d := range greeters {
			got, err := Parse(d, want.Args())
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%q written as %q parses in %s to %+v, %v; want %+v", args, want.Args(), name, got, err, want)
			}
		}
	}
}

func TestCachesLiveBesideTheStateAndNotInTheHome(t *testing.T) {
	t.Setenv("HOME", "/var/empty")
	t.Setenv(xdg.CacheHomeEnv, "/inherited/cache")
	if err := ApplyCacheDir("/var/lib/lys-greeter/last-session"); err != nil {
		t.Fatal(err)
	}
	got, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := "/var/lib/lys-greeter/cache"; got != want {
		t.Errorf("cache dir = %q, want %q", got, want)
	}
}

func TestOptionsSessions(t *testing.T) {
	empty := t.TempDir()
	o := Options{SessionDirs: []string{empty}, XSessionDirs: []string{filepath.Join(empty, "missing")}}
	if _, err := o.Sessions(); !errors.Is(err, ErrNoSessions) || !strings.Contains(err.Error(), empty) {
		t.Errorf("no session files and no fallback: %v, want ErrNoSessions naming the dirs", err)
	}
	o.Command = []string{"niri", "--session"}
	got, err := o.Sessions()
	if err != nil || len(got) != 1 || got[0].ID != "custom" || got[0].Name != "" || !reflect.DeepEqual(got[0].Exec, o.Command) {
		t.Errorf("fallback only: %+v, %v", got, err)
	}
}
