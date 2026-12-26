package portal

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/portalrequest"
	"github.com/stubbedev/lys/lib/portalsettings"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/userdb"
	"github.com/stubbedev/lys/lib/userdb/userdbtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/vardict"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
	"github.com/stubbedev/lys/ui/gtksettings"
)

// rig is a backend serving on a private bus, with a client connection
// that calls it the way the frontend does.
type rig struct {
	bus     *dbustest.Bus
	cfg     *config.Service
	backend *Backend
	client  *dbus.Conn
	obj     dbus.BusObject
	signals <-chan *dbus.Signal
	// shell is the stand-in shell's connection, once serveShell made one.
	shell *dbus.Conn
}

// serveShell has the rig's stand-in shell serve what exports do.
func (r *rig) serveShell(t *testing.T, exports ...shellbustest.Export) {
	t.Helper()
	if r.shell == nil {
		r.shell = r.bus.Conn(t)
	}
	shellbustest.Serve(t, r.shell, exports...)
}

// processDataHome is XDG_DATA_HOME as the test process started with
// it: a test that points it elsewhere keeps its own.
var processDataHome = os.Getenv(xdg.DataHomeEnv)

// processConfigHome is XDG_CONFIG_HOME as the test process started
// with it: a test that points it elsewhere keeps its own.
var processConfigHome = os.Getenv(xdg.ConfigHomeEnv)

// sessionRequestsOf is b's requests and sessions, which a test builds an
// interface of its own over.
func sessionRequestsOf(b *Backend) sessionRequests {
	return sessionRequests{requests: b.requests, sessions: b.sessions}
}

// noLysWM is another compositor's session.
var noLysWM = lysWM{client: wmclient.New("")}

// noEnv is an empty environment.
func noEnv(string) string { return "" }

func noApps() opener.Resolver { return opener.Resolver{} }

// newRig serves a backend on a private bus, its state, cache, data and
// config directories temporary ones and its account testUser's in a
// fake user database, so no test reads or writes the user's or asks
// the host's userdbd.
func newRig(t *testing.T, edit func(*Backend)) *rig {
	t.Helper()
	return newRigOn(t, dbustest.Start(t), edit)
}

// newRigWaiting is newRig whose backend waits up to bound for an absent
// shell.
func newRigWaiting(t *testing.T, bound time.Duration) *rig {
	t.Helper()
	return newRigBounded(t, dbustest.Start(t), bound, nil)
}

// newRigOn is newRig on a bus of the test's own.
func newRigOn(t *testing.T, bus *dbustest.Bus, edit func(*Backend)) *rig {
	t.Helper()
	return newRigBounded(t, bus, testShellBound, edit)
}

func newRigBounded(t *testing.T, bus *dbustest.Bus, bound time.Duration, edit func(*Backend)) *rig {
	t.Helper()
	t.Setenv(xdg.StateHomeEnv, t.TempDir())
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	t.Setenv(wmipc.SocketEnv, "")
	if os.Getenv(xdg.DataHomeEnv) == processDataHome {
		t.Setenv(xdg.DataHomeEnv, t.TempDir())
	}
	if os.Getenv(xdg.ConfigHomeEnv) == processConfigHome {
		t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
		t.Setenv(xdg.ConfigDirsEnv, t.TempDir())
	}
	cfg := config.Load(t.TempDir(), config.DiscardDiagnostics)
	client := bus.Conn(t)
	signals, _ := dbusxtest.Signals(t, client, 64, dbus.WithMatchObjectPath(ObjectPath))
	b := newBackend(Deps{Conn: bus.Conn(t), Config: cfg, Spawner: spawn.New(), Now: time.Now, Getenv: noEnv, Resolve: noApps, WM: noLysWM.client}, bound)
	b.account = userdbAccount(t, testUser(t))
	if edit != nil {
		edit(b)
	}
	stop, err := b.Serve()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return &rig{bus: bus, cfg: cfg, backend: b, client: client, obj: client.Object(BusName, ObjectPath), signals: signals}
}

// testUser is the account the test process runs as, by its own uid.
func testUser(t *testing.T) userdb.User {
	t.Helper()
	uid := userdb.UID(os.Getuid())
	return userdb.User{Name: "tester", UID: uid, GID: userdb.GID(uid), RealName: "Test User", Home: t.TempDir()}
}

