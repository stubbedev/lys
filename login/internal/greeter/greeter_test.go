package greeter

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/cursorrecord"
	"github.com/stubbedev/lys/login/internal/accounts"
	"github.com/stubbedev/lys/ui/widget"
)

func envOf(vars map[string]string) xdg.Env {
	return func(name string) string { return vars[name] }
}

func TestTheIconsGoUnderTheRuntimeDir(t *testing.T) {
	got, err := iconsDir(envOf(map[string]string{xdg.RuntimeDirEnv: "/run/user/7"}))
	if err != nil || got != "/run/user/7/lys-greeter-icons" {
		t.Errorf("with a runtime dir: %s, %v", got, err)
	}
	for _, runtime := range []string{"", "run"} {
		got, err := iconsDir(envOf(map[string]string{xdg.RuntimeDirEnv: runtime}))
		if err == nil || !strings.Contains(err.Error(), strconv.Quote(runtime)) {
			t.Errorf(xdg.RuntimeDirEnv+"=%q: %q, %v; want an error naming it", runtime, got, err)
		}
	}
}

func TestCursorParsers(t *testing.T) {
	c, err := parseEnvironmentD("# my cursor\nPATH=$PATH:/opt/bin\nXCURSOR_THEME=\"Bibata-Modern-Ice\"\n\n XCURSOR_SIZE = 20\n")
	if err != nil || c != (cursorrecord.Cursor{Theme: "Bibata-Modern-Ice", Size: 20}) {
		t.Errorf("environment.d: %+v %v", c, err)
	}
	if c := parseNiri("cursor {\n    xcursor-theme \"Bibata\" // comment\n    xcursor-size 28\n}\n"); c != (cursorrecord.Cursor{Theme: "Bibata", Size: 28}) {
		t.Errorf("niri: %+v", c)
	}
	if c := parseSway("seat * xcursor_theme \"Adwaita\" 48\n"); c != (cursorrecord.Cursor{Theme: "Adwaita", Size: 48}) {
		t.Errorf("sway: %+v", c)
	}
	if c := parseGTKSettings("[Settings]\ngtk-cursor-theme-name = Vimix\ngtk-cursor-theme-size=22\n"); c != (cursorrecord.Cursor{Theme: "Vimix", Size: 22}) {
		t.Errorf("gtk: %+v", c)
	}
	if c := parseIndexTheme("[Icon Theme]\nInherits=phinger-cursors-light, other\n"); c != (cursorrecord.Cursor{Theme: "phinger-cursors-light"}) {
		t.Errorf("index.theme: %+v", c)
	}
	if got := (cursorrecord.Cursor{Theme: "A"}).Or(cursorrecord.Cursor{Theme: "B", Size: 24}); got != (cursorrecord.Cursor{Theme: "A", Size: 24}) {
		t.Errorf("or: %+v", got)
	}
}

// TestDetectCursorOrder: the record wins; else the remembered
// session's compositor is consulted first.
func TestDetectCursorOrder(t *testing.T) {
	home, records := t.TempDir(), t.TempDir()
	ada := accounts.User{Name: "ada", UID: 1000, Home: home}
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(home, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".config/environment.d/10-cursor.conf", xcursor.ThemeEnv+"=HyprTheme\nXCURSOR_SIZE=30\n")
	write(".config/niri/config.kdl", "xcursor-theme \"NiriTheme\"\nxcursor-size 40\n")
	if got := DetectCursor(records, ada, "hyprland"); got != (cursorrecord.Cursor{Theme: "HyprTheme", Size: 30}) {
		t.Errorf("hyprland session: %+v", got)
	}
	if got := DetectCursor(records, ada, "niri"); got != (cursorrecord.Cursor{Theme: "NiriTheme", Size: 40}) {
		t.Errorf("niri session: %+v", got)
	}
	if _, err := cursorrecord.Write(records, 1001, cursorrecord.Cursor{Theme: "Someone else's", Size: 64}); err != nil {
		t.Fatal(err)
	}
	if got := DetectCursor(records, ada, "niri"); got != (cursorrecord.Cursor{Theme: "NiriTheme", Size: 40}) {
		t.Errorf("another uid's record must not count: %+v", got)
	}
	if _, err := cursorrecord.Write(records, ada.UID, cursorrecord.Cursor{Theme: "Recorded", Size: 36}); err != nil {
		t.Fatal(err)
	}
	if got := DetectCursor(records, ada, "niri"); got != (cursorrecord.Cursor{Theme: "Recorded", Size: 36}) {
		t.Errorf("the record the session handed over must win: %+v", got)
	}
	if got := DetectCursor(records, accounts.User{Name: "bob", UID: 1002, Home: filepath.Join(home, "absent")}, ""); got != (cursorrecord.Cursor{}) {
		t.Errorf("no record and an unreadable home: %+v", got)
	}
}

