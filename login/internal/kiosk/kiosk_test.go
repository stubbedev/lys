package kiosk

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/uaccess"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/login/cursorrecord"
	"github.com/stubbedev/lys/login/internal/accounts"
	"github.com/stubbedev/lys/login/internal/greeterstate"
	"github.com/stubbedev/lys/login/internal/keyboard"
	"github.com/stubbedev/lys/login/internal/keyboard/keyboardtest"
	"github.com/stubbedev/lys/login/program"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestKioskConfigQuotesTheGreeter(t *testing.T) {
	got := Config{Greet: []string{"/nix/store/x/bin/lys-login", "greet", "--sessions", "/run/my sessions", `--env`, `A="b"`}, Cursor: cursorrecord.Cursor{Size: 24}}.YAML()
	want := "binds: []\n" + look + lid + "env:\n  XCURSOR_SIZE: \"24\"\nautostart:\n  - \"/nix/store/x/bin/lys-login greet --sessions '/run/my sessions' --env 'A=\\\"b\\\"'\"\n"
	if got != want {
		t.Errorf("kiosk config =\n%s\nwant\n%s", got, want)
	}
}

func TestKioskConfigDrawsNoBorder(t *testing.T) {
	var cfg struct {
		Borders struct {
			Width *int `yaml:"width"`
		} `yaml:"borders"`
	}
	if err := yaml.Unmarshal([]byte(Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Size: 24}}.YAML()), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Borders.Width == nil || *cfg.Borders.Width != 0 {
		t.Errorf("borders.width = %v, want 0 so lys-wm draws no border around the greeter", cfg.Borders.Width)
	}
}

// A kiosk config leaves out nothing lys-wm's default look would draw around
// the greeter or animate on the way to it.
func TestKioskConfigTurnsOffTheDefaultLook(t *testing.T) {
	var cfg struct {
		Gaps struct {
			Inner *int `yaml:"inner"`
			Outer *int `yaml:"outer"`
		} `yaml:"gaps"`
		Decoration struct {
			Rounding *int `yaml:"rounding"`
			Shadow   struct {
				Enabled *bool `yaml:"enabled"`
			} `yaml:"shadow"`
		} `yaml:"decoration"`
		Animations struct {
			Enabled *bool `yaml:"enabled"`
		} `yaml:"animations"`
	}
	if err := yaml.Unmarshal([]byte(Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Size: 24}}.YAML()), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Gaps.Inner == nil || *cfg.Gaps.Inner != 0 || cfg.Gaps.Outer == nil || *cfg.Gaps.Outer != 0 {
		t.Errorf("gaps = %+v, want 0 so the greeter reaches the edges", cfg.Gaps)
	}
	if cfg.Decoration.Rounding == nil || *cfg.Decoration.Rounding != 0 {
		t.Errorf("decoration.rounding = %v, want 0 so no corner shows lys-wm's background", cfg.Decoration.Rounding)
	}
	if cfg.Decoration.Shadow.Enabled == nil || *cfg.Decoration.Shadow.Enabled {
		t.Errorf("decoration.shadow.enabled = %v, want false", cfg.Decoration.Shadow.Enabled)
	}
	if cfg.Animations.Enabled == nil || *cfg.Animations.Enabled {
		t.Errorf("animations.enabled = %v, want false so the greeter does not fade in over lys-wm's background", cfg.Animations.Enabled)
	}
}

func TestKioskConfigLeavesTheLidToLogind(t *testing.T) {
	var cfg struct {
		LidAction *string `yaml:"lid_action"`
	}
	if err := yaml.Unmarshal([]byte(Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Size: 24}}.YAML()), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.LidAction == nil || *cfg.LidAction != "logind" {
		t.Errorf("lid_action = %v, want logind so lys-wm takes no lid inhibitor the greeter user may not hold", cfg.LidAction)
	}
}

// lys-wm draws the greeter's cursor, from the theme and size in the
// kiosk config's environment, which the greeter inherits.
func TestKioskConfigCarriesTheCursor(t *testing.T) {
	var cfg struct {
		Env map[string]string `yaml:"env"`
	}
	if err := yaml.Unmarshal([]byte(Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Theme: `Bibata "Ice"`, Size: 48}}.YAML()), &cfg); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{xcursor.ThemeEnv: `Bibata "Ice"`, xcursor.SizeEnv: "48"}; !reflect.DeepEqual(cfg.Env, want) {
		t.Errorf("env = %v, want %v", cfg.Env, want)
	}
	cfg.Env = nil
	if err := yaml.Unmarshal([]byte(Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Size: 24}}.YAML()), &cfg); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{xcursor.SizeEnv: "24"}; !reflect.DeepEqual(cfg.Env, want) {
		t.Errorf("no theme: env = %v, want %v, lys-wm's own theme", cfg.Env, want)
	}
}

type kioskKeyboard struct {
	Input struct {
		Keyboard map[string]string `yaml:"keyboard"`
	} `yaml:"input"`
	Env map[string]string `yaml:"env"`
}