// userdbAccount looks the account up as the Account portal does, in a
// user database serving user alone, so no test asks the host's.
func userdbAccount(t *testing.T, user userdb.User) func() (useraccount.Account, error) {
	t.Helper()
	socket := userdbtest.Serve(t, userdbtest.DB{Users: []userdb.User{user}})
	return func() (useraccount.Account, error) { return useraccount.Lookup(context.Background(), socket, user.UID) }
}

// quietWindow is how long a test watches for something that must not
// happen, or collects all that happens in answer to a change.
const quietWindow = 300 * time.Millisecond

// nextSignal returns the next signal named name, skipping others.
func nextSignal(t *testing.T, signals <-chan *dbus.Signal, name string) *dbus.Signal {
	t.Helper()
	for {
		if s := waittest.For(t, signals, "the signal "+name); s.Name == name {
			return s
		}
	}
}

// noSignal fails the test, saying what, when a signal unwanted reports
// arrives within the quiet window.
func noSignal(t *testing.T, signals <-chan *dbus.Signal, unwanted func(*dbus.Signal) bool, what string) {
	t.Helper()
	window := time.After(quietWindow)
	for {
		select {
		case s := <-signals:
			if unwanted(s) {
				t.Fatalf("%s: %s on %s %v", what, s.Name, s.Path, s.Body)
			}
		case <-window:
			return
		}
	}
}

// changed collects the SettingChanged "namespace key" pairs emitted
// within the quiet window.
func (r *rig) changed(t *testing.T) []string {
	t.Helper()
	var keys []string
	timeout := time.After(quietWindow)
	for {
		select {
		case s := <-r.signals:
			if s.Name != SettingsIface+".SettingChanged" {
				continue
			}
			keys = append(keys, s.Body[0].(string)+" "+s.Body[1].(string))
		case <-timeout:
			return keys
		}
	}
}

// settingsRig is a rig whose settings read gtk as the host's
// settings.ini and env as the session's environment.
func settingsRig(t *testing.T, gtk gtksettings.Settings, env map[string]string) *rig {
	t.Helper()
	return newRig(t, func(b *Backend) {
		vars := map[string]string{xdg.ConfigDirsEnv: t.TempDir()}
		maps.Copy(vars, env)
		b.settings.gtk = gtk
		b.settings.env = func(k string) string { return vars[k] }
	})
}

func (r *rig) read(ns, key string) (any, error) {
	var v dbus.Variant
	err := r.obj.Call(SettingsIface+".Read", 0, ns, key).Store(&v)
	return v.Value(), err
}

func (r *rig) readAll(t *testing.T, namespaces ...string) map[string]map[string]dbus.Variant {
	t.Helper()
	var all map[string]map[string]dbus.Variant
	if err := r.obj.Call(SettingsIface+".ReadAll", 0, append([]string{}, namespaces...)).Store(&all); err != nil {
		t.Fatal(err)
	}
	return all
}

func TestSettingsReadAllServesAppearance(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{}, nil)
	got := r.readAll(t)[portalsettings.StandardNamespace]
	// The default palette is the dark lys-shell theme with a #e0947a accent.
	if got[portalsettings.ColorSchemeKey].Value() != uint32(1) || got[portalsettings.ContrastKey].Value() != uint32(0) || got[portalsettings.ReducedMotionKey].Value() != uint32(0) {
		t.Errorf("appearance = %v", got)
	}
	// The accent is the spec's (ddd) structure, not an array.
	var acc dbus.Variant
	if err := r.obj.Call(SettingsIface+".Read", 0, portalsettings.StandardNamespace, portalsettings.AccentColorKey).Store(&acc); err != nil || acc.Signature().String() != "(ddd)" {
		t.Errorf("accent = %v (%s), %v; want (ddd)", acc, acc.Signature(), err)
	}
	if want := []any{0xe0 / 255.0, 0x94 / 255.0, 0x7a / 255.0}; !slices.Equal(acc.Value().([]any), want) {
		t.Errorf("accent = %v, want %v", acc.Value(), want)
	}
}