func TestParseEnvironmentDRejectsWhatItCannotRead(t *testing.T) {
	for _, text := range []string{
		"XCURSOR_THEME\n",
		"export XCURSOR_THEME=Bibata\n",
		xcursor.SizeEnv + "=big\n",
		xcursor.SizeEnv + "=0\n",
		xcursor.ThemeEnv + "=${CURSOR}\n",
	} {
		if c, err := parseEnvironmentD(text); err == nil || !strings.Contains(err.Error(), "line 1") {
			t.Errorf("%q: %+v, %v; want an error naming line 1", text, c, err)
		}
	}
}

func TestDetectCursorFromEnvironmentD(t *testing.T) {
	home, records := t.TempDir(), t.TempDir()
	ada := accounts.User{Name: "ada", UID: 1000, Home: home}
	if got := DetectCursor(records, ada, "hyprland"); got != (cursorrecord.Cursor{}) {
		t.Errorf("no setting: %+v", got)
	}
	if got := cursorrecord.Resolve(config.Defaults().Login.Greeter, DetectCursor(records, ada, "hyprland")); got.Size != config.Defaults().Login.Greeter.CursorSize {
		t.Errorf("no setting resolves to %+v, want the default size", got)
	}
	dir := filepath.Join(home, ".config/environment.d")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("10-cursor.conf", xcursor.ThemeEnv+"=Early\nXCURSOR_SIZE=24\n")
	write("20-cursor.conf", xcursor.ThemeEnv+"=Bibata\n")
	write("ignored.txt", "not an assignment\n")
	if got := DetectCursor(records, ada, "hyprland"); got != (cursorrecord.Cursor{Theme: "Bibata", Size: 24}) {
		t.Errorf("hyprland session: %+v, want the later file's theme over the earlier's size", got)
	}

	logs := logtest.Capture(t)
	write("30-broken.conf", xcursor.SizeEnv+"=huge\n")
	if got := DetectCursor(records, ada, "hyprland"); got != (cursorrecord.Cursor{}) {
		t.Errorf("a malformed file: %+v, want nothing from environment.d", got)
	}
	if want := filepath.Join(dir, "30-broken.conf"); !strings.Contains(logs.String(), want) {
		t.Errorf("the log %q does not name %s", logs.String(), want)
	}
}

func TestADotfileThatCannotBeReadIsLoggedAndSkipped(t *testing.T) {
	home := t.TempDir()
	broken := filepath.Join(home, ".config/niri/config.kdl")
	if err := os.MkdirAll(broken, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".config/sway"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config/sway/config"), []byte("seat * xcursor_theme Bibata 24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	logs := logtest.Capture(t)
	ada := accounts.User{Name: "ada", UID: 1000, Home: home}
	if got := DetectCursor(t.TempDir(), ada, "niri"); got != (cursorrecord.Cursor{Theme: "Bibata", Size: 24}) {
		t.Errorf("found %+v, want sway's", got)
	}
	if got := strings.Count(logs.String(), "\n"); got != 1 || !strings.Contains(logs.String(), broken) {
		t.Errorf("the log %q, want one line naming %s", logs.String(), broken)
	}
}

func TestACursorThemeNoVariableHoldsLeavesTheSize(t *testing.T) {
	t.Setenv(xcursor.ThemeEnv, "before")
	t.Setenv(xcursor.SizeEnv, "0")
	if err := ApplyCursor(cursorrecord.Cursor{Theme: "Bib\x00ata", Size: 32}); err == nil || !strings.Contains(err.Error(), "cursor theme") {
		t.Errorf("ApplyCursor = %v, want the theme refused", err)
	}
	if theme, size := os.Getenv(xcursor.ThemeEnv), os.Getenv(xcursor.SizeEnv); theme != "before" || size != "32" {
		t.Errorf("the cursor is %q at %s, want the theme from before at 32", theme, size)
	}
	if err := ApplyCursor(cursorrecord.Cursor{Theme: "Bibata", Size: 24}); err != nil {
		t.Fatal(err)
	}
	if theme, size := os.Getenv(xcursor.ThemeEnv), os.Getenv(xcursor.SizeEnv); theme != "Bibata" || size != "24" {
		t.Errorf("the cursor is %q at %s, want Bibata at 24", theme, size)
	}
}

// The record reaches the greeter when the user's home is closed to it,
// as a default 0700 home is to the greeter's account.
func TestDetectCursorThroughAClosedHome(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root enters every home")
	}
	home, records := filepath.Join(t.TempDir(), "ada"), t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config/gtk-4.0"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config/gtk-4.0/settings.ini"), []byte("[Settings]\ngtk-cursor-theme-name=Dotfile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(home, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(home, 0o700) })
	ada := accounts.User{Name: "ada", UID: 1000, Home: home}
	if got := DetectCursor(records, ada, ""); got != (cursorrecord.Cursor{}) {
		t.Fatalf("a closed home without a record yielded %+v", got)
	}
	if _, err := cursorrecord.Write(records, ada.UID, cursorrecord.Cursor{Theme: "Bibata", Size: 48}); err != nil {
		t.Fatal(err)
	}
	if got := DetectCursor(records, ada, ""); got != (cursorrecord.Cursor{Theme: "Bibata", Size: 48}) {
		t.Errorf("through a closed home: %+v, want the record's Bibata at 48", got)
	}
}

