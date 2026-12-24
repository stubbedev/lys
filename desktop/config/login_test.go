package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/login/program"
)

func TestLoginDefaults(t *testing.T) {
	l := DefaultsLogin()
	if !l.Lock.Enabled || l.Lock.LockOnStart || l.Background.Mode != BackgroundColor || l.Background.Color.String() != "#000000" ||
		l.Lock.PamService != identity.Name || !l.Greeter.ShowUserList || l.Greeter.CursorSize != 24 {
		t.Errorf("defaults = %+v", l)
	}
	at := time.Date(2026, 3, 5, 9, 7, 0, 0, time.UTC)
	if got := l.ClockFormat.Layout().Format(at) + " " + l.DateFormat.Layout().Format(at); got != "09:07 Thursday, March 5" {
		t.Errorf("default formats render %q", got)
	}
}

func TestLoginSectionLoads(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", `login:
  background-mode: image
  background-image: /srv/lock.png
  background-color: "#1e1e2e80"
  clock-format: "%I:%M"
  lock:
    lock-on-start: true
    pam-service: login
  greeter:
    show-power-buttons: false
`)
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l := cfg.Login
	if !l.Lock.LockOnStart || l.Background.Mode != BackgroundImage || l.Background.ImagePath("/wall.png") != "/srv/lock.png" ||
		l.Background.Color.String() != "#1e1e2e80" || l.ClockFormat.String() != "%I:%M" || l.Lock.PamService != "login" ||
		l.Greeter.ShowPowerButtons {
		t.Errorf("login = %+v", l)
	}
}

// The former lock and greeter sections still load, each key moved to its
// place in login with a warning naming both; where both set a shared key
// the lock screen's value wins, login's own keys beat both, and a key the
// old sections never had is dropped with a warning.
func TestLockAndGreeterSectionsMoveIntoLogin(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", `lock:
  lock-on-start: true
  blur: 8
  show-clock: false
  pam-service: login
greeter:
  show-clock: true
  clock-format: "%I:%M"
  show-user-list: false
  cursor-size: 32
  bogus: 1
login:
  date-format: "%d"
  lock:
    grace-period-ms: 500
`)
	var cfg *Config
	out := logged(t, func() {
		var err error
		if cfg, err = LoadFile(path); err != nil {
			t.Fatal(err)
		}
	})
	l := cfg.Login
	if !l.Lock.LockOnStart || l.Blur.Sigma() != 8 || l.ShowClock || l.Lock.PamService != "login" ||
		l.ClockFormat.String() != "%I:%M" || l.Greeter.ShowUserList || l.Greeter.CursorSize != 32 ||
		l.DateFormat.String() != "%d" || l.Lock.GracePeriodMS != 500 {
		t.Errorf("migrated login = %+v", l)
	}
	for _, want := range []string{
		"lock.lock-on-start moved to login.lock.lock-on-start",
		"greeter.show-user-list moved to login.greeter.show-user-list",
		"greeter.show-clock is ignored: login.show-clock is set",
		"greeter.bogus is not a login screen setting",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log misses %q:\n%s", want, out)
		}
	}
	// A config already in the new shape loads without a word.
	path = writeFile(t, t.TempDir(), "config.yaml", "login:\n  show-clock: false\n")
	if out := logged(t, func() { _, _ = LoadFile(path) }); strings.Contains(out, "login") {
		t.Errorf("the new shape warned: %s", out)
	}
}

// The migration copies: the parsed tree it was handed is left as it was.
func TestMigrateLoginLeavesItsInputAlone(t *testing.T) {
	inner := map[string]any{"show-clock": false}
	tree := map[string]any{"lock": map[string]any{"pam-service": "login"}, "login": map[string]any{"lock": inner}}
	got := migrateLogin(tree).(map[string]any)
	if _, ok := tree["lock"]; !ok || len(inner) != 1 {
		t.Errorf("the input changed: %v", tree)
	}
	if !hasPath(got, "login.lock.pam-service") || !hasPath(got, "login.lock.show-clock") || hasPath(got, "lock") {
		t.Errorf("migrated = %v", got)
	}
}

// A bad value is a diagnostic for its field alone: the field keeps its
// default and the rest of the section applies (apply_config_layer).
func TestLoginBadValuesKeepTheirDefaults(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", `login:
  background-color: "#12345g"
  clock-format: "%Q"
  background-mode: mirror
  lock:
    pam-service: login
`)
	cfg, err := LoadFile(path)
	if err == nil {
		t.Fatal("bad values: want diagnostics")
	}
	for _, key := range []string{"login.background-color", "login.clock-format", "login.background-mode"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("diagnostics %q miss %s", err, key)
		}
	}
	l := cfg.Login
	if l.Background.Color.String() != "#000000" || l.ClockFormat.String() != "%H:%M" || l.Background.Mode != BackgroundColor {
		t.Errorf("bad fields did not keep their defaults: %+v", l)
	}
	if l.Lock.PamService != "login" {
		t.Errorf("a good field beside bad ones was dropped: %q", l.Lock.PamService)
	}
}

func TestBackgroundImagePath(t *testing.T) {
	for _, tc := range []struct {
		mode LockBackground
		want string
	}{{BackgroundColor, ""}, {BackgroundImage, "/img.png"}, {BackgroundWallpaper, "/wall.png"}} {
		b := Background{Mode: tc.mode, Image: "/img.png"}
		if got := b.ImagePath("/wall.png"); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.mode, got, tc.want)
		}
	}
}

// greeterFiles is a system config directory and a runtime file apart
// from it, as the greeter has them.
func greeterFiles(t *testing.T) (configDir, runtimePath string) {
	t.Helper()
	return t.TempDir(), filepath.Join(t.TempDir(), "greeter", "runtime.yaml")
}

func TestLoadGreeterLayers(t *testing.T) {
	dir, runtimePath := greeterFiles(t)
	path := writeFile(t, dir, "config.yaml", "login:\n  greeter:\n    cursor-theme: Adwaita\n    show-user-list: false\n")
	writeFile(t, filepath.Dir(runtimePath), "runtime.yaml", "login:\n  greeter:\n    show-user-list: true\nbar:\n  location: bottom\n")
	cfg, err := LoadGreeter(path, runtimePath, func(Diagnostic) {})
	if err != nil {
		t.Fatal(err)
	}
	g := cfg.Login.Greeter
	if g.CursorTheme != "Adwaita" || g.CursorSize != 24 || !g.MatchCursor {
		t.Errorf("cursor = %q %d match=%v, want the config theme, the default size, matching the session", g.CursorTheme, g.CursorSize, g.MatchCursor)
	}
	if !g.ShowUserList {
		t.Error("the runtime file did not override config.yaml")
	}
	// The whole runtime file is the runtime layer, as the greeter's load.
	if cfg.Bar.Location != LocationBottom {
		t.Errorf("runtime bar was not applied: %s", cfg.Bar.Location)
	}
}

// The greeter's config is a system file it only reads: a missing one
// is the defaults with no error, and nothing is created for it.
func TestLoadGreeterWithoutFilesIsTheDefaultsAndWritesNothing(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, identity.Name)
	cfg, err := LoadGreeter(filepath.Join(dir, "config.yaml"), filepath.Join(root, program.Login, "greeter", "runtime.yaml"), func(Diagnostic) {})
	if err != nil {
		t.Fatalf("missing greeter config: %v", err)
	}
	if cfg == nil || cfg.Login.Greeter.CursorSize != 24 {
		t.Fatalf("missing greeter config: cfg %+v", cfg)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Errorf("loading a missing greeter config wrote %v (%v)", entries, err)
	}
}

// A runtime file apply-config wrote is the greeter's even without a
// config.yaml, and that config.yaml is still not created.
func TestLoadGreeterReadsARuntimeWithoutAConfig(t *testing.T) {
	dir, runtimePath := greeterFiles(t)
	writeFile(t, filepath.Dir(runtimePath), "runtime.yaml", "login:\n  greeter:\n    cursor-size: 32\n")
	path := filepath.Join(dir, "config.yaml")
	cfg, err := LoadGreeter(path, runtimePath, func(Diagnostic) {})
	if err != nil {
		t.Fatal(err)
	}
	if g := cfg.Login.Greeter; g.CursorSize != 32 {
		t.Errorf("cursor size = %d, want the runtime value", g.CursorSize)
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("config.yaml was created: %v", err)
	}
}

// A runtime.yaml still beside the config, where lys-login wrote the
// greeter's overrides before they moved, is reported and applies to
// nothing; the runtime file the greeter reads now still does.
func TestLoadGreeterReportsARuntimeLeftBesideTheConfig(t *testing.T) {
	dir, runtimePath := greeterFiles(t)
	path := writeFile(t, dir, "config.yaml", "login:\n  show-clock: false\n")
	former := writeFile(t, dir, "runtime.yaml", "login:\n  show-clock: true\n")
	writeFile(t, filepath.Dir(runtimePath), "runtime.yaml", "login:\n  greeter:\n    cursor-size: 32\n")
	cfg, err := LoadGreeter(path, runtimePath, func(Diagnostic) {})
	if err == nil || !strings.Contains(err.Error(), former+" is no longer read: lys-login moves it to "+runtimePath) {
		t.Errorf("a runtime.yaml beside the config: %v", err)
	}
	if cfg.Login.ShowClock || cfg.Login.Greeter.CursorSize != 32 {
		t.Errorf("show-clock %v, cursor size %d: want the former file ignored and the runtime file applied", cfg.Login.ShowClock, cfg.Login.Greeter.CursorSize)
	}

	cfg, err = LoadGreeter(path, former, func(Diagnostic) {})
	if err != nil || !cfg.Login.ShowClock {
		t.Errorf("a runtime file named beside the config is the runtime layer: show-clock %v, %v", cfg.Login.ShowClock, err)
	}
}

// An existing greeter config that cannot be read is still an error,
// and so is a missing import: only the main file may be absent.
func TestLoadGreeterReportsAnUnreadableConfig(t *testing.T) {
	dir, runtimePath := greeterFiles(t)
	path := writeFile(t, dir, "config.yaml", "login:\n  show-clock: false\n")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(path); err == nil {
		_ = f.Close()
		t.Skip("running as root: mode 0 does not stop the read")
	}
	cfg, err := LoadGreeter(path, runtimePath, func(Diagnostic) {})
	if err == nil || !strings.Contains(err.Error(), "cannot read file") {
		t.Errorf("unreadable greeter config: %v", err)
	}
	if !cfg.Login.ShowClock {
		t.Error("the unreadable config layer applied")
	}

	imports := writeFile(t, t.TempDir(), "config.yaml", "imports: [absent]\n")
	if _, err := LoadGreeter(imports, runtimePath, func(Diagnostic) {}); err == nil || !strings.Contains(err.Error(), "cannot import") {
		t.Errorf("missing import in the greeter config: %v", err)
	}
}

// A system runtime.toml from before the YAML switch is reported, not
// silently dropped.
func TestLoadGreeterReportsALegacyRuntimeTOML(t *testing.T) {
	dir, runtimePath := greeterFiles(t)
	path := writeFile(t, dir, "config.yaml", "login:\n  show-clock: false\n")
	legacy := writeFile(t, dir, "runtime.toml", "[login]\nshow-clock = true\n")
	cfg, err := LoadGreeter(path, runtimePath, func(Diagnostic) {})
	if err == nil || !strings.Contains(err.Error(), legacy+" is TOML, which lys-shell no longer reads: convert it to "+runtimePath) {
		t.Errorf("legacy runtime.toml: %v", err)
	}
	if cfg.Login.ShowClock {
		t.Error("the TOML runtime layer applied")
	}
}

func TestLoadGreeterReadsTheFormerCursorKeys(t *testing.T) {
	dir, runtimePath := greeterFiles(t)
	path := writeFile(t, dir, "config.yaml", "greeter:\n  cursor-size: 48\n")
	cfg, _ := LoadGreeter(path, runtimePath, func(Diagnostic) {})
	if g := cfg.Login.Greeter; g.CursorSize != 48 {
		t.Errorf("cursor size = %d, want the former section's", g.CursorSize)
	}
}

// The greeter counts no failed attempts, so pushing the counters to it
// would claim an effect they do not have; everything it does read goes.
func TestGreeterApplyKeysHoldOnlyWhatTheGreeterReads(t *testing.T) {
	for _, key := range []string{"max-attempts", "show-failed-attempts"} {
		if slices.Contains(GreeterApplyKeys, key) {
			t.Errorf("%s is the lock screen's alone but is pushed to the greeter", key)
		}
	}
	for _, key := range []string{"background-mode", "show-clock", "greeter.show-user-list", "greeter.cursor-theme"} {
		if !slices.Contains(GreeterApplyKeys, key) {
			t.Errorf("%s configures the greeter but is not pushed to it", key)
		}
	}
}