// Namespaces select by exact name or a trailing glob; "" or no names
// select everything; a bare prefix selects nothing.
func TestSettingsNamespaceGlobs(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{}, nil)
	for _, tc := range []struct {
		namespaces []string
		want       []string
	}{
		{nil, []string{portalsettings.AppearanceNamespace, portalsettings.IdleNamespace, portalsettings.StandardNamespace, portalsettings.GNOMEInterfaceNamespace}},
		{[]string{""}, []string{portalsettings.AppearanceNamespace, portalsettings.IdleNamespace, portalsettings.StandardNamespace, portalsettings.GNOMEInterfaceNamespace}},
		{[]string{"dev.stubbe.lys.*"}, []string{portalsettings.AppearanceNamespace, portalsettings.IdleNamespace}},
		{[]string{"org.freedesktop.*"}, []string{portalsettings.StandardNamespace}},
		{[]string{"org.gnome.*"}, []string{portalsettings.GNOMEInterfaceNamespace}},
		{[]string{portalsettings.StandardNamespace}, []string{portalsettings.StandardNamespace}},
		{[]string{"org.freedesktop.app"}, nil},
		{[]string{"org.kde.*"}, nil},
	} {
		all := r.readAll(t, tc.namespaces...)
		got := slices.Sorted(maps.Keys(all))
		if !slices.Equal(got, tc.want) {
			t.Errorf("ReadAll(%q) = %v, want %v", tc.namespaces, got, tc.want)
		}
	}
}

func TestSettingsReadAndUnknownKeys(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{}, nil)
	if v, err := r.read(portalsettings.StandardNamespace, portalsettings.ColorSchemeKey); err != nil || v != uint32(1) {
		t.Errorf("Read color-scheme = %v, %v", v, err)
	}
	for _, tc := range [][2]string{{portalsettings.StandardNamespace, portalsettings.FontNameKey}, {"org.kde.kdeglobals", portalsettings.ColorSchemeKey}, {portalsettings.GNOMEInterfaceNamespace, portalsettings.IconThemeKey}} {
		_, err := r.read(tc[0], tc[1])
		var de dbus.Error
		if !errors.As(err, &de) || de.Name != portalrequest.NameNotFound {
			t.Errorf("Read %s %s = %v, want NotFound", tc[0], tc[1], err)
		}
	}
	var v dbus.Variant
	if err := r.obj.Call(SettingsIface+".ReadOne", 0, portalsettings.StandardNamespace, portalsettings.ColorSchemeKey).Store(&v); err == nil {
		t.Error("ReadOne, which the impl interface does not define, still answers")
	}
}

// The GTK keys come from the host's settings.ini and the session's
// cursor; what neither sets falls back to the shell's palette and font,
// or is not served.
func TestSettingsServeTheGTKInterfaceKeys(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{IconThemeName: "Papirus", CursorThemeName: "Vimix", CursorThemeSize: 22, FontName: "Inter 11", XftDPI: 98304 * 5 / 4},
		map[string]string{xcursor.ThemeEnv: "Bibata", xcursor.SizeEnv: "28"})
	got := r.readAll(t, portalsettings.GNOMEInterfaceNamespace)[portalsettings.GNOMEInterfaceNamespace]
	want := map[string]any{
		portalsettings.ColorSchemeKey: "prefer-dark", "gtk-theme": "Adwaita-dark", portalsettings.IconThemeKey: "Papirus",
		"cursor-theme": "Bibata", "cursor-size": int32(28), portalsettings.FontNameKey: "Inter 11", portalsettings.TextScaleKey: 1.25,
		"enable-animations": true,
	}
	if len(got) != len(want) {
		t.Errorf("served %v, want %v", got, want)
	}
	for k, w := range want {
		if got[k].Value() != w {
			t.Errorf("%s = %#v, want %#v", k, got[k].Value(), w)
		}
	}

	bare := settingsRig(t, gtksettings.Settings{}, nil)
	got = bare.readAll(t, portalsettings.GNOMEInterfaceNamespace)[portalsettings.GNOMEInterfaceNamespace]
	for _, k := range []string{portalsettings.IconThemeKey, "cursor-theme", "cursor-size"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s served with nothing to serve: %v", k, got[k])
		}
	}
	if got[portalsettings.FontNameKey].Value() != config.Defaults().General.FontSans+" 10" || got[portalsettings.TextScaleKey].Value() != 1.0 {
		t.Errorf("fallbacks = %v", got)
	}
	host := settingsRig(t, gtksettings.Settings{ThemeName: "Orchis", CursorThemeName: "Vimix", CursorThemeSize: 22}, nil)
	got = host.readAll(t, portalsettings.GNOMEInterfaceNamespace)[portalsettings.GNOMEInterfaceNamespace]
	if got["gtk-theme"].Value() != "Orchis" || got["cursor-theme"].Value() != "Vimix" || got["cursor-size"].Value() != int32(22) {
		t.Errorf("settings.ini values = %v", got)
	}
}