// The bundled glyphs land in the icon directory under their theme
// names, so the widgets load them by name: every theme icon the greeter
// draws, the accessibility button's included, is the shared bundle's.
func TestWriteIcons(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "icons")
	if err := writeIcons(dir); err != nil {
		t.Fatal(err)
	}
	names := themeIcons()
	if !slices.Contains(names, accessibilityIcon) {
		t.Fatalf("the greeter draws %v, not the %s button", names, accessibilityIcon)
	}
	for _, name := range names {
		got, err := os.ReadFile(filepath.Join(dir, name+".svg"))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		want, err := resources.Icons.ReadFile(path.Join(resources.IconsDir, name+".svg"))
		if err != nil {
			t.Errorf("%s is not in the shared bundle: %v", name, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is written otherwise than the shared bundle holds it", name)
		}
	}
}

// The greeter's stylesheet comes with lys-ui's theme on the configured
// palette, so its lys-ui widgets match the stylesheet.
func TestStylesheetInstallsTheWidgetTheme(t *testing.T) {
	t.Cleanup(func() { widget.SetTheme(nil) })
	cfg := config.Defaults()
	Stylesheet(cfg)
	p, err := styling.PaletteFromHex(cfg.Styling.ActivePalette())
	if err != nil {
		t.Fatal(err)
	}
	if widget.Current().Bg != p.Bg || widget.Current().Accent != p.Primary {
		t.Error("the greeter left lys-ui's theme off the configured palette")
	}
}

func TestStylesheetOnAMalformedPaletteLogsItAndShowsTheTokenDefault(t *testing.T) {
	t.Cleanup(func() { widget.SetTheme(nil) })
	logs := logtest.Capture(t)
	cfg := config.Defaults()
	cfg.Styling.Palette.Bg = config.HexColor{}
	Stylesheet(cfg)
	want, err := styling.PaletteFromHex(tokens.LysShell())
	if err != nil {
		t.Fatal(err)
	}
	if got := widget.Current(); got.Bg != want.Bg || got.Accent != want.Primary {
		t.Errorf("theme bg %v accent %v, want the token default's %v %v", got.Bg, got.Accent, want.Bg, want.Primary)
	}
	if mocha := styling.Default(); widget.Current().Accent == mocha.Primary {
		t.Error("the greeter fell back to catppuccin-mocha")
	}
	if !strings.Contains(logs.String(), "palette bg") {
		t.Errorf("the log does not name the bad palette slot: %q", logs.String())
	}
}

func TestResolvePalette(t *testing.T) {
	valid := config.Defaults().Styling.ActivePalette()
	valid.Primary = "#123456"
	got, p, err := resolvePalette(valid)
	if err != nil {
		t.Fatalf("a valid palette: %v", err)
	}
	if got != valid || p.Primary != render.RGB(0x12, 0x34, 0x56) {
		t.Errorf("a valid palette resolved to %+v", got)
	}

	bad := valid
	bad.Red = "red"
	got, p, err = resolvePalette(bad)
	if err == nil || !strings.Contains(err.Error(), "palette red") || !strings.Contains(err.Error(), `got "red"`) {
		t.Fatalf("a malformed palette: err %v, want one naming the red slot and its value", err)
	}
	want, werr := styling.PaletteFromHex(tokens.LysShell())
	if werr != nil {
		t.Fatal(werr)
	}
	if got != tokens.LysShell() || *p != *want {
		t.Errorf("a malformed palette resolved to %+v, want the token default", got)
	}
}

func TestFirstPresentedFrameTakesTheScreenFromTheSplash(t *testing.T) {
	taken := make(chan struct{})
	cfg := windowConfig(nil, func() { close(taken) }, nil, nil)
	if cfg.OnPresented == nil {
		t.Fatal("the greeter's window does not report its first presented frame")
	}
	cfg.OnPresented()
	<-taken
}

func TestWithoutDisplayManagerNoFrameIsReported(t *testing.T) {
	if windowConfig(nil, nil, nil, nil).OnPresented != nil {
		t.Error("a greeter with no hand-over to make reports its first frame")
	}
}
