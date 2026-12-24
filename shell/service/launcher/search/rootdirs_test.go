package search

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/xdg"
)

func setXDGHomes(t *testing.T, configHome, cacheHome, dataHome string) {
	t.Helper()
	t.Setenv(xdg.ConfigHomeEnv, configHome)
	t.Setenv(xdg.CacheHomeEnv, cacheHome)
	t.Setenv(xdg.DataHomeEnv, dataHome)
}

// The root's directories are the XDG ones: the variable where it is an
// absolute path, under home where it is unset or relative, and the
// configured commands directory before either.
func TestTheRootsDirectoriesFollowXDG(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	home, configHome, cacheHome, dataHome := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	env := rootEnv(os.Getenv, home)
	for name, tc := range map[string]struct {
		configHome, cacheHome, dataHome string
		commands, recent                string
	}{
		"set": {
			configHome, cacheHome, dataHome,
			filepath.Join(configHome, identity.Name, "launcher", "commands"),
			filepath.Join(dataHome, "recently-used.xbel"),
		},
		"unset or relative": {
			"relative", "", "also/relative",
			filepath.Join(home, ".config", identity.Name, "launcher", "commands"),
			filepath.Join(home, ".local", "share", "recently-used.xbel"),
		},
	} {
		setXDGHomes(t, tc.configHome, tc.cacheHome, tc.dataHome)
		if dir, err := commandsDir("", home, env); err != nil || dir != tc.commands {
			t.Errorf("%s: commands in %q (%v), want %q", name, dir, err, tc.commands)
		}
		ic, err := IndexConfig(cfg, os.Getenv, home)
		if err != nil || ic.RecentPath != tc.recent || !slices.Equal(ic.Roots, []string{home}) {
			t.Errorf("%s: roots %q, recent files %q (%v), want %q and %q", name, ic.Roots, ic.RecentPath, err, home, tc.recent)
		}
	}
	if dir, err := commandsDir("~/cmds", home, env); err != nil || dir != filepath.Join(home, "cmds") {
		t.Errorf("configured commands in %q (%v), want them under home", dir, err)
	}
}

// With neither an XDG directory nor a home, the sources that need one
// are left out and logged instead of reading paths relative to the
// working directory, and without the shell's file index there are no
// files; a configured commands directory still serves.
func TestARootWithoutItsDirectoriesLeavesTheirSourcesOut(t *testing.T) {
	setXDGHomes(t, "", "", "")
	logged := logtest.Capture(t)
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchScripts, config.SearchFiles, config.SearchWeb}
	root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, Env: Env{}}, "")
	if len(root.Providers) != 1 {
		t.Errorf("%d providers without a home, want the web search alone", len(root.Providers))
	}
	if want := "launcher: no scripts: no commands directory"; !strings.Contains(logged.String(), want) {
		t.Errorf("logged %q, want %q", logged.String(), want)
	}
	if _, err := IndexConfig(cfg, os.Getenv, ""); err == nil {
		t.Error("an index without a directory of recent files was configured")
	}
	cfg.CommandsDir = t.TempDir()
	if root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, Env: Env{}}, ""); len(root.Providers) != 3 {
		t.Errorf("%d providers with a configured commands directory, want the script commands, the inline scripts and the web search", len(root.Providers))
	}
}

func TestTheRootReadsTheEnvironmentItIsGivenWithItsHome(t *testing.T) {
	given := map[string]string{xdg.DataHomeEnv: "/given/data", "HOME": "/elsewhere"}
	env := rootEnv(func(k string) string { return given[k] }, "/h")
	if got := env(xdg.DataHomeEnv); got != "/given/data" {
		t.Errorf("XDG_DATA_HOME reads %q, want the given environment's", got)
	}
	if got := env("HOME"); got != "/h" {
		t.Errorf("HOME reads %q, want the root's home over the environment's", got)
	}
}

// The apps source reads the applications directories it is given, and
// without any it is left out and logged rather than reading the
// process's own XDG data path.
func TestTheAppsSourceReadsTheApplicationDirsItIsGiven(t *testing.T) {
	logged := logtest.Capture(t)
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchApps}
	if root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, Env: Env{}}, t.TempDir()); len(root.Providers) != 0 {
		t.Errorf("%d providers without applications directories, want none", len(root.Providers))
	}
	if want := "launcher: no apps: no applications directories"; !strings.Contains(logged.String(), want) {
		t.Errorf("logged %q, want %q", logged.String(), want)
	}
	data := t.TempDir()
	writeDesktop(t, data, "given.desktop", "Given App")
	dir := filepath.Join(data, "applications")
	s := &sink{}
	root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, Env: Env{}, ApplicationDirs: []string{dir}}, t.TempDir())
	root.Query = "given"
	session(t, s, root, nil)
	until(t, s, "#"+SectionApps.Title(), "Given App")
}