// contrast follows its own setting, never the matugen tweak.
func TestSettingsContrastHasItsOwnSource(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{}, nil)
	if err := r.cfg.SetByPath("styling.matugen-contrast", 0.5); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.ContrastKey); v != uint32(0) {
		t.Errorf("a positive matugen contrast asked for high contrast: %v", v)
	}
	if got := r.changed(t); len(got) != 0 {
		t.Errorf("a matugen change emitted %v", got)
	}
	if err := r.cfg.SetByPath("styling.high-contrast", true); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.ContrastKey); v != uint32(1) {
		t.Errorf("high-contrast on: contrast = %v", v)
	}
	if got := r.changed(t); !slices.Equal(got, []string{portalsettings.StandardNamespace + " " + portalsettings.ContrastKey}) {
		t.Errorf("high-contrast on emitted %v", got)
	}
}

func TestColorScheme(t *testing.T) {
	cfg := config.Defaults()
	d := desktop{cfg: cfg, palette: cfg.Styling.ActivePalette()}
	if colorScheme(d) != 1 {
		t.Error("auto over a dark background is not dark")
	}
	d.palette.Bg = "#f0f0f0"
	if colorScheme(d) != 2 {
		t.Error("auto over a light background is not light")
	}
	cfg.Styling.Appearance = config.AppearanceDark
	if colorScheme(d) != 1 {
		t.Error("forced dark is not dark")
	}
	cfg.Styling.Appearance = config.AppearanceLight
	d.palette.Bg = "#000000"
	if colorScheme(d) != 2 {
		t.Error("forced light is not light")
	}
}

// With the wallpaper provider the accent and scheme are the wallpaper
// palette's, and a finished extraction re-reads it and announces what
// moved.
func TestSettingsFollowTheWallpaperPalette(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{}, nil)
	write := func(primary string) { writeWallpaperPalette(t, primary) }
	write("#4090ff")
	if err := r.cfg.SetByPath("styling.theme-provider", "wallpaper"); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); !slices.Contains(got, portalsettings.StandardNamespace+" "+portalsettings.AccentColorKey) {
		t.Fatalf("switching to the wallpaper provider emitted %v, want the accent", got)
	}
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.AccentColorKey); !slices.Equal(v.([]any), []any{0x40 / 255.0, 0x90 / 255.0, 0xff / 255.0}) {
		t.Errorf("accent = %v, want the wallpaper primary", v)
	}
	write("#ff9040")
	if got := r.changed(t); len(got) != 0 {
		t.Fatalf("a palette file change alone emitted %v; the extraction signal announces it", got)
	}
	if err := wallpaperipc.ColorsExtracted.Emit(r.bus.Conn(t), wallpaperipc.Address.Path, struct{}{}); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); len(got) != 0 {
		t.Fatalf("an extraction announced by a peer that is not the wallpaper service emitted %v", got)
	}
	shell := r.bus.Conn(t)
	shellbustest.Own(t, shell)
	if err := wallpaperipc.ColorsExtracted.Emit(shell, wallpaperipc.Address.Path, struct{}{}); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); !slices.Equal(got, []string{portalsettings.StandardNamespace + " " + portalsettings.AccentColorKey}) {
		t.Errorf("an extraction emitted %v, want the accent alone", got)
	}
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.AccentColorKey); !slices.Equal(v.([]any), []any{1.0, 0x90 / 255.0, 0x40 / 255.0}) {
		t.Errorf("accent after the extraction = %v, want the new primary", v)
	}
	if err := wallpaperipc.ColorsExtracted.Emit(shell, wallpaperipc.Address.Path, struct{}{}); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); len(got) != 0 {
		t.Errorf("an extraction that moved nothing emitted %v", got)
	}
}