func greeterKiosk(t *testing.T, s Sources) kioskKeyboard {
	t.Helper()
	var cfg kioskKeyboard
	if err := yaml.Unmarshal([]byte(Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Size: 24}, Keyboard: s.KeyboardNames()}.YAML()), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func keyboardSources(t *testing.T, localed func() (xkb.Names, error), xorg string) Sources {
	t.Helper()
	dir := t.TempDir()
	s := Sources{Keyboard: keyboard.Sources{Localed: localed, Xorg: filepath.Join(dir, "00-keyboard.conf"), Vconsole: filepath.Join(dir, "vconsole.conf")}}
	if xorg != "" {
		if err := os.WriteFile(s.Keyboard.Xorg, []byte(xorg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestTheKioskTypesWithLocaledsLayout(t *testing.T) {
	keyboardtest.XKBData(t)
	cfg := greeterKiosk(t, keyboardSources(t, keyboardtest.Localed(xkb.Names{Model: "pc105", Layout: "de,us", Variant: "nodeadkeys,", Options: "grp:alt_shift_toggle"}), `Option "XkbLayout" "fr"`))
	want := map[string]string{"model": "pc105", "layout": "de,us", "variant": "nodeadkeys,", "options": "grp:alt_shift_toggle"}
	if !reflect.DeepEqual(cfg.Input.Keyboard, want) {
		t.Errorf("input.keyboard = %v, want %v", cfg.Input.Keyboard, want)
	}
	for name := range cfg.Env {
		if strings.HasPrefix(name, "XKB_") {
			t.Errorf("the kiosk sets %s: lys-wm takes the layout from input.keyboard", name)
		}
	}
}

func TestWithoutLocaledTheKioskTypesWithTheXorgFilesLayout(t *testing.T) {
	keyboardtest.XKBData(t)
	cfg := greeterKiosk(t, keyboardSources(t, keyboardtest.NoLocaled, "Section \"InputClass\"\n  Option \"XkbLayout\" \"fr\"\nEndSection\n"))
	if want := map[string]string{"layout": "fr"}; !reflect.DeepEqual(cfg.Input.Keyboard, want) {
		t.Errorf("input.keyboard = %v, want %v", cfg.Input.Keyboard, want)
	}
}

func TestALayoutLysWMCannotCompileLeavesTheKioskOnItsDefault(t *testing.T) {
	keyboardtest.XKBData(t)
	logged := logtest.Capture(t)
	cfg := greeterKiosk(t, keyboardSources(t, keyboardtest.Localed(xkb.Names{Layout: "no-such-layout"}), ""))
	if cfg.Input.Keyboard != nil {
		t.Errorf("input.keyboard = %v, want none, so lys-wm still starts", cfg.Input.Keyboard)
	}
	if !strings.Contains(logged.String(), "no-such-layout") {
		t.Errorf("the refused layout was not logged: %q", logged.String())
	}
}

func TestNoSystemLayoutLeavesInputOut(t *testing.T) {
	if got := (Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Size: 24}}).YAML(); strings.Contains(got, "input:") {
		t.Errorf("a kiosk without a system layout names one:\n%s", got)
	}
}

func TestTheRememberedStickyAndSlowKeysReachTheKiosk(t *testing.T) {
	state := filepath.Join(t.TempDir(), "last-session")
	if err := greeterstate.SaveLast(greeterstate.AccessibilityPath(state), "sticky-keys\nslow-keys\nlarge-text\n"); err != nil {
		t.Fatal(err)
	}
	s := Sources{StatePath: state}
	var cfg kioskKeyboard
	if err := yaml.Unmarshal([]byte(Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Size: 24}, Keyboard: xkb.Names{Layout: "de"}, A11y: s.Accessibility()}.YAML()), &cfg); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"layout": "de", "sticky_keys": "true", "slow_keys": "300"}
	if !reflect.DeepEqual(cfg.Input.Keyboard, want) {
		t.Errorf("input.keyboard = %v, want %v", cfg.Input.Keyboard, want)
	}
	var bare kioskKeyboard
	if err := yaml.Unmarshal([]byte(Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Size: 24}, A11y: greeterstate.Accessibility{greeterstate.StickyKeys: true}}.YAML()), &bare); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"sticky_keys": "true"}; !reflect.DeepEqual(bare.Input.Keyboard, want) {
		t.Errorf("without a layout input.keyboard = %v, want %v", bare.Input.Keyboard, want)
	}
}

func TestWriteReplacesTheKioskConfigReadableByAll(t *testing.T) {
	dir := t.TempDir()
	c := Config{Greet: []string{program.Login, "greet"}, Cursor: cursorrecord.Cursor{Size: 24}}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := Write(dir, c)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, FileName); path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != c.YAML() {
		t.Errorf("wrote\n%s\nwant\n%s", got, c.YAML())
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Errorf("mode = %v, want 0644 so the compositor's user reads it", perm)
	}
}