func TestReducedMotionReachesThePortal(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{}, nil)
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.ReducedMotionKey); v != uint32(0) {
		t.Fatalf("reduced-motion = %v by default", v)
	}
	if v, _ := r.read(portalsettings.GNOMEInterfaceNamespace, "enable-animations"); v != true {
		t.Fatalf("enable-animations = %v by default", v)
	}
	if err := r.cfg.SetByPath("animations.reduced-motion", true); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); !slices.Equal(got, []string{portalsettings.StandardNamespace + " " + portalsettings.ReducedMotionKey, portalsettings.GNOMEInterfaceNamespace + " enable-animations"}) {
		t.Errorf("the key emitted %v", got)
	}
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.ReducedMotionKey); v != uint32(1) {
		t.Errorf("reduced-motion = %v with the key on", v)
	}
	if v, _ := r.read(portalsettings.GNOMEInterfaceNamespace, "enable-animations"); v != false {
		t.Errorf("enable-animations = %v with the key on", v)
	}
	if err := r.cfg.SetByPath("animations.reduced-motion", false); err != nil {
		t.Fatal(err)
	}
	r.changed(t)
	if err := r.cfg.SetByPath("animations.reduced-motion", true); err != nil {
		t.Fatal(err)
	}
	r.changed(t)
	r.cfg.SetSessionReducedMotion(false)
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.ReducedMotionKey); v != uint32(0) {
		t.Errorf("reduced-motion = %v when the owning compositor says no, with the key on", v)
	}
	r.changed(t)
	if err := r.cfg.SetByPath("animations.enabled", false); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.ReducedMotionKey); v != uint32(0) {
		t.Errorf("reduced-motion = %v from the shell's own animations.enabled under an owning compositor", v)
	}
	r.changed(t)
	r.cfg.SetSessionReducedMotion(true)
	if got := r.changed(t); !slices.Equal(got, []string{portalsettings.StandardNamespace + " " + portalsettings.ReducedMotionKey, portalsettings.GNOMEInterfaceNamespace + " enable-animations"}) {
		t.Errorf("the compositor's reduced motion emitted %v", got)
	}
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.ReducedMotionKey); v != uint32(1) {
		t.Errorf("reduced-motion = %v when the compositor asks", v)
	}
}

func TestTheHostsGTKAnimationsSettingReachesThePortal(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{Animations: gtksettings.ToggleOff}, nil)
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.ReducedMotionKey); v != uint32(1) {
		t.Errorf("reduced-motion = %v with gtk-enable-animations off", v)
	}
}

func TestSettingChangedFollowsTheConfig(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{}, nil)
	// Nothing is emitted until a value actually changes.
	if got := r.changed(t); len(got) != 0 {
		t.Fatalf("startup emitted %v", got)
	}
	if err := r.cfg.SetByPath("animations.enabled", false); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); !slices.Equal(got, []string{portalsettings.StandardNamespace + " " + portalsettings.ReducedMotionKey, portalsettings.GNOMEInterfaceNamespace + " enable-animations"}) {
		t.Errorf("animations off emitted %v", got)
	}
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.ReducedMotionKey); v != uint32(1) {
		t.Errorf("reduced-motion = %v after animations off", v)
	}
	if err := r.cfg.SetByPath("styling.appearance", "light"); err != nil {
		t.Fatal(err)
	}
	want := []string{portalsettings.StandardNamespace + " " + portalsettings.ColorSchemeKey, portalsettings.GNOMEInterfaceNamespace + " color-scheme", portalsettings.GNOMEInterfaceNamespace + " gtk-theme"}
	if got := r.changed(t); !slices.Equal(got, want) {
		t.Errorf("appearance light emitted %v, want %v", got, want)
	}
	// Forcing dark over the dark palette changes nothing anyone reads.
	if err := r.cfg.SetByPath("styling.appearance", "auto"); err != nil {
		t.Fatal(err)
	}
	r.changed(t)
	if err := r.cfg.SetByPath("styling.appearance", "dark"); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); len(got) != 0 {
		t.Errorf("an unchanged effective scheme emitted %v", got)
	}
	if err := r.cfg.SetByPath("styling.palette.primary", "#336699"); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); !slices.Equal(got, []string{portalsettings.StandardNamespace + " " + portalsettings.AccentColorKey}) {
		t.Errorf("a new palette primary emitted %v, want only the accent", got)
	}
	if v, _ := r.read(portalsettings.StandardNamespace, portalsettings.AccentColorKey); !slices.Equal(v.([]any), []any{0x33 / 255.0, 0x66 / 255.0, 0x99 / 255.0}) {
		t.Errorf("accent-color = %#v after primary #336699", v)
	}
	// A setting the portal does not serve emits nothing.
	if err := r.cfg.SetByPath("styling.scale", 1.5); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); len(got) != 0 {
		t.Errorf("an unserved setting emitted %v", got)
	}
}

// The session's sleep is idle.suspend-action as logind names it, so
// lys-wm's lid sleeps the way the idle policy and the power menu do, and
// follows a change at once.
func TestTheSuspendActionIsServedAndFollowsTheConfig(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{}, nil)
	key := portalsettings.IdleNamespace + " " + portalsettings.SuspendActionKey
	if v, err := r.read(portalsettings.IdleNamespace, portalsettings.SuspendActionKey); err != nil || v != "auto" {
		t.Fatalf("suspend-action = %#v, %v; want the default auto", v, err)
	}
	if err := r.cfg.SetByPath("idle.suspend-action", "hibernate"); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); !slices.Equal(got, []string{key}) {
		t.Errorf("suspend-action hibernate emitted %v, want only %s", got, key)
	}
	if v, _ := r.read(portalsettings.IdleNamespace, portalsettings.SuspendActionKey); v != "hibernate" {
		t.Errorf("suspend-action = %#v after hibernate", v)
	}
	if err := r.cfg.SetByPath("idle.lock-before-sleep", false); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); len(got) != 0 {
		t.Errorf("another idle key emitted %v", got)
	}
}

func TestEveryIconWeightIsOneTheRendererDraws(t *testing.T) {
	weight, ok := config.Field("styling.icon-weight")
	if !ok || len(weight.Variants) != len(render.StrokeWeights()) {
		t.Fatalf("styling.icon-weight takes %q, want a name for each of %v", weight.Variants, render.StrokeWeights())
	}
	for _, name := range weight.Variants {
		if _, ok := render.ParseStrokeWeight(name); !ok {
			t.Errorf("the renderer has no weight %q", name)
		}
	}
}

// Every lys app draws its symbolic icons at styling.icon-weight, regular
// unless the config says otherwise, and follows a change at once.
func TestTheIconWeightIsServedAndFollowsTheConfig(t *testing.T) {
	r := settingsRig(t, gtksettings.Settings{}, nil)
	key := portalsettings.AppearanceNamespace + " " + portalsettings.IconWeightKey
	if v, err := r.read(portalsettings.AppearanceNamespace, portalsettings.IconWeightKey); err != nil || v != "regular" {
		t.Fatalf("icon-weight = %#v, %v; want the default regular", v, err)
	}
	if err := r.cfg.SetByPath("styling.icon-weight", "bold"); err != nil {
		t.Fatal(err)
	}
	if got := r.changed(t); !slices.Equal(got, []string{key}) {
		t.Errorf("icon-weight bold emitted %v, want only %s", got, key)
	}
	if v, _ := r.read(portalsettings.AppearanceNamespace, portalsettings.IconWeightKey); v != "bold" {
		t.Errorf("icon-weight = %#v after bold", v)
	}
	if err := r.cfg.SetByPath("styling.icon-weight", "heavy"); err == nil {
		t.Error("the config took an icon weight that is none")
	}
}

func readLockdown(t *testing.T, r *rig) map[string]dbus.Variant {
	t.Helper()
	var all map[string]dbus.Variant
	if err := r.obj.Call(dbusx.MethodGetAll, 0, LockdownIface).Store(&all); err != nil {
		t.Fatal(err)
	}
	return all
}

// By default nothing is locked down, and the interface carries only the
// seven properties the spec defines.
func TestLockdownLocksNothingByDefault(t *testing.T) {
	r := newRig(t, nil)
	all := readLockdown(t, r)
	if len(all) != 7 {
		t.Fatalf("lockdown = %v, want the seven spec properties", all)
	}
	for name, v := range all {
		if v.Value() != false {
			t.Errorf("%s = %v", name, v)
		}
	}
}

// A config value flips its property and announces it; the others stay
// put, and a D-Bus write is refused.
func TestLockdownFollowsTheConfig(t *testing.T) {
	r := newRig(t, nil)
	if err := r.client.AddMatchSignal(dbus.WithMatchInterface(dbusx.PropertiesInterface)); err != nil {
		t.Fatal(err)
	}
	if err := r.cfg.SetByPath("portal.lockdown.disable-printing", true); err != nil {
		t.Fatal(err)
	}
	all := readLockdown(t, r)
	if all["disable-printing"].Value() != true || all["disable-camera"].Value() != false {
		t.Errorf("after disabling printing: %v", all)
	}
	s := nextSignal(t, r.signals, dbusx.PropertiesChanged.Name())
	changed := s.Body[1].(map[string]dbus.Variant)
	if s.Body[0] != LockdownIface || len(changed) != 1 || changed["disable-printing"].Value() != true {
		t.Errorf("PropertiesChanged %v", s.Body)
	}
	err := r.obj.Call(dbusx.MethodSet, 0, LockdownIface, "disable-printing", dbus.MakeVariant(false)).Err
	if err == nil {
		t.Error("a D-Bus write to a lockdown property was accepted")
	}
}