func TestWriteIntoAMissingDirectoryIsAnError(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	if _, err := Write(dir, Config{}); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("Write into %s = %v, want an error naming it", dir, err)
	}
}

func TestExecWithoutARuntimeDirIsALoudError(t *testing.T) {
	for _, dir := range []string{"", "run/user/1000"} {
		if err := Exec(runtimeEnv(dir), wmipc.Program, Config{}); !errors.Is(err, ErrNoRuntimeDir) {
			t.Errorf("Exec with XDG_RUNTIME_DIR=%q = %v, want %v", dir, err, ErrNoRuntimeDir)
		}
	}
}

func TestExecOfAMissingCompositorWritesNothing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "no-such-lys-wm")
	if err := Exec(runtimeEnv(dir), missing, Config{}); err == nil || !strings.Contains(err.Error(), missing) {
		t.Errorf("Exec of %s = %v, want an error naming it", missing, err)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a kiosk config was written for a compositor that does not exist: %v", err)
	}
}

func runtimeEnv(dir string) xdg.Env {
	return func(name string) string {
		if name == xdg.RuntimeDirEnv {
			return dir
		}
		return ""
	}
}

func seatDevice(t *testing.T, roots uaccess.Roots, number, name, seat string, mode os.FileMode) {
	t.Helper()
	files := map[string]string{
		filepath.Join(roots.Tags, "c"+number):                     "",
		filepath.Join(roots.Data, "c"+number):                     "E:ID_SEAT=" + seat + "\nG:uaccess\n",
		filepath.Join(roots.Sys, "dev", "char", number, "uevent"): "DEVNAME=" + name + "\n",
		filepath.Join(roots.Dev, name):                            "",
	}
	for path, data := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(roots.Dev, name), mode); err != nil {
		t.Fatal(err)
	}
}

func TestTheGreeterWaitsOnlyForTheDevicesOfItsOwnSeat(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may open every device, granted or not")
	}
	dir := t.TempDir()
	roots := uaccess.Roots{Tags: filepath.Join(dir, "tags"), Data: filepath.Join(dir, "data"), Sys: filepath.Join(dir, "sys"), Dev: filepath.Join(dir, "dev")}
	seatDevice(t, roots, "10:125", "udmabuf", uaccess.DefaultSeat, 0o600)
	seatDevice(t, roots, "226:129", "renderD129", "seat1", 0o000)
	env := xdg.Env(func(string) string { return "" })
	if err := AwaitDevices(env, roots); err != nil {
		t.Errorf("a greeter on seat0, whose devices are granted: %v", err)
	}
	seat0 := xdg.Env(func(name string) string { return map[string]string{"XDG_SEAT": uaccess.DefaultSeat}[name] })
	if err := AwaitDevices(seat0, roots); err != nil {
		t.Errorf("a greeter on seat0 waited for seat1's device: %v", err)
	}
}

// The display manager's cursor for the kiosk: the greeter's config
// over the remembered user's record, and nobody's dotfiles.
func TestTheKioskShowsTheRememberedUsersRecordedCursor(t *testing.T) {
	records, home := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config/gtk-4.0"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config/gtk-4.0/settings.ini"), []byte("[Settings]\ngtk-cursor-theme-name=Dotfile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ada, bob := accounts.User{Name: "ada", UID: 1000, Home: home}, accounts.User{Name: "bob", UID: 1001, Home: home}
	if _, err := cursorrecord.Write(records, ada.UID, cursorrecord.Cursor{Theme: "Bibata", Size: 48}); err != nil {
		t.Fatal(err)
	}
	t.Setenv(xcursor.ThemeEnv, "")
	t.Setenv(xcursor.SizeEnv, "")
	cursorOf := func(last string, settings config.LoginGreeterConfig) cursorrecord.Cursor {
		t.Helper()
		state := filepath.Join(t.TempDir(), "last-session")
		if err := greeterstate.SaveLast(greeterstate.LastUserPath(state), last); err != nil {
			t.Fatal(err)
		}
		return Sources{CursorDir: records, StatePath: state}.Cursor(settings, []accounts.User{ada, bob})
	}
	defaults := config.DefaultsLogin().Greeter
	if got := cursorOf("ada", defaults); got != (cursorrecord.Cursor{Theme: "Bibata", Size: 48}) {
		t.Errorf("ada's record: %+v", got)
	}
	if got := cursorOf("bob", defaults); got != (cursorrecord.Cursor{Size: 24}) {
		t.Errorf("bob has no record and his dotfiles stay unread: %+v", got)
	}
	g := defaults
	g.CursorTheme = "Configured"
	if got := cursorOf("ada", g); got != (cursorrecord.Cursor{Theme: "Bibata", Size: 48}) {
		t.Errorf("matching the session, the record over the config's theme: %+v", got)
	}
	g.MatchCursor = false
	if got := cursorOf("ada", g); got != (cursorrecord.Cursor{Theme: "Configured", Size: 24}) {
		t.Errorf("not matching the session, the config over the record: %+v", got)
	}
}