func TestServeRefusesAnOwnedName(t *testing.T) {
	bus := dbustest.Start(t)
	other := bus.Conn(t)
	if _, err := other.RequestName(BusName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Deps{Conn: bus.Conn(t), Config: config.Load(t.TempDir(), config.DiscardDiagnostics), Spawner: spawn.New(), Now: time.Now, Getenv: noEnv, Resolve: noApps, WM: noLysWM.client}).Serve(); err == nil {
		t.Error("a second backend took an owned name")
	}
}

func TestRequestCloseCancels(t *testing.T) {
	bus := dbustest.Start(t)
	server, client := bus.Conn(t), bus.Conn(t)
	handle := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/1_1/t")
	req, err := mountRequest(server, handle, nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-req.Cancelled():
		t.Fatal("cancelled before Close")
	default:
	}
	obj := client.Object(server.Names()[0], handle)
	if err := obj.Call(RequestIface+".Close", 0).Err; err != nil {
		t.Fatal(err)
	}
	waittest.For(t, req.Cancelled(), "Close to cancel the request")
	// A second Close is harmless; after end the object is gone.
	if err := obj.Call(RequestIface+".Close", 0).Err; err != nil {
		t.Error(err)
	}
	req.end()
	if err := obj.Call(RequestIface+".Close", 0).Err; err == nil {
		t.Error("the Request outlived its call")
	}
}

func TestSessionCloseRunsCleanupOnce(t *testing.T) {
	bus := dbustest.Start(t)
	server, client := bus.Conn(t), bus.Conn(t)
	reg := newSessions(server)
	var closes dbustest.Var[int]
	first, second := dbus.ObjectPath("/org/freedesktop/portal/desktop/session/1_1/a"), dbus.ObjectPath("/org/freedesktop/portal/desktop/session/1_1/b")
	for _, p := range []dbus.ObjectPath{first, second} {
		s, err := reg.create(p, kindScreenCast, "org.app")
		if err != nil {
			t.Fatal(err)
		}
		s.onClose(func() { closes.Update(func(n int) int { return n + 1 }) })
	}
	signals, _ := dbusxtest.Signals(t, client, 4, dbus.WithMatchInterface(SessionIface))

	obj := client.Object(server.Names()[0], first)
	if v, err := obj.GetProperty(SessionIface + ".version"); err != nil || v.Value() != uint32(1) {
		t.Errorf("version = %v, %v", v, err)
	}
	// The app's Close ends the session without Closed, which the
	// interface reserves for closes the implementation makes.
	if err := obj.Call(SessionIface+".Close", 0).Err; err != nil {
		t.Fatal(err)
	}
	noSignal(t, signals, func(*dbus.Signal) bool { return true }, "the app's Close emitted a signal")
	if closes.Load() != 1 {
		t.Errorf("cleanups after Close = %d", closes.Load())
	}
	if err := obj.Call(SessionIface+".Close", 0).Err; err == nil {
		t.Error("a closed session still answers")
	}
	// Shutdown closes the live session only, once, and says so.
	reg.clearAll()
	reg.clearAll()
	if closes.Load() != 2 {
		t.Errorf("cleanups after shutdown = %d, want 2", closes.Load())
	}
	if s := waittest.For(t, signals, "shutdown to emit Closed"); s.Path != second || s.Name != SessionIface+".Closed" {
		t.Errorf("signal = %v", s)
	}
	// A cleanup registered on a closed session runs at once.
	late, _ := reg.create("/org/freedesktop/portal/desktop/session/1_1/c", kindScreenCast, "org.app")
	reg.close(late)
	ran := false
	late.onClose(func() { ran = true })
	if !ran {
		t.Error("a cleanup on a closed session never ran")
	}
}

// A session answers only to the interfaces and the app that own it.
func TestSessionLookupChecksKindAndApp(t *testing.T) {
	bus := dbustest.Start(t)
	reg := newSessions(bus.Conn(t))
	path := dbus.ObjectPath("/org/freedesktop/portal/desktop/session/1_1/a")
	if _, err := reg.create(path, kindRemoteDesktop, "org.app"); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.lookup(path, "org.app", kindScreenCast, kindRemoteDesktop); err != nil {
		t.Errorf("own kind: %v", err)
	}
	if _, err := reg.create(path, kindScreenCast, "org.app"); err == nil {
		t.Error("a second session took a live path")
	}
	for _, tc := range []struct {
		path  dbus.ObjectPath
		app   string
		kinds []sessionKind
	}{
		{path, "org.app", []sessionKind{kindScreenCast}},
		{path, "org.other", []sessionKind{kindRemoteDesktop}},
		{"/org/freedesktop/portal/desktop/session/1_1/missing", "org.app", []sessionKind{kindRemoteDesktop}},
	} {
		if _, err := reg.lookup(tc.path, tc.app, tc.kinds...); err == nil {
			t.Errorf("lookup %s for %s as %v succeeded", tc.path, tc.app, tc.kinds)
		}
	}
}

// reading are options as a request of org.app's has them.
func reading(options Vardict) *vardict.Dict { return readOptions("test", "org.app", options) }

func TestOptions(t *testing.T) {
	o := reading(Vardict{
		"u32": dbus.MakeVariant(uint32(7)), "u64": dbus.MakeVariant(uint64(9)), "big": dbus.MakeVariant(uint64(1) << 40),
		"b": dbus.MakeVariant(true), "s": dbus.MakeVariant("hi"), "wrong": dbus.MakeVariant(int32(3)),
	})
	for key, want := range map[string]uint32{"u32": 7, "u64": 9} {
		if v, ok := optU32(o, key); !ok || v != want {
			t.Errorf("optU32 %s = %d, %v", key, v, ok)
		}
	}
	for _, key := range []string{"big", "wrong", "missing"} {
		if v, ok := optU32(o, key); ok || v != 0 {
			t.Errorf("optU32 %s read a value", key)
		}
	}
	if v, ok := vardict.Lookup[bool](o, "b"); !ok || !v {
		t.Error("a bool option")
	}
	if _, ok := vardict.Lookup[bool](o, "s"); ok {
		t.Error("a bool option read a string")
	}
	if vardict.Or(o, "s", "x") != "hi" || vardict.Or(o, "missing", "x") != "x" || vardict.Or(o, "b", "x") != "x" {
		t.Error("a string option with a fallback")
	}
}

// The host's GTK settings are what GTK 4 reads under the session's
// config home: the gtk-4.0 file, not gtk-3.0's.
func TestHostGTKSettingsReadGTK4sFiles(t *testing.T) {
	config := t.TempDir()
	t.Setenv(xdg.ConfigHomeEnv, config)
	t.Setenv(xdg.ConfigDirsEnv, t.TempDir())
	write := func(dir, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(config, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(config, dir, "settings.ini"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("gtk-3.0", "[Settings]\ngtk-icon-theme-name=Old\n")
	if got := loadGTKSettings(xdg.OS); got.IconThemeName != "" {
		t.Errorf("gtk-3.0 was read: %+v", got)
	}
	write("gtk-4.0", "[Settings]\ngtk-cursor-theme-name=Vimix\ngtk-cursor-theme-size=22\n")
	if got := loadGTKSettings(xdg.OS); got.CursorThemeName != "Vimix" || got.CursorThemeSize != 22 {
		t.Errorf("gtk-4.0 settings = %+v", got)
	}
}

// The backend follows the notification daemon and the wallpaper service
// through watches on its connection, and takes them off when it stops.
func TestAStoppedBackendLeavesItsConnectionWithoutMatchRules(t *testing.T) {
	t.Setenv(xdg.StateHomeEnv, t.TempDir())
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	t.Setenv(xdg.DataHomeEnv, t.TempDir())
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	t.Setenv(wmipc.SocketEnv, "")
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	stop, err := New(Deps{Conn: conn, Config: config.Load(t.TempDir(), config.DiscardDiagnostics), Spawner: spawn.New(), Now: time.Now, Getenv: noEnv, Resolve: noApps, WM: noLysWM.client}).Serve()
	if err != nil {
		t.Fatal(err)
	}
	if rules := dbustest.MatchRules(t, conn); len(rules) == 0 {
		stop()
		t.Fatal("the serving backend holds no match rule: nothing tells it of an action or an extraction")
	}
	stop()
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Fatalf("the stopped backend left the match rules %q", rules)
	}
}

func TestABackendRefusesDepsWithoutTheAppsItOpensWith(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("a backend without Deps.Resolve was built")
		}
	}()
	New(Deps{Config: config.Load("", config.DiscardDiagnostics), Spawner: spawn.New(), Now: time.Now, Getenv: noEnv})
}
