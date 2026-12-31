package settings

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/region"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tzdb"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/hibernate"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/sockdir"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/userdb"
	"github.com/stubbedev/lys/lib/userdb/userdbtest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/settings/internal/accounts"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/settings/internal/wmstate/wmstatetest"
	"github.com/stubbedev/lys/shell/service/sysinfo"
	"github.com/stubbedev/lys/shell/service/widgetipc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// testKit is a kit over a config directory holding configYAML, its
// loop invoke running inline.
var bothParts = parts{shell: true, wm: true}

// installedLysWM is the lys-wm on PATH, and the one that runs where
// wmipc.SocketEnv names it.
func installedLysWM() wmconfig.LysWM { return wmconfig.Over(runningLysWM(os.Getenv)) }

func testKit(t *testing.T, configYAML string) *kit {
	t.Helper()
	lyswmtest.OnPath(t)
	theme := widget.Current()
	t.Cleanup(func() {
		if widget.Current() != theme {
			widget.SetTheme(theme)
		}
	})
	s := testStore(t, configYAML)
	face := treetest.Font(t)
	k := &kit{
		env:               xdg.OS,
		mime:              mime.Load(xdg.OS.DataSearchPath()),
		face:              face,
		mono:              face,
		store:             s,
		wmChanges:         &config.Journal{},
		parts:             bothParts,
		invoke:            func(fn func()) { fn() },
		fileIcons:         widgets.NewFileIcons(func(fn func()) { fn() }),
		wmConfigured:      installedLysWM(),
		lysWM:             wmstatetest.Results{},
		systemBus:         func() (*dbus.Conn, error) { return nil, errors.New("no system bus in the tests") },
		network:           func() (netControl, error) { return nil, errors.New("no NetworkManager in the tests") },
		power:             func() (powerControl, error) { return nil, errors.New("no UPower in the tests") },
		pausing:           func() (pauseControl, error) { return nil, errors.New("no lys-power in the tests") },
		bluetooth:         func() (btControl, error) { return nil, errors.New("no BlueZ in the tests") },
		notify:            func(string, string) error { return errors.New("no notification daemon in the tests") },
		showToast:         func(widgetipc.Toast) error { return errors.New("no lys-shell in the tests") },
		clearHistory:      func() error { return errors.New("no lys-shell in the tests") },
		previewPicker:     func() error { return errors.New("no lys-shell in the tests") },
		chooseWallNote:    func() error { return errors.New("no lys-shell in the tests") },
		checkPAM:          func(context.Context, string) error { return errors.New("no lys-login in the tests") },
		readAccounts:      func() (accounts.Database, error) { return accounts.Database{}, errors.New("no accounts in the tests") },
		currentAccount:    fakeCurrentAccount(t),
		changeAccount:     func(context.Context, accounts.Request) error { return errors.New("no lys-users in the tests") },
		openURI:           func(string) error { return errors.New("no default apps in the tests") },
		signInOver:        noNetwork{},
		getenv:            func(string) string { return "" },
		i2c:               func() i2cAccess { return i2cAccess{} },
		hibernation:       func() ([]hibernate.Blocker, error) { return nil, errors.New("no hibernation probe in the tests") },
		onlineAccounts:    func() (accountsControl, error) { return nil, errors.New("no lys-accounts in the tests") },
		agents:            func() (agentsControl, error) { return nil, errors.New("no lys-agentd in the tests") },
		calendar:          func() (calendarControl, error) { return nil, errors.New("no lys-calendar in the tests") },
		notes:             func() (notesControl, error) { return nil, errors.New("no lys-notes in the tests") },
		contacts:          func() (contactsControl, error) { return nil, errors.New("no lys-contacts in the tests") },
		mailAccounts:      func() (mailControl, func(), error) { return nil, nil, errors.New("no lys-mail in the tests") },
		copySecret:        func(string) error { return errors.New("no clipboard in the tests") },
		copyText:          func(string) error { return errors.New("no clipboard in the tests") },
		barFont:           barview.Font,
		familyFont:        func(string) (render.Font, error) { return face, nil },
		fontFile:          func(string) (string, error) { return "", errors.New("no font store in the tests") },
		fileFamily:        func(string) (string, error) { return "", errors.New("no font files in the tests") },
		forgetImage:       func(render.ImageID) {},
		clock:             fakeclock.New(),
		dnd:               func() (dndControl, error) { return nil, errors.New("no lys-shell in the tests") },
		nightlight:        func() (nightlightControl, error) { return nil, errors.New("no lys-shell in the tests") },
		nightLocation:     func() (geo.Coordinates, error) { return geo.Coordinates{}, tzdb.ErrNoCoordinates },
		brightness:        func() (brightnessControl, error) { return nil, errors.New("no lys-shell in the tests") },
		vault:             func() (vaultControl, error) { return nil, errors.New("no lys-secrets in the tests") },
		cameras:           func() (cameraSource, func(), error) { return nil, nil, errors.New("no cameras in the tests") },
		sound:             func(context.Context) (*pulse.Service, error) { return nil, errors.New("no sound server in the tests") },
		alertSound:        func(string) (string, error) { return "", errors.New("no sound theme in the tests") },
		microphoneChoices: func() []devicechoice.DeviceChoice { return devicechoice.MicrophoneChoices(nil) },
		cameraChoices:     func() ([]devicechoice.DeviceChoice, error) { return devicechoice.NoCameras(), nil },
		disks:             func() []sysinfo.Disk { return slices.Clone(rootAndData) },
		trayItems:         func() trayListing { return trayListing{err: errors.New("no tray watcher in the tests")} },
		iconNames:         installedIconNames,
		themes:            loadThemes,
		grants:            func() (grantStore, func(), error) { return nil, nil, errors.New("no permission store in the tests") },
		connectDisplays: func(func([]outputs.Head)) (displayManager, error) {
			return nil, errors.New("no output manager in the tests")
		},
		scanApps:  desktopentry.AllApps,
		iconCache: icons.Default(),
		host:      osHost(),
		lists:     fixedLists(),
		greeter: greeterTarget{runtimeDir: t.TempDir(), run: func(context.Context, ...string) ([]byte, error) {
			return nil, errors.New("no privileged runs in the tests")
		}},
		defaults:    portalDefaults{dial: dialSessionBus},
		userManager: func() (userManager, func(), error) { return nil, nil, errors.New("no user manager in the tests") },
		keyring: func(context.Context) (*client.Client, func(), error) {
			return nil, nil, errors.New("no keyring daemon in the tests")
		},
		screenShares: func() (shareSource, func(), error) { return nil, nil, errors.New("no portal in the tests") },
		region:       func() (region.Prefs, error) { return region.Prefs{WeekStart: time.Monday}, nil },
		toast: func(text string, life time.Duration) (*widget.Toast, error) {
			return widget.NewToast(face, text, life), nil
		},
	}
	k.fingers = func() (int, error) { return fingersEnrolled(k.systemBus) }
	return k
}

// A test's kit puts back the widget theme the test found, so the scale
// a test styled its window at does not size the next test's widgets.
func TestAKitsStyledThemeEndsWithItsTest(t *testing.T) {
	before := widget.Current()
	t.Run("styled at scale two", func(t *testing.T) {
		k := testKit(t, "styling:\n  scale: 2\n")
		apptheme.New(k.store.svc.Config())
		if widget.Current() == before || widget.Current().Scale != 2 {
			t.Fatalf("the theme of a kit at scale 2 is at scale %v", widget.Current().Scale)
		}
	})
	if widget.Current() != before {
		t.Errorf("after a test styled at scale 2 the widget theme is at scale %v, want the %v it found", widget.Current().Scale, before.Scale)
	}
}

// holdAsync keeps the kit's work off the loop until the returned run
// hands it back to it, as the window's other threads hand it back, so a
// test can release a page before what it read lands.
func holdAsync(k *kit) (run func()) {
	var held []func()
	k.background = func(fn func()) { held = append(held, fn) }
	return func() {
		for len(held) > 0 {
			work := held
			held = nil
			for _, fn := range work {
				fn()
			}
		}
	}
}

var testUID = userdb.UID(intconv.Must[uint32](os.Getuid()))

// fakeCurrentAccount is the test's own account, "tester", as a fake
// user database of the test's serves it by the process's uid.
func fakeCurrentAccount(t *testing.T) func() (useraccount.Account, error) {
	t.Helper()
	return currentAccountAt(userdbtest.Serve(t, userdbtest.DB{Users: []userdb.User{{Name: "tester", UID: testUID, GID: userdb.GID(testUID), Home: t.TempDir()}}}))
}

// currentAccountAt looks the process's uid up in the user database at
// socket.
func currentAccountAt(socket string) func() (useraccount.Account, error) {
	return func() (useraccount.Account, error) { return useraccount.Lookup(context.Background(), socket, testUID) }
}

// holdsHostFiles reports whether dir is there and not one a test made.
func holdsHostFiles(dir string) bool {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return false
	}
	below, err := filepath.Rel(os.TempDir(), dir)
	return err != nil || below == "." || !filepath.IsLocal(below)
}

func TestOnlyADirectoryATestMadeHoldsNoHostFiles(t *testing.T) {
	made := t.TempDir()
	for dir, want := range map[string]bool{made: false, filepath.Join(made, "missing"): false, os.TempDir(): true, "/": true} {
		if got := holdsHostFiles(dir); got != want {
			t.Errorf("%s holds the machine's files: %v, want %v", dir, got, want)
		}
	}
}

func testStore(t *testing.T, configYAML string) store {
	t.Helper()
	dir := t.TempDir()
	if configYAML != "" {
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(configYAML), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	svc := config.Load(dir, config.DiscardDiagnostics)
	t.Cleanup(svc.Close)
	for _, pictures := range svc.Config().Wallpaper.PickerDirs("") {
		if holdsHostFiles(pictures) {
			t.Fatalf("the test's config lists the machine's pictures in %s", pictures)
		}
	}
	edited := newStore(svc)
	t.Cleanup(func() { edited.writer.Flush(config.FlushTimeout) })
	return edited
}

// runtimeFile is runtime.yaml's content.
func runtimeFile(t *testing.T, k *kit) string {
	t.Helper()
	k.store.writer.Flush(config.FlushTimeout)
	b, err := os.ReadFile(k.store.svc.RuntimePath())
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// runtimeValue is the value runtime.yaml holds at a dot path.
func runtimeValue(t *testing.T, k *kit, path string) (any, bool) {
	t.Helper()
	doc, err := config.ParseYAML(runtimeFile(t, k))
	if err != nil {
		t.Fatalf("runtime.yaml: %v", err)
	}
	return config.PathValue(doc, path)
}

func TestSourceBadges(t *testing.T) {
	k := testKit(t, "bar:\n  dropdown-shadow: false\n  dropdown-autohide: true\n")
	t.Run("default shows nothing", func(t *testing.T) {
		if got := sourceOf(k.store, "bar.dropdown-freeze-label"); got != (sourceInfo{}) {
			t.Errorf("default = %+v, want no badge", got)
		}
	})
	t.Run("a config value off the default is config", func(t *testing.T) {
		got := k.store.source("bar.dropdown-shadow")
		if !got.badge || got.class != "info" || !got.reset || got.label != locale.T().Get("settings-source-config") {
			t.Errorf("config = %+v, want the info badge and a reset to the default", got)
		}
	})
	t.Run("a config value equal to the default shows nothing", func(t *testing.T) {
		if d, _ := config.DefaultValue("bar.dropdown-autohide"); d != true {
			t.Fatalf("test premise: dropdown-autohide defaults to %v", d)
		}
		if got := k.store.source("bar.dropdown-autohide"); got.badge || got.reset {
			t.Errorf("config at default = %+v, want no badge", got)
		}
	})
	t.Run("a runtime value alone is custom, over config an override", func(t *testing.T) {
		_ = k.store.set("bar.dropdown-freeze-label", false)
		if got := k.store.source("bar.dropdown-freeze-label"); got.class != "success" || !got.reset || !got.badge {
			t.Errorf("runtime only = %+v, want the custom badge with reset", got)
		}
		_ = k.store.set("bar.dropdown-shadow", false)
		got := k.store.source("bar.dropdown-shadow")
		if got.class != "warning" || !got.reset || got.tooltip != locale.T().Attr("settings-source-override", "description") {
			t.Errorf("runtime over config = %+v, want the override badge with reset", got)
		}
		_ = k.store.set("bar.dropdown-freeze-label", true)
		if got := k.store.source("bar.dropdown-freeze-label"); got.reset || got.badge {
			t.Errorf("a custom value holding the default = %+v, want no badge and no reset", got)
		}
		k.store.reset("bar.dropdown-shadow")
		if v := k.store.value("bar.dropdown-shadow"); v != true {
			t.Errorf("reset over the config's false left %v, want the default true", v)
		}
		if got := k.store.source("bar.dropdown-shadow"); got.reset {
			t.Errorf("after the reset = %+v, want no reset", got)
		}
	})
}

func TestToggleWritesAndPersistsAndRefreshesSilently(t *testing.T) {
	k := testKit(t, "")
	c := newToggle(k, slotAt[bool](k.store, "bar.dropdown-shadow"))
	if !c.root.On() {
		t.Fatal("the switch does not show the default (on)")
	}
	c.root.SetOn(false)
	if v := k.store.value("bar.dropdown-shadow"); v != false {
		t.Errorf("value after toggling = %v, want false", v)
	}
	if v, ok := runtimeValue(t, k, "bar.dropdown-shadow"); !ok || v != false {
		t.Errorf("runtime.yaml = %q, want the override saved", runtimeFile(t, k))
	}
	// An external reset refreshes the switch without writing back.
	k.store.reset("bar.dropdown-shadow")
	c.refresh()
	if !c.root.On() || k.store.svc.Source("bar.dropdown-shadow") != config.SourceDefault {
		t.Error("a refresh wrote the value back as an override")
	}
}

func TestEnumSelectLabelsAndWrites(t *testing.T) {
	k := testKit(t, "")
	meta, _ := config.Field("osd.position")
	c := newChoiceControl(k, slotAt[string](k.store, "osd.position"), enumChoice(meta))
	selection := func(c *choiceControl) string { return c.pick.Items()[c.pick.Selected()] }
	if got, want := selection(c), locale.T().Get("enum-screen-position-bottom-center"); got != want {
		t.Errorf("selection %q, want the default's label %q", got, want)
	}
	pickChoice(c.pick, 0)
	if v := k.store.value("osd.position"); v != "top-left" {
		t.Errorf("value = %v, want top-left", v)
	}
	vpn, _ := config.Field("modules.network.vpn-show")
	named := newChoiceControl(k, slotAt[string](k.store, "modules.network.vpn-show"), enumChoice(vpn))
	if got, want := selection(named), locale.T().Get("enum-vpn-show-auto"); got != want {
		t.Errorf("Show VPN State reads %q, want its label %q", got, want)
	}
	// A refresh does not write.
	k.store.reset("osd.position")
	c.refresh()
	if k.store.svc.Source("osd.position") != config.SourceDefault || c.pick.Selected() != 4 {
		t.Errorf("refresh: source %v selected %d", k.store.svc.Source("osd.position"), c.pick.Selected())
	}
}

func TestNumberWritesWholeNumbersAndClamps(t *testing.T) {
	k := testKit(t, "")
	meta, _ := config.Field("osd.duration-ms")
	c, err := autoEditor(k, k.store.place("osd.duration-ms"), "osd.duration-ms", meta)
	if err != nil {
		t.Fatal(err)
	}
	n := mustPartAt[*number](c.widget())
	if n.root.Value() != 2500 {
		t.Fatalf("value %v, want the default 2500", n.root.Value())
	}
	n.root.KeyAction(widget.KeyUp, 0)
	if v := k.store.value("osd.duration-ms"); v != int64(2501) {
		t.Errorf("stored %#v, want int64 2501", v)
	}
	scale, _ := config.Field("styling.scale")
	s := newNumber(k, slotAt[float64](k.store, "styling.scale"), spinRange{lo: scale.Min, hi: scale.Max, step: 0.05, digits: 2})
	s.root.SelectAll()
	s.root.Insert("9")
	s.root.KeyAction(widget.KeyEnter, 0)
	if v := k.store.value("styling.scale"); v != float64(3) {
		t.Errorf("scale stored %#v, want clamped to 3", v)
	}
}

func TestTextCommitsOnEnterWithTheDirtyBadge(t *testing.T) {
	k := testKit(t, "")
	const path = "modules.screenshot.label"
	meta, _ := config.Field(path)
	c, _ := autoEditor(k, k.store.place(path), path, meta)
	tx := mustPartAt[*text](c.widget())
	if want, _ := k.store.value(path).(string); tx.root.Text() != want || tx.badge.Visible() {
		t.Fatalf("initial %q badge %v", tx.root.Text(), tx.badge.Visible())
	}
	tx.root.SelectAll()
	tx.root.Insert("Aarhus")
	if !tx.badge.Visible() || k.store.svc.Source(path) != config.SourceDefault {
		t.Fatal("typing did not mark the entry unsaved, or wrote early")
	}
	tx.root.KeyAction(widget.KeyEnter, 0)
	if v := k.store.value(path); v != "Aarhus" || tx.badge.Visible() {
		t.Errorf("after Enter value %v badge %v", v, tx.badge.Visible())
	}
	// A value the field refuses keeps the badge up and writes nothing.
	bg := newText(k, slotAt[string](k.store, "styling.palette.bg"), false)
	bg.root.SelectAll()
	bg.root.Insert("#zz")
	bg.root.KeyAction(widget.KeyEnter, 0)
	if !bg.badge.Visible() || k.store.svc.Source("styling.palette.bg") != config.SourceDefault {
		t.Error("a refused commit cleared the unsaved badge or wrote")
	}
	// A refresh is not an edit.
	tx.refresh()
	if tx.badge.Visible() {
		t.Error("a refresh raised the unsaved badge")
	}
	// Clearing an optional drops its override.
	opt, _ := config.Field("modules.weather.visual-crossing-key")
	key := newText(k, slotAt[string](k.store, "modules.weather.visual-crossing-key"), opt.Optional)
	key.root.Insert("abc")
	key.root.KeyAction(widget.KeyEnter, 0)
	if k.store.svc.Source("modules.weather.visual-crossing-key") != config.SourceRuntime {
		t.Fatal("the key was not set")
	}
	key.root.SelectAll()
	key.root.Backspace()
	key.root.KeyAction(widget.KeyEnter, 0)
	if k.store.svc.Source("modules.weather.visual-crossing-key") != config.SourceDefault {
		t.Error("an emptied optional kept its override")
	}
}

func TestSliderCommitsPercentages(t *testing.T) {
	k := testKit(t, "")
	c := mustPartAt[*slider](fieldControl(k, k.store, field("bar.dropdown-opacity")).widget())
	if c.root.Value() != 75 || c.root.ValueLabel().Text() != unitPercent.format(0)(75) {
		t.Fatalf("slider %v %q, want the default 75%%", c.root.Value(), c.root.ValueLabel().Text())
	}
	c.root.Knob.SetValue(42.4)
	if v := k.store.value("bar.dropdown-opacity"); v != int64(42) {
		t.Errorf("stored %#v, want int64 42", v)
	}
}

func TestFieldControlRefusesWhatItCannotEdit(t *testing.T) {
	k := testKit(t, "")
	meta, _ := config.Field("osd.presets")
	if _, err := autoEditor(k, k.store.place("osd.presets"), "osd.presets", meta); err == nil {
		t.Error("a list got an auto editor")
	}
	defer func() {
		if recover() == nil {
			t.Error("a row naming no field built")
		}
	}()
	fieldControl(k, k.store, field("osd.nope"))
}

func TestRowResetButtonFollowsTheOverride(t *testing.T) {
	k := testKit(t, "")
	spec := field("bar.dropdown-shadow")
	row := newFieldRow(k, k.store, spec)
	if row.reset.button.Enabled() || row.badge.Visible() || !strings.Contains(row.reset.button.InlineStyle(), "opacity: 0") {
		t.Fatal("a default row shows a live reset or a badge")
	}
	mustPartAt[*toggle](row.ctl.widget()).root.SetOn(false)
	row.refresh()
	if !row.reset.button.Enabled() || !row.badge.Visible() || !row.badge.HasClass("success") || row.reset.button.InlineStyle() != "" {
		t.Fatal("an override did not arm the reset and the badge")
	}
	row.reset.button.ClickAt(widget.Point{})
	row.refresh()
	if row.reset.button.Enabled() || k.store.svc.Source("bar.dropdown-shadow") != config.SourceDefault || !mustPartAt[*toggle](row.ctl.widget()).root.On() {
		t.Error("reset did not clear the override and refresh the control")
	}
	if _, ok := runtimeValue(t, k, "bar.dropdown-shadow"); ok {
		t.Errorf("runtime.yaml still holds the reset value: %q", runtimeFile(t, k))
	}
}

// Every page the layout lists is complete: its keys are in the
// settings FTL and every row builds. Every page of the window keeps to
// the window beside the sidebar.
func TestEveryPageBuilds(t *testing.T) {
	k := testKit(t, "")
	tr := locale.T()
	ids := map[string]bool{}
	w := newWindow(k, k.store.svc.Config(), func(_ time.Duration, fn func()) { fn() })
	for _, s := range w.sections {
		if !tr.Has(s.key) {
			t.Errorf("section key %s missing", s.key)
		}
		for _, p := range s.pages {
			if ids[p.id] {
				t.Errorf("page id %s twice", p.id)
			}
			ids[p.id] = true
			for _, key := range []string{p.section, p.navKey, p.header} {
				if !tr.Has(key) {
					t.Errorf("%s: key %s missing", p.id, key)
				}
			}
			for _, sec := range p.sections {
				if !tr.Has(sec.title) {
					t.Errorf("%s: section title %s missing", p.id, sec.title)
				}
				if !tr.HasAttr(sec.title, "description") {
					t.Errorf("%s: section %s has no description", p.id, sec.title)
				}
				for _, r := range sec.rows {
					if !tr.Has(r.labelKey()) {
						t.Errorf("%s: row %s label %s missing", p.id, r.path, r.labelKey())
					}
					if !tr.HasAttr(r.labelKey(), "description") {
						t.Errorf("%s: row %s has no description", p.id, r.path)
					}
				}
			}
			w.show(p.id)
			page := w.page
			assertPageFits(t, w)
			if len(page.rows) == 0 && p.footer == nil && p.lead == nil {
				t.Errorf("%s: no rows", p.id)
			}
			untippedIconButtons(t, p.id, page)
		}
	}
	if len(ids) == 0 {
		t.Fatal("the layout lists no page")
	}
}

// fakeAfter queues the delayed calls for the test to run.
type fakeAfter struct{ queued []func() }

func (f *fakeAfter) after(_ time.Duration, fn func()) { f.queued = append(f.queued, fn) }

func (f *fakeAfter) run() {
	q := f.queued
	f.queued = nil
	for _, fn := range q {
		fn()
	}
}

// sidebarItem is the sidebar's row for the page labelled navKey.
func sidebarItem(t *testing.T, w *window, navKey string) *widget.Button {
	t.Helper()
	return treetest.Button(t, w.sidebar, locale.T().Get(navKey))
}

// Each nav section is a collapsible group: its label folds the pages
// and unfolds them again.
func TestSidebarSectionsCollapse(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), (&fakeAfter{}).after)
	widget.SizeWithin(w.root, widget.Size{W: windowWidth, H: windowHeight})
	w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
	sec := w.sections[0]
	head := treetest.Button(t, w.sidebar, locale.T().Get(sec.key))
	item := sidebarItem(t, w, sec.pages[0].navKey)
	if !widget.IsVisible(item) {
		t.Fatal("a section opens folded")
	}
	head.ClickAt(widget.Point{})
	if widget.IsVisible(item) {
		t.Error("a toggled section stayed open")
	}
	head.ClickAt(widget.Point{})
	if !widget.IsVisible(item) {
		t.Error("a second toggle did not reopen it")
	}
}

// The sidebar resizes up to 25rem at the styling scale, the cap
// following a scale change and pulling a wider sidebar in.
func TestSidebarDragIsClampedToTheScaledLimit(t *testing.T) {
	k := testKit(t, "styling:\n  scale: 2.0\n")
	w := newWindow(k, k.store.svc.Config(), (&fakeAfter{}).after)
	if got := w.sidebarLimit(); got != 800 {
		t.Fatalf("limit = %d, want 25rem at scale 2 (800)", got)
	}
	if got := k.px(windowWidth); got != 2*windowWidth {
		t.Errorf("window width = %d at scale 2, want %d", got, 2*windowWidth)
	}
	if got := k.px(windowHeight); got != 2*windowHeight {
		t.Errorf("window height = %d at scale 2, want %d", got, 2*windowHeight)
	}
	if got := w.sidebar.Width(); got != 2*defaultSidebarWidth {
		t.Errorf("opens %d wide, want %d", got, 2*defaultSidebarWidth)
	}
	w.sidebar.SetWidth(600)
	w.refresh()
	if got := w.sidebar.Width(); got != 600 {
		t.Errorf("width %d, want 600 kept under the limit", got)
	}
	if err := k.store.set("styling.scale", 1.0); err != nil {
		t.Fatal(err)
	}
	w.refresh()
	if got := w.sidebar.Width(); got != 400 {
		t.Errorf("width %d after the scale fell to 1, want the 400 cap", got)
	}
}

// The keys resize the sidebar by its edge, a splitter with a name, from the
// width it opens with down to the least and up to the limit.
func TestTheSidebarResizesByTheKeys(t *testing.T) {
	w := laidOutPage(t, "", "notifications", sweepW)
	var edges []widget.Widget
	treetest.Walk(w.sidebar, func(x widget.Widget) {
		if widget.RoleOf(x) == widget.RoleSplitter {
			edges = append(edges, x)
		}
	})
	if len(edges) != 1 {
		t.Fatalf("the window has %d splitters, want the sidebar's edge alone", len(edges))
	}
	if got, want := widget.Describe(edges[0]).Name, locale.T().Get("settings-sidebar-width"); got != want {
		t.Errorf("the edge is named %q, want %q", got, want)
	}
	r := &widget.Router{Root: w.root}
	if err := r.SetFocus(edges[0]); err != nil {
		t.Fatal(err)
	}
	opened := w.sidebar.Width()
	if r.KeyAction(widget.KeyRight, 0); w.sidebar.Width() <= opened {
		t.Errorf("Right took the sidebar from %d to %d, want it wider", opened, w.sidebar.Width())
	}
	if r.KeyAction(widget.KeyHome, 0); w.sidebar.Width() != w.k.px(minSidebarWidth) {
		t.Errorf("Home took the sidebar to %d, want the least, %d", w.sidebar.Width(), w.k.px(minSidebarWidth))
	}
	if r.KeyAction(widget.KeyEnd, 0); w.sidebar.Width() != w.sidebarLimit() {
		t.Errorf("End took the sidebar to %d, want the limit, %d", w.sidebar.Width(), w.sidebarLimit())
	}
}

// The reset-all confirm is lys-ui's modal alert: Esc and cancel keep
// the overrides, Enter answers nothing, and only the destructive
// confirm drops them.
func TestResetAllConfirmation(t *testing.T) {
	k := testKit(t, "")
	_ = k.store.set("osd.enabled", false)
	cfg := resetAllDialog(k)
	if !cfg.Modal || cfg.Bare || cfg.CancelResponse != app.ResponseCancel || cfg.DefaultResponse != "" {
		t.Errorf("dialog modal %v bare %v cancel %q default %q, want a modal alert Esc cancels and Enter leaves alone",
			cfg.Modal, cfg.Bare, cfg.CancelResponse, cfg.DefaultResponse)
	}
	if cfg.Title != locale.T().Get("settings-reset-all-title") {
		t.Errorf("title %q", cfg.Title)
	}
	want := []app.DialogButton{
		{Label: locale.T().Get("settings-cancel"), Response: app.ResponseCancel, Role: app.ButtonRoleCancel, Appearance: app.AppearancePlain},
		{Label: locale.T().Get("settings-reset-all-confirm"), Response: responseConfirm, Appearance: app.AppearanceDestructive},
	}
	if !slices.Equal(cfg.Buttons, want) {
		t.Errorf("buttons %+v, want cancel then the destructive confirm, neither on Enter", cfg.Buttons)
	}
	cfg.OnResponse(app.ResponseCancel)
	if k.store.svc.Source("osd.enabled") == config.SourceDefault {
		t.Error("cancelling reset the overrides")
	}
	cfg.OnResponse(responseConfirm)
	if k.store.svc.Source("osd.enabled") != config.SourceDefault {
		t.Error("reset-all kept an override")
	}
	k.store.writer.Flush(config.FlushTimeout)
	if _, err := os.Stat(k.store.svc.RuntimePath()); !os.IsNotExist(err) {
		t.Errorf("runtime.yaml survived reset-all: %v", err)
	}
}

// A field of a value struct writes, reads, unsets and resets through
// its leaf.
func TestValueStructFields(t *testing.T) {
	k := testKit(t, "animations:\n  osd:\n    enter: zoom\n")
	if got := k.store.value("animations.osd.enter"); got != "zoom" {
		t.Fatalf("enter = %v, want the config's zoom", got)
	}
	if err := k.store.set("animations.osd.enter-duration-ms", int64(300)); err != nil {
		t.Fatal(err)
	}
	if err := k.store.set("animations.osd.enter", "fade"); err != nil {
		t.Fatal(err)
	}
	rv, _ := k.store.svc.RuntimeValue("animations.osd")
	if m, _ := rv.(map[string]any); m["enter"] != "fade" || m["enter-duration-ms"] != int64(300) {
		t.Fatalf("runtime leaf = %#v, want both fields", rv)
	}
	if src := k.store.source("animations.osd.enter"); src.class != "warning" || !src.reset {
		t.Errorf("a set field over config = %+v, want the override badge", src)
	}
	// with_field_reset: the field takes the baseline's, the rest stays.
	k.store.dropOverride("animations.osd.enter")
	if k.store.value("animations.osd.enter") != "zoom" || k.store.value("animations.osd.enter-duration-ms") != int64(300) {
		t.Errorf("after reset enter %v duration %v, want zoom and 300 kept",
			k.store.value("animations.osd.enter"), k.store.value("animations.osd.enter-duration-ms"))
	}
	k.store.unset("animations.osd.enter-duration-ms")
	if v := k.store.value("animations.osd.enter-duration-ms"); v != nil {
		t.Errorf("an unset field reads %v, want none", v)
	}
	if src := sourceOf(k.store, "animations.osd.enter-duration-ms"); src.badge {
		t.Errorf("an unset field badges: %+v", src)
	}
	// A field reset with no runtime value writes nothing.
	k.store.reset("animations.lock.enter")
	if _, ok := runtimeValue(t, k, "animations.lock"); ok {
		t.Error("a reset without an override wrote one")
	}
	if _, ok := runtimeValue(t, k, "animations.osd"); !ok {
		t.Errorf("runtime.yaml = %q, want the struct saved", runtimeFile(t, k))
	}
}

func TestAFieldOfAValueStructKeepsWhatAnotherProgramMadeOfTheStruct(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(store)
		want map[string]any
	}{
		"set":   {func(s store) { _ = s.set("animations.osd.enter", "fade") }, map[string]any{"enter": "fade", "exit": "slide-up"}},
		"unset": {func(s store) { s.unset("animations.osd.enter") }, map[string]any{"exit": "slide-up"}},
		"reset": {func(s store) { s.dropOverride("animations.osd.enter") }, map[string]any{"enter": "zoom", "exit": "slide-up"}},
	} {
		t.Run(name, func(t *testing.T) {
			k := testKit(t, "animations:\n  osd:\n    enter: zoom\n")
			if err := k.store.set("animations.osd.exit", "fade"); err != nil {
				t.Fatal(err)
			}
			k.store.writer.Flush(config.FlushTimeout)
			other := config.Load(k.store.svc.Dir(), config.DiscardDiagnostics)
			if err := other.Override("animations.osd.exit", "slide-up"); err != nil {
				t.Fatal(err)
			}
			tc.edit(k.store)
			if got, _ := runtimeValue(t, k, "animations.osd"); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("runtime.yaml holds %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOptionalEnumInheritsOrPicks(t *testing.T) {
	k := testKit(t, "")
	meta, _ := config.Field("animations.enter")
	c := newChoiceControl(k, slotAt[string](k.store, "animations.enter"), enumChoice(meta))
	if c.pick.Selected() != 0 || c.pick.Items()[0] != locale.T().Get("settings-inherited") {
		t.Fatalf("unset shows %q", c.pick.Items()[c.pick.Selected()])
	}
	pickChoice(c.pick, 2)
	if v := k.store.value("animations.enter"); v != meta.Variants[1] {
		t.Errorf("picked %v, want %s", v, meta.Variants[1])
	}
	pickChoice(c.pick, 0)
	if k.store.svc.Source("animations.enter") != config.SourceDefault {
		t.Error("inherit kept the override")
	}
	_ = k.store.set("animations.enter", meta.Variants[3])
	c.refresh()
	if c.pick.Selected() != 4 {
		t.Errorf("refresh selected %d, want the set variant (4)", c.pick.Selected())
	}
}

// A coordinate keeps its fraction and can go back to unset; a whole
// number editor would round it away.
func TestAnOptionalFractionKeepsItsFraction(t *testing.T) {
	k := testKit(t, "")
	var stored any
	s := memoryPlace(&stored, nil)
	c := newOptionalNumber(k, slotOf[float64](s), spinRange{lo: -90, hi: 90, step: 0.1, digits: 4}, 0)
	if !c.root.Empty() || c.root.Placeholder() != locale.T().Get("settings-inherited") {
		t.Fatal("an unset fraction does not read as inherited")
	}
	c.root.KeyAction(widget.KeyUp, 0)
	if v, ok := stored.(float64); !ok || math.Abs(v-0.1) > 1e-9 {
		t.Fatalf("a step wrote %v, want 0.1", stored)
	}
	emptySpin(c.root.SpinButton)
	if stored != nil {
		t.Errorf("emptying kept %v", stored)
	}
}

func TestOptionalNumberInheritsUntilSet(t *testing.T) {
	k := testKit(t, "")
	const path = "animations.enter-duration-ms"
	c := mustPartAt[*optionalNumber](shellControl(t, k, path, animationDuration).widget())
	if !c.root.Empty() || c.root.Text() != "" {
		t.Fatalf("an unset duration shows %q", c.root.Text())
	}
	c.root.KeyAction(widget.KeyUp, 0)
	if v := k.store.value(path); v != int64(durationFallbackMS+durationStepMS) || c.root.Empty() {
		t.Fatalf("a step from inherited wrote %v, want one step past the fallback", v)
	}
	c.root.SelectAll()
	c.root.Insert("450")
	c.root.KeyAction(widget.KeyEnter, 0)
	if v := k.store.value(path); v != int64(450) {
		t.Errorf("typing wrote %v", v)
	}
	emptySpin(c.root.SpinButton)
	if k.store.svc.Source(path) != config.SourceDefault || !c.root.Empty() {
		t.Error("emptying kept the value")
	}
	_ = k.store.set(path, int64(300))
	c.refresh()
	if c.root.Empty() || c.root.Value() != 300 {
		t.Fatalf("refresh shows empty %v at %v", c.root.Empty(), c.root.Value())
	}
	k.store.unset(path)
	c.refresh()
	if !c.root.Empty() {
		t.Error("an outside unset left a value shown")
	}
}

// emptySpin clears a spin's text and commits, as a user emptying it does.
func emptySpin(s *widget.SpinButton) {
	s.SelectAll()
	s.Backspace()
	s.KeyAction(widget.KeyEnter, 0)
}

func TestSizeEditorModes(t *testing.T) {
	k := testKit(t, "")
	c := newSizeEditor(k, slotAt[config.Size](k.store, "osd.margin"), config.OsdMarginBaseRem)
	if c.mode.Selected() != sizeScale || c.spin.Value() != 1 {
		t.Fatalf("default margin shows mode %d value %v, want scale 1", c.mode.Selected(), c.spin.Value())
	}
	pickChoice(c.mode, sizePx)
	if v := k.store.value("osd.margin"); v != "150px" || c.spin.Value() != 150 {
		t.Errorf("to px wrote %v (spin %v), want the base's 150px", v, c.spin.Value())
	}
	pickChoice(c.mode, sizeScale)
	if v := k.store.value("osd.margin"); v != float64(1) {
		t.Errorf("back to scale wrote %#v, want 1", v)
	}
	_ = k.store.set("osd.margin", "40px")
	c.refresh()
	if c.mode.Selected() != sizePx || c.spin.Value() != 40 {
		t.Errorf("refresh from 40px: mode %d value %v", c.mode.Selected(), c.spin.Value())
	}
	if k.store.value("osd.margin") != "40px" {
		t.Error("a refresh wrote")
	}
}

// fakePickers records what the editors asked for and answers on cue.
type fakePickers struct {
	anchor, content, focus widget.Widget
	closed                 int
	fileFn                 func(string)
	folderFn               func(string)
	fontIn                 string
	fontMono               bool
	fontFn                 func(string)
	dialogs                []app.DialogConfig
	dialogsClosed          int
}

func (f *fakePickers) dialog(cfg app.DialogConfig) func() {
	f.dialogs = append(f.dialogs, cfg)
	return func() { f.dialogsClosed++ }
}

// respond answers the last dialog opened with r, as its button would:
// a response the dialog vetoes leaves it open.
func (f *fakePickers) respond(r string) (closed bool) {
	cfg := f.dialogs[len(f.dialogs)-1]
	if cfg.ValidateResponse != nil && !cfg.ValidateResponse(r) {
		return false
	}
	if cfg.OnResponse != nil {
		cfg.OnResponse(r)
	}
	if cfg.OnClosed != nil {
		cfg.OnClosed()
	}
	return true
}

func (f *fakePickers) popover(anchor, content, focus widget.Widget) func() {
	f.anchor, f.content, f.focus = anchor, content, focus
	return func() { f.closed++ }
}

func (f *fakePickers) openFile(fn func(string)) { f.fileFn = fn }

func (f *fakePickers) openFolder(fn func(string)) { f.folderFn = fn }

func (f *fakePickers) font(family string, monospace bool, fn func(string)) {
	f.fontIn, f.fontMono, f.fontFn = family, monospace, fn
}

// The font button opens lys-ui's font dialog at the configured family,
// limited to monospace families for the monospace field only, and the
// dialog's pick is written and shown.
func TestFontEditorPicksAFamily(t *testing.T) {
	k := testKit(t, "")
	f := &fakePickers{}
	k.pickers = f
	c := newFontEditor(k, slotAt[string](k.store, "general.font-sans"), false)
	want, _ := k.store.value("general.font-sans").(string)
	if c.label.Text() != want {
		t.Fatalf("label %q, want the configured family %q", c.label.Text(), want)
	}
	c.btn.ClickAt(widget.Point{})
	if f.fontFn == nil || f.fontIn != want || f.fontMono {
		t.Fatalf("dialog opened at %q mono %v, want %q for every family", f.fontIn, f.fontMono, want)
	}
	f.fontFn("Noto Sans")
	if v := k.store.value("general.font-sans"); v != "Noto Sans" {
		t.Errorf("picked %v, want Noto Sans", v)
	}
	c.refresh()
	if c.label.Text() != "Noto Sans" {
		t.Errorf("label %q after the pick", c.label.Text())
	}
	mono := newFontEditor(k, slotAt[string](k.store, "general.font-mono"), true)
	mono.btn.ClickAt(widget.Point{})
	if !f.fontMono {
		t.Error("the monospace field's dialog offers every family")
	}
}

// The monospace font row is the one whose dialog lists monospace
// families; the sans row is not.
func TestFontRowsPickTheirKind(t *testing.T) {
	k := testKit(t, "")
	f := &fakePickers{}
	k.pickers = f
	rows := map[string]rowSpec{}
	for _, sec := range layout(k.store.svc.Config(), bothParts) {
		for _, page := range sec.pages {
			for _, ps := range page.sections {
				for _, r := range ps.rows {
					rows[r.path] = r
				}
			}
		}
	}
	for path, mono := range map[string]bool{"general.font-sans": false, "general.font-mono": true} {
		spec, ok := rows[path]
		if !ok {
			t.Fatalf("no settings row for %s", path)
		}
		ed := mustPartAt[*fontEditor](fieldControl(k, k.store, spec).widget())
		if ed.monospace != mono {
			t.Errorf("%s editor monospace %v, want %v", path, ed.monospace, mono)
		}
	}
}

func TestAFontRowShowsASampleInItsFamily(t *testing.T) {
	k := testKit(t, "general:\n  font-sans: Inter\n")
	face := k.face
	var loaded []string
	k.familyFont = func(family string) (render.Font, error) {
		loaded = append(loaded, family)
		if family == "Missing Sans" {
			return nil, errors.New("not installed")
		}
		return face, nil
	}
	tr := locale.T()
	ed := mustPartAt[*fontEditor](fieldControl(k, k.store, pageRow(t, "fonts", "general.font-sans")).widget())
	if !slices.Equal(loaded, []string{"Inter"}) || !ed.sample.Visible() || ed.problem.root.Visible() || ed.sample.Text() != tr.Get("settings-font-sample") {
		t.Fatalf("loaded %q, sample %q shown %v, problem shown %v", loaded, ed.sample.Text(), ed.sample.Visible(), ed.problem.root.Visible())
	}
	if err := k.store.set("general.font-sans", "Missing Sans"); err != nil {
		t.Fatal(err)
	}
	ed.refresh()
	ed.refresh()
	want := tr.Get("settings-font-unavailable", i18n.Str("family", "Missing Sans"))
	if !slices.Equal(loaded, []string{"Inter", "Missing Sans"}) || ed.sample.Visible() || ed.problem.Text() != want || ed.problem.detail.Text() != "not installed" || ed.problem.detail.Visible() {
		t.Fatalf("loaded %q, sample shown %v, problem %q over %q", loaded, ed.sample.Visible(), ed.problem.Text(), ed.problem.detail.Text())
	}
	mono := mustPartAt[*fontEditor](fieldControl(k, k.store, pageRow(t, "fonts", "general.font-mono")).widget())
	if mono.sample.Text() != tr.Get("settings-font-sample-mono") {
		t.Errorf("the monospace sample reads %q", mono.sample.Text())
	}
}

// popoverHost is the surface host of a test tree: it records the
// popovers its widgets open and closes them on cue.
type popoverHost struct {
	opened []widget.Widget
	menus  [][]widget.MenuItem
	closed int
}

func (h *popoverHost) OpenMenu(_ widget.Boundser, _ widget.TextFace, items []widget.MenuItem, _ widget.MenuOptions) {
	h.menus = append(h.menus, items)
}

func (h *popoverHost) OpenPopover(_ widget.Boundser, content widget.Widget, opts widget.PopoverOptions) func() {
	h.opened = append(h.opened, content)
	return func() {
		h.closed++
		if opts.OnClosed != nil {
			opts.OnClosed()
		}
	}
}

func (h *popoverHost) Focus(widget.Widget) error { return nil }

// hosted puts w in a root the returned host serves.
func hosted(w widget.Widget) (*widget.Box, *popoverHost) {
	root := widget.NewBox(widget.Row, 0, 0)
	root.Append(w, false)
	h := &popoverHost{}
	widget.SetSurfaceHost(root, h)
	return root, h
}

// click presses and releases the left button on target in root.
func click(root widget.Widget, target widget.Boundser) {
	r, p := treetest.Pointer(root, target, 600, 600)
	r.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
	r.Release(evdev.BTNLeft, p, widget.NoInputTime)
}

// The color editor is lys-ui's color button: a click opens its swatch
// picker at the stored color, a swatch's pick is written as hex and
// closes it, a chooser edit with alpha is written as #rrggbbaa, and a
// refresh shows the stored color without writing it back.
func TestColorEditorWritesThePickersPick(t *testing.T) {
	k := testKit(t, "lock:\n  background-color: \"#336699\"\n")
	c := newHexColorEditor(k, slotAt[string](k.store, "login.background-color")).button
	root, host := hosted(c.widget())
	if c.root.Color() != render.RGB(0x33, 0x66, 0x99) {
		t.Fatalf("shows %#08x, want the stored #336699", uint32(c.root.Color()))
	}
	click(root, &c.root)
	if len(host.opened) != 1 {
		t.Fatalf("a click opened %d popovers, want the picker", len(host.opened))
	}
	pickers := treetest.All[*widget.SwatchPicker](host.opened[0])
	if len(pickers) != 1 || pickers[0].Color() != render.RGB(0x33, 0x66, 0x99) {
		t.Fatalf("the popover holds %d swatch pickers, want one at the stored color", len(pickers))
	}
	swatches := treetest.WithClass(host.opened[0], "swatch")
	if len(swatches) != len(widget.DefaultSwatches()) {
		t.Fatalf("the picker offers %d swatches, want the %d presets", len(swatches), len(widget.DefaultSwatches()))
	}
	click(host.opened[0], swatches[4].(*widget.Button))
	if want := render.FormatHex(widget.DefaultSwatches()[4]); k.store.value("login.background-color") != want || host.closed != 1 {
		t.Errorf("a swatch pick wrote %v (closed %d), want %s and the picker closed", k.store.value("login.background-color"), host.closed, want)
	}
	click(root, &c.root)
	pickers = treetest.All[*widget.SwatchPicker](host.opened[1])
	pickers[0].OnEdited(render.RGBA(0xff, 0, 0, 0x80))
	if v := k.store.value("login.background-color"); v != "#ff000080" {
		t.Errorf("a translucent edit wrote %v, want #rrggbbaa", v)
	}
	before := runtimeFile(t, k)
	c.root.SetColor(render.RGB(1, 2, 3))
	c.refresh()
	if c.root.Color() != render.RGBA(0xff, 0, 0, 0x80) || runtimeFile(t, k) != before {
		t.Errorf("refresh shows %#08x and wrote %v, want the stored color, nothing written", uint32(c.root.Color()), runtimeFile(t, k) != before)
	}
}

func TestFileEditorBrowses(t *testing.T) {
	k := testKit(t, "")
	f := &fakePickers{}
	k.pickers = f
	c := newFileEditor(k, slotAt[string](k.store, "login.background-image"))
	c.entry.root.Insert("/typed")
	if !c.entry.badge.Visible() {
		t.Fatal("typing did not raise the unsaved badge")
	}
	click(c.widget(), c.browse)
	f.fileFn("/home/me/wall.png")
	if v := k.store.value("login.background-image"); v != "/home/me/wall.png" || c.entry.badge.Visible() {
		t.Errorf("browse wrote %v (badge %v)", v, c.entry.badge.Visible())
	}
	c.refresh()
	if c.entry.root.Text() != "/home/me/wall.png" {
		t.Errorf("entry %q after the pick", c.entry.root.Text())
	}
}

func TestColorValueEditor(t *testing.T) {
	for _, tok := range config.CssTokens() {
		if _, ok := cssTokenMeta[tok]; !ok {
			t.Errorf("token %s has no label", tok)
		}
	}
	k := testKit(t, "")
	path := "modules.clock.icon-color"
	if m, ok := config.Field(path); !ok || m.Type != "ColorValue" {
		t.Fatalf("test premise: %s is %+v", path, m)
	}
	c := mustPartAt[*swatchPicker](fieldControl(k, k.store, field(path)).widget())
	idx := func(id string) int { return slices.Index(c.ids, id) }
	cur, _ := k.store.value(path).(string)
	if c.drop.Selected() != idx(cur) || c.swatch.root.Visible() {
		t.Fatalf("shows row %d (swatch %v) for %q", c.drop.Selected(), c.swatch.root.Visible(), cur)
	}
	c.drop.SetSelected(idx("red"))
	if v := k.store.value(path); v != "red" {
		t.Errorf("token pick wrote %v", v)
	}
	c.drop.SetSelected(idx(colorCustom))
	if v := k.store.value(path); v != "#ffffff" || !c.swatch.root.Visible() {
		t.Errorf("custom wrote %v (swatch %v), want white and the swatch", v, c.swatch.root.Visible())
	}
	_ = k.store.set(path, "#123456")
	c.refresh()
	if c.drop.Selected() != idx(colorCustom) || !c.swatch.root.Visible() {
		t.Error("a hex value does not show as custom")
	}
	c.drop.SetSelected(idx(config.ColorTransparentName))
	c.drop.SetSelected(idx(colorCustom))
	if v := k.store.value(path); v != "#ffffff" {
		t.Errorf("custom after a keyword wrote %v, want white", v)
	}
	before := k.store.value(path)
	c.picked(slices.Index(c.ids, ""))
	if k.store.value(path) != before {
		t.Error("a header row wrote")
	}
}

// listedSwatches opens the color-value dropdown and returns the colors
// of the swatches leading its rows.
func listedSwatches(t *testing.T, c *swatchPicker) []render.Color {
	t.Helper()
	root, host := hosted(c.widget())
	click(root, c.drop)
	if len(host.opened) != 1 {
		t.Fatalf("a click opened %d popovers, want the list", len(host.opened))
	}
	c.drop.Close()
	var out []render.Color
	for _, sw := range treetest.All[*widget.ColorSwatch](host.opened[0]) {
		out = append(out, sw.Color())
	}
	return out
}

// Each token row leads with a swatch of the token's color in the
// palette, transparent with a clear one; a palette change re-tints
// them, and a refresh over the same palette leaves the rows alone.
func TestColorValueRowsLeadWithTheirTokensSwatch(t *testing.T) {
	k := testKit(t, "")
	path := "modules.clock.icon-color"
	c := mustPartAt[*swatchPicker](fieldControl(k, k.store, field(path)).widget())
	p := k.palette()
	want := []render.Color{0}
	for _, tok := range config.CssTokens() {
		col, _ := p.Token(tok)
		want = append(want, col)
	}
	if got := listedSwatches(t, c); !slices.Equal(got, want) {
		t.Fatalf("the rows lead with %d swatches %x, want transparent and every token's color %x", len(got), got, want)
	}
	selected := c.drop.Selected()
	root, _ := hosted(c.widget())
	click(root, c.drop)
	c.refresh()
	if !c.drop.Opened() {
		t.Error("a refresh over the same palette rebuilt the rows, closing the open list")
	}
	c.drop.Close()
	if got := listedSwatches(t, c); !slices.Equal(got, want) || c.drop.Selected() != selected {
		t.Error("a refresh over the same palette changed the rows")
	}
	if err := k.store.set("styling.palette.red", "#123456"); err != nil {
		t.Fatal(err)
	}
	c.refresh()
	red := slices.Index(config.CssTokens(), config.TokenRed) + 1
	if got := listedSwatches(t, c); got[red] != render.RGB(0x12, 0x34, 0x56) {
		t.Errorf("after the palette's red changed, the red row's swatch is %#08x", uint32(got[red]))
	}
	if c.drop.Selected() != selected {
		t.Error("re-tinting the rows moved the selection")
	}
}

func TestIconEditorPicks(t *testing.T) {
	k := testKit(t, "")
	f := &fakePickers{}
	k.pickers = f
	k.iconNames = func() []string { return []string{symbolic.Battery, symbolic.Bell, "tb-cpu-symbolic"} }
	path := "modules.clock.icon-name"
	c := newIconEditor(k, slotAt[string](k.store, path))
	if cur, _ := k.store.value(path).(string); c.btn.TooltipText() != cur || c.icon.Name() != cur {
		t.Fatalf("trigger shows %q/%q, want %q", c.btn.TooltipText(), c.icon.Name(), cur)
	}
	c.btn.ClickAt(widget.Point{})
	p := c.picker
	if p == nil || f.content != widget.Widget(p.root) {
		t.Fatal("no picker opened")
	}
	p.search.Insert("LD-B")
	if len(p.shown.All()) != 2 {
		t.Errorf("filter kept %v, want the two ld-b icons", p.shown.All())
	}
	clickIcon(t, p, symbolic.Bell)
	if v := k.store.value(path); v != symbolic.Bell || f.closed != 1 {
		t.Errorf("pick wrote %v (closed %d)", v, f.closed)
	}
	// Enter picks the typed name; the clear button picks none.
	p.search.SelectAll()
	p.search.Insert("custom-icon")
	p.search.KeyAction(widget.KeyEnter, 0)
	if v := k.store.value(path); v != "custom-icon" {
		t.Errorf("Enter wrote %v", v)
	}
	p.pick("")
	c.refresh()
	if c.btn.TooltipText() != locale.T().Get("settings-icon-none") || c.icon.Name() != symbolic.Image {
		t.Errorf("cleared trigger shows %q/%q", c.btn.TooltipText(), c.icon.Name())
	}
}

func TestActionEditor(t *testing.T) {
	k := testKit(t, "")
	path := "modules.audio.left-click"
	choices := actionChoices(config.ModuleAudio)
	_ = k.store.set(path, "")
	c := newActionEditor(k, slotAt[string](k.store, path), choices)
	if c.pick.pick.Selected() != c.noneIndex() || c.entry.Visible() {
		t.Fatalf("an empty action shows %d (entry %v), want None", c.pick.pick.Selected(), c.entry.Visible())
	}
	pickChoice(c.pick.pick, 1)
	if v := k.store.value(path); v != choices[1].command {
		t.Errorf("preset wrote %v", v)
	}
	// Custom: the entry shows, nothing is written until typed, then
	// every edit writes.
	pickChoice(c.pick.pick, c.customIndex())
	if !c.entry.Visible() || k.store.value(path) != choices[1].command {
		t.Fatalf("custom: entry %v, value %v", c.entry.Visible(), k.store.value(path))
	}
	c.entry.Insert("notify-send hi")
	if v := k.store.value(path); v != "notify-send hi" {
		t.Errorf("typed custom wrote %v", v)
	}
	c.refresh()
	if c.pick.pick.Selected() != c.customIndex() || c.entry.Text() != "notify-send hi" {
		t.Error("a custom command does not refresh as custom")
	}
	// A refresh to a preset leaves custom mode; typing then writes nothing.
	_ = k.store.set(path, choices[0].command)
	c.refresh()
	if c.pick.pick.Selected() != 0 || c.entry.Visible() || c.custom {
		t.Errorf("refresh to a preset shows %d (entry %v)", c.pick.pick.Selected(), c.entry.Visible())
	}
	c.entry.Insert("x")
	if v := k.store.value(path); v != choices[0].command {
		t.Errorf("a hidden entry wrote %v", v)
	}
	// An unknown command opens as custom.
	_ = k.store.set(path, "my-script")
	if d := newActionEditor(k, slotAt[string](k.store, path), choices); d.pick.pick.Selected() != d.customIndex() || d.entry.Text() != "my-script" {
		t.Errorf("an unknown command opens at %d with %q", d.pick.pick.Selected(), d.entry.Text())
	}
	pickChoice(c.pick.pick, c.noneIndex())
	if v := k.store.value(path); v != "" {
		t.Errorf("None wrote %v", v)
	}
}

func TestStringListEditor(t *testing.T) {
	k := testKit(t, "")
	path := "modules.battery.level-icons"
	if err := k.store.set(path, []any{symbolic.BatteryLow, symbolic.BatteryMedium, symbolic.BatteryFull}); err != nil {
		t.Fatal(err)
	}
	c := mustPartAt[*listEditor[string]](fieldControl(k, k.store, field(path, stringList)).widget())
	start, _ := k.store.value(path).([]any)
	if len(c.items) != len(start) || len(start) < 2 {
		t.Fatalf("%d rows for %v", len(c.items), start)
	}
	mustPartAt[*textItem](c.items[0].widget()).root.Insert("x")
	got, _ := k.store.value(path).([]any)
	if got[0] != start[0].(string)+"x" {
		t.Errorf("an edit wrote %v", got)
	}
	c.move(c.items[0], 1)
	got, _ = k.store.value(path).([]any)
	if got[1] != start[0].(string)+"x" || got[0] != start[1] {
		t.Errorf("move down wrote %v", got)
	}
	c.move(c.items[len(c.items)-1], 1) // the last row cannot go down
	c.remove(c.items[0])
	if got, _ = k.store.value(path).([]any); len(got) != len(start)-1 {
		t.Errorf("remove left %v", got)
	}
	n := len(c.items)
	c.appendRow("")
	c.commit()
	if got, _ = k.store.value(path).([]any); len(got) != n+1 || got[n] != "" {
		t.Errorf("add wrote %v", got)
	}
	// An outside change rebuilds; a matching one keeps the rows.
	keep := c.items[0]
	c.refresh()
	if c.items[0] != keep {
		t.Error("an unchanged list rebuilt its rows")
	}
	_ = k.store.set(path, []any{"a"})
	c.refresh()
	if len(c.items) != 1 || c.items[0].itemValue() != "a" {
		t.Errorf("outside change gave %d rows", len(c.items))
	}
}

func TestEnumAndIconListItems(t *testing.T) {
	k := testKit(t, "")
	path := "modules.dashboard.user-session.actions"
	m, ok := config.Field(path)
	if !ok || m.Elem == nil || m.Elem.Kind != config.FieldEnum {
		t.Fatalf("test premise: %s is %+v", path, m)
	}
	c := mustPartAt[*enumSet](fieldControl(k, k.store, field(path, enumList)).widget())
	c.switches[m.Elem.Variants[2]].SetOn(false)
	got, _ := k.store.value(path).([]any)
	if slices.Contains(got, any(m.Elem.Variants[2])) || len(got) != len(m.Elem.Variants)-1 {
		t.Errorf("switching %s off stored %v", m.Elem.Variants[2], got)
	}
	c.switches[m.Elem.Variants[2]].SetOn(true)
	if got, _ := k.store.value(path).([]any); got[2] != m.Elem.Variants[2] || len(got) != len(m.Elem.Variants) {
		t.Errorf("switching %s back on stored %v, want it in its row's place", m.Elem.Variants[2], got)
	}
	f := &fakePickers{}
	k.pickers = f
	k.iconNames = func() []string { return []string{"ld-a-symbolic"} }
	icons := mustPartAt[*listEditor[string]](fieldControl(k, k.store, field("modules.battery.level-icons", iconList)).widget())
	first := mustPartAt[*iconItem](icons.items[0].widget())
	first.btn.ClickAt(widget.Point{})
	clickIcon(t, first.picker, "ld-a-symbolic")
	if got, _ := k.store.value("modules.battery.level-icons").([]any); got[0] != "ld-a-symbolic" {
		t.Errorf("icon row wrote %v", got)
	}
	if first.btn.TooltipText() != "ld-a-symbolic" {
		t.Errorf("icon row shows %q after the pick", first.btn.TooltipText())
	}
}

func TestEnumListRowsMoveAndRemove(t *testing.T) {
	k := testKit(t, "")
	path := "modules.dashboard.user-session.actions"
	c := mustPartAt[*enumSet](fieldControl(k, k.store, field(path, enumList)).widget())
	before, _ := k.store.value(path).([]any)
	if len(before) < 2 {
		t.Fatalf("test premise: %s holds %v", path, before)
	}
	first := c.order[0]
	c.move(first, 1)
	moved, _ := k.store.value(path).([]any)
	if moved[0] != before[1] || moved[1] != before[0] {
		t.Errorf("moving the first row down stored %v from %v", moved, before)
	}
	c.move(c.order[0], -1)
	if got, _ := k.store.value(path).([]any); !slices.Equal(got, moved) {
		t.Errorf("moving the first row up stored %v, want it unchanged", got)
	}
	c.switches[first].SetOn(false)
	if got, _ := k.store.value(path).([]any); slices.Contains(got, any(first)) || len(got) != len(before)-1 {
		t.Errorf("switching %s off stored %v", first, got)
	}
}

func TestThresholdCards(t *testing.T) {
	k := testKit(t, "")
	path := "thresholds.battery"
	_ = k.store.set(path, []any{})
	c := mustPartAt[*thresholdEditor](fieldControl(k, k.store, field(path, thresholdList)).widget()).cards
	if len(c.cards) != 0 {
		t.Fatalf("%d cards for an empty list", len(c.cards))
	}
	// Add a card, bound it below 20 and color its icon.
	c.local = append(c.local, c.spec.blank())
	c.commit()
	c.rebuild()
	layOutCards(c)
	if len(c.cards) != 1 || c.cards[0].title.Text() != locale.T().Get("settings-threshold-card-any") {
		t.Fatalf("new card titled %q", c.cards[0].title.Text())
	}
	below := mustPartAt[*optionalNumber](c.cards[0].controls[1].widget())
	below.root.SetValue(20)
	below.root.KeyAction(widget.KeyUp, 0)
	items, _ := k.store.value(path).([]any)
	if m, _ := items[0].(map[string]any); m["below"] != float64(21) {
		t.Fatalf("below wrote %#v", items[0])
	}
	if got := c.cards[0].title.Text(); got != "≤ 21" {
		t.Errorf("title %q, want ≤ 21", got)
	}
	icon := mustPartAt[*swatchPicker](c.cards[0].controls[2].widget())
	if icon.drop.Selected() != slices.Index(icon.ids, config.ColorAutoName) {
		t.Error("an unset color does not show as auto")
	}
	icon.drop.SetSelected(slices.Index(icon.ids, "red"))
	items, _ = k.store.value(path).([]any)
	if m, _ := items[0].(map[string]any); m["icon-color"] != "red" || m["below"] != float64(21) {
		t.Errorf("icon color wrote %#v", items[0])
	}
	emptySpin(below.root.SpinButton)
	items, _ = k.store.value(path).([]any)
	if m, _ := items[0].(map[string]any); m["below"] != nil {
		t.Errorf("the override switch kept below: %#v", m)
	}
	// An outside change of a field refreshes in place; of the count, rebuilds.
	keep := c.cards[0]
	_ = k.store.set(path, []any{map[string]any{"above": 80.0}})
	c.refresh()
	if c.cards[0] != keep || c.cards[0].title.Text() != "≥ 80" {
		t.Errorf("in-place refresh: title %q", c.cards[0].title.Text())
	}
	_ = k.store.set(path, []any{map[string]any{}, map[string]any{}})
	c.refresh()
	if len(c.cards) != 2 {
		t.Errorf("%d cards after an outside add", len(c.cards))
	}
}

func TestALauncherStyleIsANameOverItsCSS(t *testing.T) {
	k := testKit(t, "")
	path := "launcher.styles"
	_ = k.store.set(path, map[string]any{"wide": ".launcher-surface { min-width: 60em; }", "compact": ".launcher-row { padding: 0; }"})
	c := mustPartAt[*listEditor[pair]](fieldControl(k, k.store, field(path, launcherStylesRow)).widget())
	if len(c.items) != 2 || c.items[0].itemValue() != [2]string{"compact", ".launcher-row { padding: 0; }"} {
		t.Fatalf("rows %v, want the styles sorted by name", c.values())
	}
	area, ok := partAt[*liveTextArea](mustPartAt[*mapItem](c.items[0].widget()).editor)
	if !ok || area.root.Text() != ".launcher-row { padding: 0; }" || !area.root.HasClass(css.Monospace) {
		t.Fatalf("the CSS is edited in %T", mustPartAt[*mapItem](c.items[0].widget()).editor)
	}
	c.appendRow(c.spec.blank(c.values()))
	row := mustPartAt[*mapItem](c.items[2].widget())
	row.key.Insert("dense")
	c.refresh()
	if len(c.items) != 3 || c.items[2].widget() != row.widget() {
		t.Fatal("typing a new name rebuilt the rows")
	}
	look := ".launcher-row {\n  padding: 0 2px;\n}\n"
	mustPartAt[*liveTextArea](row.editor).root.SetText(look)
	got, _ := k.store.value(path).(map[string]any)
	if got["dense"] != look || len(got) != 3 {
		t.Errorf("wrote %v, want the CSS kept line for line", got)
	}
	c.appendRow(c.spec.blank(c.values()))
	mustPartAt[*liveTextArea](mustPartAt[*mapItem](c.items[3].widget()).editor).root.SetText(".orphan {}")
	if got, _ := k.store.value(path).(map[string]any); len(got) != 3 {
		t.Errorf("a style without a name was written: %v", got)
	}
	_ = k.store.set(path, map[string]any{"z": "a {}"})
	c.refresh()
	if len(c.items) != 1 || c.items[0].itemValue() != [2]string{"z", "a {}"} {
		t.Errorf("outside change gave %v", c.values())
	}
}

func TestOptionalSize(t *testing.T) {
	k := testKit(t, "")
	path := "dropdowns.audio.width"
	c := mustPartAt[*sizeEditor](fieldControl(k, k.store, dropdownSizeRows("dropdowns.audio")[0]).widget())
	if !c.spin.Empty() || k.store.value(path) != nil {
		t.Fatal("an unset width does not read as inherited")
	}
	pickChoice(c.mode, sizePx)
	if k.store.value(path) != nil || !c.spin.Empty() {
		t.Fatal("switching the mode of an inherited width wrote one")
	}
	pickChoice(c.mode, sizeScale)
	c.spin.KeyAction(widget.KeyUp, 0)
	if v, ok := k.store.value(path).(float64); !ok || math.Abs(v-1.05) > 1e-6 {
		t.Errorf("a step from inherited wrote %#v, want one step past a scale of 1", v)
	}
	pickChoice(c.mode, sizePx)
	if v := k.store.value(path); v != "17px" {
		t.Errorf("px mode wrote %#v, want 17px (1.05 at the 1rem base)", v)
	}
	emptySpin(c.spin)
	if k.store.value(path) != nil {
		t.Error("emptying kept the width")
	}
	_ = k.store.set(path, "300px")
	c.refresh()
	if c.spin.Empty() || c.mode.Selected() != sizePx || c.spin.Value() != 300 {
		t.Errorf("refresh from 300px: empty %v mode %d value %v", c.spin.Empty(), c.mode.Selected(), c.spin.Value())
	}
}

func TestADropdownHeightIsWholePixels(t *testing.T) {
	k := testKit(t, "")
	path := "dropdowns.audio.height"
	c := mustPartAt[*optionalNumber](mustPartAt[*unitNumber](fieldControl(k, k.store, dropdownSizeRows("dropdowns.audio")[1]).widget()).number.widget())
	if !c.root.Empty() || k.store.value(path) != nil {
		t.Fatal("an unset height does not read as inherited")
	}
	c.root.KeyAction(widget.KeyUp, 0)
	if v := k.store.value(path); v != "401px" {
		t.Fatalf("a step from inherited wrote %#v, not a pixel length", v)
	}
	_ = k.store.set(path, "250px")
	c.refresh()
	if c.root.Empty() || c.root.Value() != 250 {
		t.Fatalf("refresh from 250px: empty %v value %v", c.root.Empty(), c.root.Value())
	}
	emptySpin(c.root.SpinButton)
	if k.store.value(path) != nil {
		t.Fatal("emptying kept the height")
	}
}

func TestToastPresetCards(t *testing.T) {
	k := testKit(t, "")
	path := "osd.presets"
	c := cardListFor(t, k, k.store, field(path, toastPresetList))
	c.local = append(c.local, c.spec.blank())
	c.commit()
	c.rebuild()
	layOutCards(c)
	if got, _ := k.store.value(path).([]any); len(got) != 0 || len(c.cards) != 1 {
		t.Fatalf("an id-less preset was stored (%v) or lost (%d cards)", got, len(c.cards))
	}
	id := mustPartAt[*liveText](c.cards[0].identity.widget())
	id.root.Insert("vol")
	got, _ := k.store.value(path).([]any)
	if len(got) != 1 || got[0].(map[string]any)["id"] != "vol" {
		t.Fatalf("typing the id stored %v", got)
	}
	if _, has := got[0].(map[string]any)["label"]; has {
		t.Error("an empty label was stored")
	}
	label := mustPartAt[*liveText](c.cards[0].controls[0].widget())
	label.root.Insert("Volume")
	got, _ = k.store.value(path).([]any)
	if got[0].(map[string]any)["label"] != "Volume" {
		t.Errorf("label stored %v", got)
	}
	// A refresh with the preset stored keeps the cards in place.
	keep := c.cards[0]
	c.refresh()
	if c.cards[0] != keep {
		t.Error("a refresh rebuilt the cards")
	}
	// A second preset with the same id is flagged, and both stored.
	c.local = append(c.local, map[string]any{"id": "vol"})
	c.commit()
	c.rebuild()
	layOutCards(c)
	if !mustPartAt[*liveText](c.cards[0].identity.widget()).root.HasClass("error") || !mustPartAt[*liveText](c.cards[1].identity.widget()).root.HasClass("error") {
		t.Error("duplicate ids are not flagged")
	}
	mustPartAt[*liveText](c.cards[1].identity.widget()).root.Insert("2")
	if mustPartAt[*liveText](c.cards[0].identity.widget()).root.HasClass("error") {
		t.Error("a fixed duplicate stays flagged")
	}
}

func TestThemePresetsAreCardsInTheirOwnColorsAndOneAppliesItsPalette(t *testing.T) {
	k := testKit(t, "")
	themes := config.BuiltinThemes()
	if len(themes) < 2 {
		t.Fatal("test premise: built-in themes")
	}
	row := newFieldRow(k, k.store, themePreset())
	c := mustPartAt[*choiceCards](row.ctl.widget())
	if len(c.cards) != len(themes) {
		t.Fatalf("%d theme cards, want the %d built-ins", len(c.cards), len(themes))
	}
	if c.current != "" {
		t.Errorf("no base theme marks %q chosen", c.current)
	}
	for _, card := range c.cards {
		if card.pic.draw == nil {
			t.Fatalf("the %s card draws no desktop", card.value)
		}
	}
	pick := themes[1]
	if c.cards[1].label != config.ThemeTitle(pick.Name) {
		t.Errorf("the card reads %q, want %q", c.cards[1].label, config.ThemeTitle(pick.Name))
	}
	c.cards[1].KeyAction(widget.KeyEnter, 0)
	if v := k.store.value("styling.palette_base_theme"); v != pick.Name {
		t.Errorf("base theme %v, want %s", v, pick.Name)
	}
	if v := k.store.value("styling.palette.primary"); !strings.EqualFold(v.(string), pick.Palette.Primary) {
		t.Errorf("primary %v, want %s", v, pick.Palette.Primary)
	}
	if c.current != pick.Name {
		t.Errorf("the chosen card is %q, want %s", c.current, pick.Name)
	}
	row.refresh()
	if row.badge.Visible() || row.reset.button.Enabled() {
		t.Error("the action row shows its source")
	}
	if err := c.slot.set("no-such-theme"); err == nil {
		t.Error("an unknown theme was applied")
	}
}

func TestAThemeWithABrokenColorIsLeftOutOfThePresets(t *testing.T) {
	k := testKit(t, "")
	k.themes = func(string) []config.ThemeEntry {
		good := config.BuiltinThemes()[0]
		bad := good
		bad.Name, bad.Palette.Primary = "broken", "teal"
		return []config.ThemeEntry{good, bad}
	}
	logged := logtest.Capture(t)
	c := themeCards(k)
	if len(c.cards) != 1 || !strings.Contains(logged.String(), "broken") {
		t.Fatalf("%d cards, logged %q; want the broken theme left out and named", len(c.cards), logged.String())
	}
}

func TestACardLabelTooLongEndsInAnEllipsis(t *testing.T) {
	k := testKit(t, "")
	px := k.textPx()
	if got := fitLabel(k.face, "Nord", 200, px); got != "Nord" {
		t.Errorf("a label that fits became %q", got)
	}
	long := "Monokai Pro Ristretto Extra Long"
	got := fitLabel(k.face, long, 60, px)
	if !strings.HasSuffix(got, "…") || len(got) >= len(long) || k.face.Shape(got, px).Advance() > 60 {
		t.Errorf("a long label became %q", got)
	}
}

func TestEntriesKeepTheirGtkWidth(t *testing.T) {
	k := testKit(t, "")
	con := widget.Size{W: 2000, H: 100}
	file := newFileEditor(k, slotAt[string](k.store, "login.background-image"))
	live := newLiveText(k, slotAt[string](k.store, "wallpaper.wallpaper"), "")
	if empty := widget.SizeWithin(live.widget(), con).W; empty < widget.GTKTextWidth() {
		t.Errorf("an empty live entry measures %d, want GTK's %d text width", empty, widget.GTKTextWidth())
	}
	for name, e := range map[string]*widget.Entry{"file": file.entry.root.Entry, "live": live.root.Entry} {
		empty := widget.SizeWithin(e, con).W
		e.SetText(strings.Repeat("/long/path", 40))
		if got := widget.SizeWithin(e, con).W; got != empty {
			t.Errorf("%s: a long text resized the entry from %d to %d", name, empty, got)
		}
	}
}

func TestListAddWritesOnlyAChange(t *testing.T) {
	k := testKit(t, "")
	m := mustPartAt[*listEditor[pair]](fieldControl(k, k.store, field("launcher.styles", launcherStylesRow)).widget())
	if m.rows.HasClass("string-list") || !m.rows.HasClass("string-map") {
		t.Error("the map's rows lack string_map's class")
	}
	m.end.add.ClickAt(widget.Point{})
	if len(m.items) != 1 || k.store.svc.Source("launcher.styles") != config.SourceDefault {
		t.Errorf("a blank pair wrote the map (%d rows, source %v)", len(m.items), k.store.svc.Source("launcher.styles"))
	}
	l := mustPartAt[*listEditor[string]](fieldControl(k, k.store, field("modules.notifications.blocklist", stringList)).widget())
	if !l.rows.HasClass("string-list") {
		t.Error("a list lost string-list")
	}
	l.end.add.ClickAt(widget.Point{})
	if got, _ := k.store.value("modules.notifications.blocklist").([]any); len(got) != 1 {
		t.Errorf("a blank list item stored %v, want it written", got)
	}
}

func TestWorkspaceStyleMapNumericKeys(t *testing.T) {
	k := testKit(t, "")
	f := &fakePickers{}
	k.pickers = f
	path := "modules.workspaces.workspace-map"
	_ = k.store.set(path, map[string]any{
		"10": map[string]any{"label": "ten"},
		"2":  map[string]any{"icon": symbolic.Globe, "color": "#4a90d9"},
		"-1": map[string]any{},
	})
	c := mustPartAt[*listEditor[workspaceStyle]](fieldControl(k, k.store, field(path, workspaceStyleMap)).widget())
	var keys []string
	for _, it := range c.items {
		keys = append(keys, it.itemValue().key)
	}
	if !slices.Equal(keys, []string{"-1", "2", "10"}) {
		t.Fatalf("rows %v, want numeric order", keys)
	}
	two := mustPartAt[*workspaceStyleItem](c.items[1].widget())
	if two.icon.btn.TooltipText() != symbolic.Globe || two.label.Text() != "" {
		t.Errorf("row 2 shows icon %q label %q", two.icon.btn.TooltipText(), two.label.Text())
	}
	// Retyping a key trims it.
	two.key.SelectAll()
	two.key.Insert(" 3 ")
	got, _ := k.store.value(path).(map[string]any)
	if _, ok := got["3"]; !ok || len(got) != 3 {
		t.Fatalf("retyped key stored %v", got)
	}
	if s := got["3"].(map[string]any); s["icon"] != symbolic.Globe || s["color"] != "#4a90d9" {
		t.Errorf("the style moved with its key: %v", s)
	}
	mustPartAt[*workspaceStyleItem](c.items[0].widget()).key.Insert("x")
	got, _ = k.store.value(path).(map[string]any)
	if _, ok := got["-1x"]; !ok || len(got) != 3 {
		t.Errorf("a workspace name was not stored as typed: %v", got)
	}
	// The label writes only when set; the color through its picker.
	ten := mustPartAt[*workspaceStyleItem](c.items[2].widget())
	ten.label.SelectAll()
	ten.label.Backspace()
	got, _ = k.store.value(path).(map[string]any)
	if _, has := got["10"].(map[string]any)["label"]; has {
		t.Errorf("an empty label was stored: %v", got["10"])
	}
	mustPartAt[*swatchPicker](ten.color.widget()).slot.set("#112233")
	got, _ = k.store.value(path).(map[string]any)
	if got["10"].(map[string]any)["color"] != "#112233" {
		t.Errorf("color stored %v", got["10"])
	}
}

func TestWorkspaceStyleMapNamedKeys(t *testing.T) {
	k := testKit(t, "")
	path := "modules.workspaces.workspace-map"
	_ = k.store.set(path, map[string]any{"web": map[string]any{}, "chat": map[string]any{"label": "c"}, "3": map[string]any{}, "12": map[string]any{}})
	c := mustPartAt[*listEditor[workspaceStyle]](fieldControl(k, k.store, field(path, workspaceStyleMap)).widget())
	var keys []string
	for _, it := range c.items {
		keys = append(keys, it.itemValue().key)
	}
	if !slices.Equal(keys, []string{"3", "12", "chat", "web"}) {
		t.Fatalf("rows %v, want numbers in numeric order, then names", keys)
	}
	_ = k.store.set(path, map[string]any{"web": map[string]any{}, "chat": map[string]any{"label": "c"}})
	c = mustPartAt[*listEditor[workspaceStyle]](fieldControl(k, k.store, field(path, workspaceStyleMap)).widget())
	if c.items[0].itemValue().key != "chat" {
		t.Errorf("first row %v, want names sorted", c.items[0].itemValue())
	}
	mustPartAt[*workspaceStyleItem](c.items[0].widget()).key.SelectAll()
	mustPartAt[*workspaceStyleItem](c.items[0].widget()).key.Backspace()
	got, _ := k.store.value(path).(map[string]any)
	if _, ok := got[""]; ok || len(got) != 1 {
		t.Errorf("an empty name was stored: %v", got)
	}
	// Named keys keep text that is no number.
	mustPartAt[*workspaceStyleItem](c.items[1].widget()).key.Insert("2")
	got, _ = k.store.value(path).(map[string]any)
	if _, ok := got["web2"]; !ok {
		t.Errorf("named key not stored as typed: %v", got)
	}
}

func TestWorkspaceChoicesAreFocusActions(t *testing.T) {
	want := []config.WorkspaceClickKind{config.WorkspaceClickFocusThis, config.WorkspaceClickFocusNext, config.WorkspaceClickFocusPrevious, config.WorkspaceClickFocusLast}
	got := workspaceChoices()
	if len(got) != len(want) {
		t.Fatalf("%d choices", len(got))
	}
	for i, ch := range got {
		if a := config.ParseWorkspaceClickAction(ch.command); a.Kind != want[i] {
			t.Errorf("choice %q = %q parses as %v", ch.key, ch.command, a.Kind)
		}
	}
	if actionChoices("hyprland-workspaces") != nil {
		t.Error("the shell choices list the workspace modules")
	}
}

func TestActionCustomEntryCollapsesWhileHidden(t *testing.T) {
	k := testKit(t, "")
	c := newActionEditor(k, slotAt[string](k.store, "modules.battery.left-click"), actionChoices(config.ModuleBattery))
	con := widget.Size{W: 400, H: 400}
	hidden := widget.SizeWithin(c.widget(), con).H
	pickChoice(c.pick.pick, c.customIndex())
	c.root.InvalidateLayout()
	shown := widget.SizeWithin(c.widget(), con).H
	if shown <= hidden || hidden > widget.SizeWithin(c.pick.pick, con).H+8 {
		t.Errorf("heights hidden %d shown %d: the hidden entry should take no space", hidden, shown)
	}
}

func TestModulePagesFollowTheModuleOrder(t *testing.T) {
	var ids []string
	for _, p := range modulePages(&config.Config{}, bothParts) {
		ids = append(ids, p.id)
	}
	want := []string{
		agentSessionsID, "audio", "background-apps", "battery", "bitwarden", "bluetooth", "brightness", "cava", "clock", "control-center", "cpu", "custom", "dashboard", focusSessionID,
		"nightlight", "idle-inhibit", "keybind-mode", "keyboard-input", "mail", "media", "microphone", "minimized-windows",
		"netstat", "network", notificationBellID, "power", "power-profiles", "ram", "recorder", "screenshot",
		"separator", "storage", "systray", "todos", "treeman", "weather", "window-title", "workspaces", "world-clock",
	}
	if !slices.Equal(ids, want) {
		t.Errorf("module pages\n%v\nwant (modules::factories, unported pages aside)\n%v", ids, want)
	}
}

func TestDeviceSelect(t *testing.T) {
	k := testKit(t, "modules:\n  recorder:\n    webcam-device: /dev/video9\n")
	k.cameraChoices = func() ([]devicechoice.DeviceChoice, error) {
		return []devicechoice.DeviceChoice{{ID: "", Label: "Automatic"}, {ID: "/dev/video0", Label: "Integrated"}}, nil
	}
	selection := func(c *choiceControl) string { return c.pick.Items()[c.pick.Selected()] }
	kept := func(v string) string { return locale.T().Get("settings-choice-kept", i18n.Str("value", v)) }
	cam := mustPartAt[*choiceControl](fieldControl(k, k.store, field("modules.recorder.webcam-device", webcamDevice)).widget())
	// The saved camera is gone: it stays listed, kept, selected and marked.
	if selection(cam) != kept("/dev/video9") || len(cam.pick.Items()) != 3 || !cam.unknown.Visible() || cam.pick.drop == nil {
		t.Errorf("selection %q of %q, want the saved node kept in a dropdown", selection(cam), cam.pick.Items())
	}
	pickChoice(cam.pick, 2)
	if v := k.store.value("modules.recorder.webcam-device"); v != "/dev/video0" {
		t.Errorf("picking stored %v", v)
	}
	k.store.dropOverride("modules.recorder.webcam-device") // back to the config's /dev/video9
	cam.refresh()
	if cam.pick.Selected() != 0 || k.store.svc.Source("modules.recorder.webcam-device") == config.SourceRuntime {
		t.Errorf("refresh selected %d, source %v: it must not write", cam.pick.Selected(), k.store.svc.Source("modules.recorder.webcam-device"))
	}

	// The microphones arrive after the editor is built; the saved one
	// is selected when they do, and the arrival writes nothing.
	var deliver, onLoop func()
	k.background = func(fn func()) { deliver = fn }
	k.invoke = func(fn func()) { onLoop = fn }
	_ = k.store.set("modules.recorder.microphone-device", "usb")
	k.microphoneChoices = func() []devicechoice.DeviceChoice {
		return devicechoice.MicrophoneChoices([]devicechoice.Source{{Name: "mic", Description: "Microphone"}, {Name: "usb", Description: "USB"}})
	}
	mic := mustPartAt[*choiceControl](mustPartAt[*levelledDevice](fieldControl(k, k.store, field("modules.recorder.microphone-device", microphoneDevice)).widget()).pick.widget())
	if selection(mic) != kept("usb") || deliver == nil {
		t.Fatalf("before the query: %q (query pending %v), want the saved id kept", selection(mic), deliver != nil)
	}
	deliver()
	if selection(mic) != kept("usb") || onLoop == nil {
		t.Fatal("the result was applied off the loop")
	}
	onLoop()
	if selection(mic) != "USB" || len(mic.pick.Items()) != 3 || mic.unknown.Visible() {
		t.Errorf("after the query: %q of %q", selection(mic), mic.pick.Items())
	}
	if k.store.value("modules.recorder.microphone-device") != "usb" {
		t.Error("the arrival rewrote the device")
	}
}

func TestTrayOverrideCards(t *testing.T) {
	k := testKit(t, "")
	path := "modules.systray.overrides"
	_ = k.store.set(path, []any{map[string]any{"name": "discord", "color": "#ff0000"}})
	c := cardListFor(t, k, k.store, field(path, trayOverrideList))
	if mustPartAt[*liveText](c.cards[0].identity.widget()).root.Text() != "discord" {
		t.Fatalf("the card is headed %q", mustPartAt[*liveText](c.cards[0].identity.widget()).root.Text())
	}
	icon, ok := partAt[*iconEditor](c.cards[0].controls[0].widget())
	if !ok {
		t.Fatalf("the override's icon is a %T, not the icon picker", c.cards[0].controls[0])
	}
	_ = icon.slot.set("ld-chat-symbolic")
	got, _ := k.store.value(path).([]any)
	if m := got[0].(map[string]any); m["icon"] != "ld-chat-symbolic" || m["color"] != "#ff0000" {
		t.Errorf("stored %v", m)
	}
	_ = icon.slot.set("")
	got, _ = k.store.value(path).([]any)
	if _, has := got[0].(map[string]any)["icon"]; has {
		t.Errorf("an empty icon was stored: %v", got[0])
	}
	c.local = append(c.local, c.spec.blank())
	c.commit()
	c.rebuild()
	layOutCards(c)
	if got, _ := k.store.value(path).([]any); len(got) != 1 {
		t.Errorf("a nameless override was stored: %v", got)
	}
	mustPartAt[*liveText](c.cards[1].identity.widget()).root.Insert("slack")
	if got, _ := k.store.value(path).([]any); len(got) != 2 || got[1].(map[string]any)["name"] != "slack" {
		t.Errorf("named override stored %v", got)
	}
}

func TestYAMLEditor(t *testing.T) {
	k := testKit(t, "modules:\n  custom:\n    - id: cpu\n      command: echo 1\n")
	c := newYAMLEditor(k, slotAt[any](k.store, "modules.custom"), "custom")
	if !strings.HasPrefix(c.area.Text(), "custom:\n  - ") || !strings.Contains(c.area.Text(), "id: cpu") {
		t.Fatalf("document %q, want the module under custom", c.area.Text())
	}
	if !c.scroll.HasClass("yaml-editor") || !c.area.LineNumbers() || !c.area.AutoIndent() || c.area.Indent() != 2 {
		t.Error("the code view lacks its classes, line numbers or indent")
	}
	if c.badge.Visible() {
		t.Error("an untouched document shows the unsaved badge")
	}
	// Typing raises the badge; an unrelated refresh keeps the text.
	c.area.SetCursor(0, 0)
	c.area.Insert("# note\n")
	if !c.badge.Visible() {
		t.Error("typing did not raise the badge")
	}
	_ = k.store.set("bar.location", "bottom")
	c.refresh()
	if !strings.HasPrefix(c.area.Text(), "# note") || !c.badge.Visible() {
		t.Error("a refresh for another field dropped the edit")
	}
	// A broken document marks the view and writes nothing.
	c.area.SetText("custom: [unclosed\n")
	c.apply()
	if !c.scroll.HasClass("error") || len(k.store.svc.Config().Custom) != 1 {
		t.Errorf("a broken document: error %v, modules %d", c.scroll.HasClass("error"), len(k.store.svc.Config().Custom))
	}
	// A value the config refuses marks it too.
	c.area.SetText("custom: nope\n")
	c.apply()
	if !c.scroll.HasClass("error") {
		t.Error("a refused value left no error")
	}
	// A good document writes and clears the marks.
	c.area.SetText("custom:\n  - id: a\n    command: \"true\"\n  - id: b\n    command: \"false\"\n")
	c.apply()
	if c.scroll.HasClass("error") || c.badge.Visible() {
		t.Error("a good apply kept the error or the badge")
	}
	if mods := k.store.svc.Config().Custom; len(mods) != 2 || mods[1].Id != "b" {
		t.Errorf("modules %+v", mods)
	}
	// An outside change shows the new value.
	_ = k.store.set("modules.custom", []any{map[string]any{"id": "z", "command": "x"}})
	c.refresh()
	if !strings.Contains(c.area.Text(), "id: z") || c.badge.Visible() {
		t.Errorf("outside change: %q (badge %v)", c.area.Text(), c.badge.Visible())
	}
}

func TestPaletteScheme(t *testing.T) {
	p := config.DefaultsStyling().Palette
	s := paletteScheme(p)
	r, g, b, a := p.Blue.RGBA()
	if kw := s["def:keyword"]; kw.Color != render.RGBA(r, g, b, a) || !kw.Bold {
		t.Errorf("keyword %+v, want bold blue", kw)
	}
	if c := s["def:comment"]; !c.Italic {
		t.Error("comments are not italic")
	}
	// The highlighters' number styles reach def:number.
	if _, ok := s.Style("def:decimal"); !ok {
		t.Error("def:decimal finds no style")
	}
}

const layoutYAML = `bar:
  layout:
    - monitor: "*"
      show: true
      left: [clock, {name: sys, modules: [cpu, ram]}]
      center: []
      right: [battery, audio]
modules:
  custom:
    - id: gpu
      command: "true"
`

func newTestLayout(t *testing.T) (*kit, *layoutEditor) {
	t.Helper()
	k := testKit(t, layoutYAML)
	k.pickers = &fakePickers{}
	return k, mustPartAt[*layoutEditor](fieldControl(k, k.store, field("bar.layout", layoutRow)).widget())
}

func storedLayouts(k *kit) []config.BarLayout { return k.store.svc.Config().Bar.Layout }

func TestALayoutForADisplayNotConnectedSaysSoAndKeepsIt(t *testing.T) {
	k := testKit(t, "bar:\n  layout:\n    - {monitor: DP-9, extends: HDMI-7, show: true}\n")
	c := mustPartAt[*layoutEditor](fieldControl(k, k.store, field("bar.layout", layoutRow)).widget())
	monitor, extends := c.header.Children()[1].(*choicePick), c.header.Children()[3].(*choicePick)
	tr := locale.T()
	if got, want := monitor.Items()[monitor.Selected()], tr.Get("settings-layout-monitor-away", i18n.Str("name", "DP-9")); got != want {
		t.Errorf("the display reads %q, want %q", got, want)
	}
	if got, want := extends.Items()[extends.Selected()], tr.Get("settings-layout-extends-missing", i18n.Str("name", "HDMI-7")); got != want {
		t.Errorf("start from reads %q, want %q", got, want)
	}
	if l := storedLayouts(k)[0]; l.Monitor != "DP-9" || l.Extends == nil || *l.Extends != "HDMI-7" {
		t.Errorf("showing the layout changed it: %+v", l)
	}
}

func TestLayoutEditorTabs(t *testing.T) {
	k, c := newTestLayout(t)
	if len(c.layouts) != 1 || c.tabs.Len() != 1 {
		t.Fatalf("%d layouts, %d tabs", len(c.layouts), c.tabs.Len())
	}
	header := func(i int) *reflow {
		c.tabs.SetActive(i)
		return c.header
	}
	monitor := header(0).Children()[1].(*choicePick)
	if got := monitor.Items(); !slices.Equal(got, []string{locale.T().Get("settings-monitors-all"), "DP-1", "HDMI-A-1"}) {
		t.Fatalf("the display choices are %v", got)
	}
	monitor.OnSelect(1)
	if l := storedLayouts(k)[0]; l.Monitor != "DP-1" {
		t.Errorf("choosing DP-1 stored %+v", l)
	}
	if got := treetest.Labels(c.tabs); !slices.Equal(got, []string{"DP-1"}) {
		t.Errorf("the tabs read %q after choosing DP-1", got)
	}
	header(0).Children()[5].(*widget.Switch).SetOn(false)
	if storedLayouts(k)[0].Show {
		t.Error("the show switch did not write")
	}
	if l, ok := c.body.Children()[0].(*widget.Label); !ok || !l.HasClass("layout-hidden-label") || len(c.body.Children()) != 1 {
		t.Error("a hidden layout shows its zones")
	}
	c.refresh()
	if want := locale.T().Get("settings-bar-preview-none"); !slices.Contains(treetest.Labels(c.preview.widget()), want) {
		t.Errorf("a hidden layout's preview reads %q, want %q", treetest.Labels(c.preview.widget()), want)
	}
	addButton := c.root.Children()[0].(*widget.Box).Children()[1].(*widget.Button)
	addButton.ClickAt(widget.Point{})
	if got := storedLayouts(k); len(got) != 2 || !got[1].Show || got[1].Monitor != "HDMI-A-1" {
		t.Fatalf("after add: %+v, want HDMI-A-1, the display no layout is for", got)
	}
	if c.tabs.Len() != 2 || c.tabs.Active() != 1 || c.shownMonitor() != "HDMI-A-1" {
		t.Fatalf("after add: %d tabs, tab %d active, showing %q", c.tabs.Len(), c.tabs.Active(), c.shownMonitor())
	}
	c.refresh()
	if len(treetest.All[*widget.Bar](c.preview.widget())) != 1 {
		t.Error("the new display's shown layout previews no bar")
	}
	extends := header(1).Children()[3].(*choicePick)
	if got := extends.Items(); !slices.Equal(got, []string{locale.T().Get("settings-layout-extends-none"), "DP-1"}) {
		t.Fatalf("the second layout can start from %v", got)
	}
	extends.OnSelect(1)
	if l := storedLayouts(k)[1]; l.Extends == nil || *l.Extends != "DP-1" {
		t.Errorf("starting from DP-1 stored %+v", l)
	}
	header(1).Children()[3].(*choicePick).OnSelect(0)
	if storedLayouts(k)[1].Extends != nil {
		t.Error("starting from nothing left extends set")
	}
	header(0)
	if c.shownMonitor() != "DP-1" {
		t.Errorf("the first tab shows %q", c.shownMonitor())
	}
	header(1).Children()[6].(*widget.Button).ClickAt(widget.Point{})
	if len(storedLayouts(k)) != 1 || c.tabs.Len() != 1 || c.shownMonitor() != "DP-1" {
		t.Errorf("remove left %d layouts, %d tabs, showing %q", len(storedLayouts(k)), c.tabs.Len(), c.shownMonitor())
	}
}

func TestTheModulePickerDescribesEveryModule(t *testing.T) {
	k, _ := newTestLayout(t)
	for _, m := range append(slices.Clone(config.BuiltinModules), config.BarModule("custom-gpu")) {
		d := moduleDescription(m)
		if d == "" {
			t.Errorf("%s has no description", m)
			continue
		}
		if labels := treetest.Labels(moduleFace(k, m)); !slices.Contains(labels, d) {
			t.Errorf("the picker row of %s reads %q, without %q", m, labels, d)
		}
	}
	if d := description("settings-layout-zone-left"); d != "" {
		t.Errorf("a message without a description reads %q", d)
	}
}

// zoneChips is card i's zone z, laid out in a hosted root at a width
// that keeps each zone's chips on one line.
func zoneChips(t *testing.T, root widget.Widget, c *layoutEditor, i, z int) *widget.ChipBox {
	t.Helper()
	widget.SizeWithin(root, widget.Size{W: 1200, H: 800})
	root.Arrange(render.Rect{W: 1200, H: 800})
	if c.at != i {
		c.tabs.SetActive(i)
	}
	boxes := treetest.WithClass(c.body, "layout-zone-items")
	if len(boxes) != zoneCount {
		t.Fatalf("card %d holds %d zones' chip boxes, want one per zone", i, len(boxes))
	}
	return boxes[z].(*widget.ChipBox)
}

// texts are the chips' texts.
func texts(b *widget.ChipBox) []string {
	var out []string
	for _, ch := range b.Chips() {
		out = append(out, ch.Text())
	}
	return out
}

// dragChip drags chip onto box at p as a drag and drop would: the
// chip's payload, the box's enter and drop, then the drag's end.
func dragChip(t *testing.T, chip *widget.Chip, box *widget.ChipBox, p widget.Point) {
	t.Helper()
	content := chip.DragContent()
	if content == nil {
		t.Fatalf("chip %q offers no drag", chip.Text())
	}
	var buf strings.Builder
	if err := content.Write(content.Mimes[0], &buf); err != nil {
		t.Fatal(err)
	}
	if box.DragEnter(content.Mimes, p) == "" {
		t.Fatalf("the zone refused chip %q", chip.Text())
	}
	box.Drop(content.Mimes[0], []byte(buf.String()), p)
	content.OnDone(transfer.ActionMove)
}

// leftHalf is a point on the left half of w, where a drop lands
// before it.
func leftHalf(w widget.Boundser) widget.Point {
	b := w.Bounds()
	return widget.Point{X: b.X + 1, Y: b.Y + b.H/2}
}

// Modules come from the picker, a group renames from its entry, and
// each chip's dismiss button, clicked, takes its item out.
func TestLayoutEditorModulesAndGroups(t *testing.T) {
	k, c := newTestLayout(t)
	root, _ := hosted(c.widget())
	if names := c.moduleNames(); !slices.Contains(names, "clock") || names[len(names)-1] != "custom-gpu" {
		t.Errorf("picker modules end %v", names[len(names)-3:])
	}
	p := c.pickModule(nil, func(m config.BarModule) {
		items := c.zone(0, zoneCenter)
		*items = append(*items, config.BarItem{Module: m})
		c.commit()
	})
	p.pick("custom-gpu")
	if got := storedLayouts(k)[0].Center; len(got) != 1 || got[0].Module != "custom-gpu" {
		t.Errorf("center %+v", got)
	}
	p.pick("not-a-module")
	if len(storedLayouts(k)[0].Center) != 1 {
		t.Error("an unknown name was added")
	}
	c.layouts = c.slot.shown()
	c.rebuild()
	left := zoneChips(t, root, c, 0, zoneLeft)
	group := left.ChipAt(1)
	name := treetest.First[*widget.Entry](t, group)
	if mn, mx := name.WidthChars(); mn != groupNameChars || mx != groupNameMaxChars {
		t.Errorf("group name width %d/%d", mn, mx)
	}
	name.Insert("!")
	if g := storedLayouts(k)[0].Left[1].Group; g == nil || g.Name != "sys!" || group.Text() != "sys!" {
		t.Errorf("group %+v, chip %q", g, group.Text())
	}
	click(root, treetest.Button(t, group, chipRemoveName(locale.T())("CPU")))
	if g := storedLayouts(k)[0].Left[1].Group; len(g.Modules) != 1 || g.Modules[0].Module != config.ModuleRAM {
		t.Errorf("after removing cpu: %+v", g)
	}
	click(root, treetest.Button(t, zoneChips(t, root, c, 0, zoneLeft), chipRemoveName(locale.T())("Clock")))
	if got := storedLayouts(k)[0].Left; len(got) != 1 || got[0].Group == nil {
		t.Errorf("left after removing clock: %+v", got)
	}
	if got := texts(zoneChips(t, root, c, 0, zoneLeft)); len(got) != 1 {
		t.Errorf("the left zone shows %v after the remove", got)
	}
	head := c.body.Children()[zoneRight].(*widget.Box).Children()[0].(*widget.Box)
	click(root, treetest.Button(t, head, locale.T().Get("settings-layout-add-group")))
	if got := storedLayouts(k)[0].Right; len(got) != 3 || got[2].Group == nil || got[2].Group.Name != locale.T().Get("settings-layout-default-group") {
		t.Errorf("right after add group: %+v", got)
	}
}

// A dragged chip moves within its zone or into another, the chip boxes
// moving the widgets and the editor only the config: the cards are not
// rebuilt, and a chip's controls after the move act on the item's new
// place. A foreign drag or payload moves nothing.
func TestLayoutEditorChipsMoveByDrag(t *testing.T) {
	k, c := newTestLayout(t)
	root, _ := hosted(c.widget())
	card := c.body.Children()[0]
	left := zoneChips(t, root, c, 0, zoneLeft)
	dragChip(t, left.ChipAt(1), left, leftHalf(left.ChipAt(0)))
	if got := modules(storedLayouts(k)[0].Left); !slices.Equal(got, []string{"group", "clock"}) {
		t.Errorf("left after the reorder: %v", got)
	}
	if got := texts(left); !slices.Equal(got, []string{"sys", "Clock"}) {
		t.Errorf("the zone shows %v after the reorder", got)
	}
	right := zoneChips(t, root, c, 0, zoneRight)
	center := zoneChips(t, root, c, 0, zoneCenter)
	group := left.ChipAt(0)
	dragChip(t, group, center, widget.Point{X: center.Bounds().X + 1, Y: center.Bounds().Y + 1})
	if l := storedLayouts(k)[0]; !slices.Equal(modules(l.Left), []string{"clock"}) || !slices.Equal(modules(l.Center), []string{"group"}) {
		t.Errorf("after moving the group to the center: left %v, center %v", modules(l.Left), modules(l.Center))
	}
	if c.body.Children()[0] != card || center.ChipAt(0) != group {
		t.Error("a move rebuilt the cards instead of keeping the moved chip")
	}
	treetest.First[*widget.Entry](t, group).Insert("!")
	if g := storedLayouts(k)[0].Center[0].Group; g == nil || g.Name != "sys!" {
		t.Errorf("renaming the moved group wrote %+v", g)
	}
	click(root, treetest.Button(t, right, chipRemoveName(locale.T())("Audio")))
	if got := modules(storedLayouts(k)[0].Right); !slices.Equal(got, []string{"battery"}) {
		t.Errorf("removing the reordered audio module left %v", got)
	}

	before := config.Encode(storedLayouts(k))
	right = zoneChips(t, root, c, 0, zoneRight)
	if right.DragEnter([]string{mediatype.URIList}, leftHalf(right.ChipAt(0))) != "" {
		t.Error("a foreign drag was accepted")
	}
	content := right.ChipAt(0).DragContent()
	right.DragEnter(content.Mimes, leftHalf(right.ChipAt(0)))
	right.Drop(content.Mimes[0], []byte("junk"), leftHalf(right.ChipAt(0)))
	content.OnDone(transfer.ActionNone)
	if !reflect.DeepEqual(before, config.Encode(storedLayouts(k))) {
		t.Error("a foreign payload changed the layout")
	}
}

// The editor edits its own copy: a config snapshot taken before an
// edit keeps what it held.
func TestLayoutEditorLeavesSnapshotsAlone(t *testing.T) {
	k, c := newTestLayout(t)
	root, _ := hosted(c.widget())
	snap := k.store.svc.Config()
	left := zoneChips(t, root, c, 0, zoneLeft)
	treetest.First[*widget.Entry](t, left.ChipAt(1)).Insert("x")
	click(root, treetest.Button(t, left, chipRemoveName(locale.T())("Clock")))
	if l := snap.Bar.Layout[0].Left; l[0].Module != config.ModuleClock || l[1].Group.Name != "sys" {
		t.Errorf("the old snapshot changed: %+v %+v", l[0], l[1].Group)
	}
}

// groupLayoutYAML is a layout of status modules on their own, a group
// of three and a group of one.
const groupLayoutYAML = `bar:
  layout:
    - monitor: "*"
      show: true
      left: [clock, {name: sys, modules: [cpu, ram, battery]}]
      center: [{name: one, modules: [storage]}]
      right: [battery, network, clock]
`

// rightHalf is a point on the right half of w, where a drop lands after
// it.
func rightHalf(w widget.Boundser) widget.Point {
	b := w.Bounds()
	return widget.Point{X: b.X + b.W - 2, Y: b.Y + b.H/2}
}

// groupNamed is the stored group of the zone's items named name.
func groupNamed(t *testing.T, items []config.BarItem, name string) *config.BarGroup {
	t.Helper()
	for _, it := range items {
		if it.Group != nil && it.Group.Name == name {
			return it.Group
		}
	}
	t.Fatalf("no group %q among %v", name, modules(items))
	return nil
}

// Status modules a layout lists side by side are chips of their own,
// and a status module dropped beside the others stays an item of its
// own: no group forms that the layout does not name.
func TestStatusModulesSideBySideStayTheItemsTheLayoutLists(t *testing.T) {
	k := testKit(t, groupLayoutYAML)
	c := mustPartAt[*layoutEditor](fieldControl(k, k.store, field("bar.layout", layoutRow)).widget())
	root, _ := hosted(c.widget())
	right := zoneChips(t, root, c, 0, zoneRight)
	if got, want := texts(right), []string{"Battery", "Network", "Clock"}; !slices.Equal(got, want) {
		t.Fatalf("the right zone shows %q, want %q", got, want)
	}
	dragChip(t, right.ChipAt(0), right, rightHalf(right.ChipAt(1)))
	if got, want := modules(storedLayouts(k)[0].Right), []string{"network", "battery", "clock"}; !slices.Equal(got, want) {
		t.Errorf("dropping the battery beside the network stored %v, want %v", got, want)
	}
	if got, want := texts(right), []string{"Network", "Battery", "Clock"}; !slices.Equal(got, want) {
		t.Errorf("the zone shows %q after the drop, want %q", got, want)
	}
	center := zoneChips(t, root, c, 0, zoneCenter)
	if c.zones[center].gather != nil {
		t.Fatal("the center zone, holding a group alone, offers gathering")
	}
	dragChip(t, right.ChipAt(1), center, rightHalf(center.ChipAt(0)))
	if got, want := modules(storedLayouts(k)[0].Center), []string{"group", "battery"}; !slices.Equal(got, want) {
		t.Errorf("dragging the battery to the center stored %v, want %v", got, want)
	}
	if c.zones[center].gather == nil {
		t.Error("the center zone, given a status module on its own by a drag, offers no gathering")
	}
}

// A zone listing status modules on their own offers to gather them into
// the status group, which the config then names; a zone without one
// offers nothing. Ungrouping puts the members back in the group's place.
func TestTheStatusGroupIsGatheredAndDissolvedExplicitly(t *testing.T) {
	k := testKit(t, groupLayoutYAML)
	shown := undoToasts(k)
	c := mustPartAt[*layoutEditor](fieldControl(k, k.store, field("bar.layout", layoutRow)).widget())
	root, _ := hosted(c.widget())
	gather := func(z int) *widget.Button {
		return c.zones[zoneChips(t, root, c, 0, z)].gather
	}
	for _, z := range []int{zoneLeft, zoneCenter} {
		if gather(z) != nil {
			t.Errorf("zone %d, listing no status module on its own, offers to gather them", z)
		}
	}
	if gather(zoneRight) == nil {
		t.Fatal("the right zone, listing the battery and the network, offers no gathering")
	}
	click(root, gather(zoneRight))
	right := storedLayouts(k)[0].Right
	if got, want := modules(right), []string{"group", "clock"}; !slices.Equal(got, want) {
		t.Fatalf("gathering stored %v, want %v", got, want)
	}
	if g := right[0].Group; g.Name != config.StatusGroupName || !slices.Equal(modules(g.Modules), []string{"battery", "network"}) {
		t.Errorf("gathering stored the group %q of %v, want %q of the battery and the network", g.Name, modules(g.Modules), config.StatusGroupName)
	}
	if gather(zoneRight) != nil {
		t.Error("the zone still offers to gather once nothing is left to gather")
	}
	box := zoneChips(t, root, c, 0, zoneRight)
	click(root, treetest.WithClass(box.ChipAt(0), "layout-ungroup")[0].(*widget.Button))
	if got, want := modules(storedLayouts(k)[0].Right), []string{"battery", "network", "clock"}; !slices.Equal(got, want) {
		t.Errorf("ungrouping stored %v, want %v", got, want)
	}
	if got, want := texts(zoneChips(t, root, c, 0, zoneRight)), []string{"Battery", "Network", "Clock"}; !slices.Equal(got, want) {
		t.Errorf("the zone shows %q after ungrouping, want %q", got, want)
	}
	pressUndo(t, lastUndo(t, shown))
	right = storedLayouts(k)[0].Right
	if got, want := modules(right), []string{"group", "clock"}; !slices.Equal(got, want) {
		t.Fatalf("undoing the ungroup stored %v, want %v", got, want)
	}
	if g := right[0].Group; g.Name != config.StatusGroupName || !slices.Equal(modules(g.Modules), []string{"battery", "network"}) {
		t.Errorf("undoing the ungroup stored the group %q of %v", g.Name, modules(g.Modules))
	}

	box = zoneChips(t, root, c, 0, zoneRight)
	click(root, treetest.WithClass(box.ChipAt(0), "layout-ungroup")[0].(*widget.Button))
	box = zoneChips(t, root, c, 0, zoneRight)
	dragChip(t, box.ChipAt(2), box, leftHalf(box.ChipAt(0)))
	moved := config.Encode(storedLayouts(k))
	pressUndo(t, lastUndo(t, shown))
	if !reflect.DeepEqual(moved, config.Encode(storedLayouts(k))) {
		t.Errorf("undoing an ungroup whose members moved stored %v", modules(storedLayouts(k)[0].Right))
	}
}

// Gathering where the zone already holds a status group merges into it,
// so the layout names one status group, never two of one CSS ID; a zone
// whose layout holds the status group in another zone offers no
// gathering.
func TestGatheringKeepsOneStatusGroupPerLayout(t *testing.T) {
	k := testKit(t, `bar:
  layout:
    - monitor: "*"
      show: true
      left: [{name: status, modules: [microphone]}, notifications]
      center: [clock]
      right: [battery, {name: status, modules: [audio]}, network, clock]
`)
	c := mustPartAt[*layoutEditor](fieldControl(k, k.store, field("bar.layout", layoutRow)).widget())
	root, _ := hosted(c.widget())
	if c.zones[zoneChips(t, root, c, 0, zoneLeft)].gather != nil {
		t.Error("the left zone offers gathering while the right zone holds a status group too")
	}
	*c.zone(0, zoneLeft) = []config.BarItem{{Module: config.ModuleNotifications}}
	c.commit()
	c.showCard()
	if c.zones[zoneChips(t, root, c, 0, zoneLeft)].gather != nil {
		t.Error("the left zone offers gathering while the right zone holds the status group")
	}
	gather := c.zones[zoneChips(t, root, c, 0, zoneRight)].gather
	if gather == nil {
		t.Fatal("the right zone, holding the status group and status modules beside it, offers no gathering")
	}
	click(root, gather)
	right := storedLayouts(k)[0].Right
	if got, want := modules(right), []string{"group", "clock"}; !slices.Equal(got, want) {
		t.Fatalf("gathering stored %v, want %v", got, want)
	}
	if g := right[0].Group; g.Name != config.StatusGroupName || !slices.Equal(modules(g.Modules), []string{"battery", "audio", "network"}) {
		t.Errorf("gathering stored the group %q of %v, want the status group of the battery, the audio and the network", g.Name, modules(g.Modules))
	}
}

// gatherStatus gathers a zone's lone status modules and its status
// groups' members, in order, into one status group at the first of
// them, leaving every other item where it was.
func TestGatherStatus(t *testing.T) {
	battery, network, audio := config.BarItem{Module: config.ModuleBattery}, config.BarItem{Module: config.ModuleNetwork}, config.BarItem{Module: config.ModuleAudio}
	clock := config.BarItem{Module: config.ModuleClock}
	group := func(name string, members ...config.BarItem) config.BarItem {
		return config.BarItem{Group: &config.BarGroup{Name: name, Modules: members}}
	}
	sys := group("sys", battery)
	for _, tc := range []struct {
		name     string
		in, want []config.BarItem
	}{
		{"nothing to gather", []config.BarItem{clock, sys}, []config.BarItem{clock, sys}},
		{"lone modules", []config.BarItem{clock, battery, clock, network}, []config.BarItem{clock, group(config.StatusGroupName, battery, network), clock}},
		{"into the status group", []config.BarItem{battery, group(config.StatusGroupName, audio), clock, network}, []config.BarItem{group(config.StatusGroupName, battery, audio, network), clock}},
		{"two status groups become one", []config.BarItem{group(config.StatusGroupName, audio), clock, group(config.StatusGroupName, battery)}, []config.BarItem{group(config.StatusGroupName, audio, battery), clock}},
	} {
		if got := gatherStatus(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, config.Encode(got), config.Encode(tc.want))
		}
	}
	in := []config.BarItem{battery, group(config.StatusGroupName, audio)}
	gatherStatus(in)
	if len(in[1].Group.Modules) != 1 {
		t.Error("gathering changed the items it gathered from")
	}
}

// A group's members reorder by drag, a member drags out into any zone
// as an item of its own at the drop, and a module chip drags into a
// group; each move writes exactly that, and the moved chip's controls
// act on its new place.
func TestAGroupsMembersMoveByDrag(t *testing.T) {
	k := testKit(t, groupLayoutYAML)
	c := mustPartAt[*layoutEditor](fieldControl(k, k.store, field("bar.layout", layoutRow)).widget())
	root, _ := hosted(c.widget())
	left := zoneChips(t, root, c, 0, zoneLeft)
	sys := c.members[left.ChipAt(1)]
	dragChip(t, sys.ChipAt(1), sys, leftHalf(sys.ChipAt(0)))
	if got, want := modules(groupNamed(t, storedLayouts(k)[0].Left, "sys").Modules), []string{"ram", "cpu", "battery"}; !slices.Equal(got, want) {
		t.Errorf("reordering the group stored %v, want %v", got, want)
	}

	right := zoneChips(t, root, c, 0, zoneRight)
	dragChip(t, sys.ChipAt(1), right, leftHalf(right.ChipAt(2)))
	l := storedLayouts(k)[0]
	if got, want := modules(groupNamed(t, l.Left, "sys").Modules), []string{"ram", "battery"}; !slices.Equal(got, want) {
		t.Errorf("dragging the cpu out left the group %v, want %v", got, want)
	}
	if got, want := modules(l.Right), []string{"battery", "network", "cpu", "clock"}; !slices.Equal(got, want) {
		t.Errorf("dragging the cpu out stored the right zone %v, want %v", got, want)
	}

	right = zoneChips(t, root, c, 0, zoneRight)
	dragChip(t, right.ChipAt(3), sys, leftHalf(sys.ChipAt(0)))
	l = storedLayouts(k)[0]
	if got, want := modules(groupNamed(t, l.Left, "sys").Modules), []string{"clock", "ram", "battery"}; !slices.Equal(got, want) {
		t.Errorf("dragging the clock in stored the group %v, want %v", got, want)
	}
	if got, want := modules(l.Right), []string{"battery", "network", "cpu"}; !slices.Equal(got, want) {
		t.Errorf("dragging the clock in left the right zone %v, want %v", got, want)
	}

	zoneChips(t, root, c, 0, zoneLeft)
	click(root, treetest.Button(t, sys, chipRemoveName(locale.T())("Clock")))
	if got, want := modules(groupNamed(t, storedLayouts(k)[0].Left, "sys").Modules), []string{"ram", "battery"}; !slices.Equal(got, want) {
		t.Errorf("removing the clock dragged in stored the group %v, want %v", got, want)
	}
}

// The last member dragged out of a group leaves the group, empty, where
// it stood: a layout that still loads. A group is refused by another
// group's members, and a drag ended outside any zone writes nothing.
func TestAGroupsLastMemberOutAndRefusedDrops(t *testing.T) {
	k := testKit(t, groupLayoutYAML)
	c := mustPartAt[*layoutEditor](fieldControl(k, k.store, field("bar.layout", layoutRow)).widget())
	root, _ := hosted(c.widget())
	center := zoneChips(t, root, c, 0, zoneCenter)
	one := c.members[center.ChipAt(0)]
	dragChip(t, one.ChipAt(0), center, rightHalf(center.ChipAt(0)))
	l := storedLayouts(k)[0]
	if got, want := modules(l.Center), []string{"group", "storage"}; !slices.Equal(got, want) {
		t.Fatalf("dragging the last member out stored %v, want %v", got, want)
	}
	if g := groupNamed(t, l.Center, "one"); len(g.Modules) != 0 {
		t.Errorf("the emptied group holds %v", modules(g.Modules))
	}

	before := config.Encode(storedLayouts(k))
	left := zoneChips(t, root, c, 0, zoneLeft)
	sys := c.members[left.ChipAt(1)]
	center = zoneChips(t, root, c, 0, zoneCenter)
	content := center.ChipAt(0).DragContent()
	var buf strings.Builder
	if err := content.Write(content.Mimes[0], &buf); err != nil {
		t.Fatal(err)
	}
	if sys.DragEnter(content.Mimes, leftHalf(sys.ChipAt(0))) != "" {
		t.Error("a group's members took another group")
	}
	sys.Drop(content.Mimes[0], []byte(buf.String()), leftHalf(sys.ChipAt(0)))
	content.OnDone(transfer.ActionNone)
	if !reflect.DeepEqual(before, config.Encode(storedLayouts(k))) {
		t.Error("a group dropped on another group's members changed the layout")
	}

	content = sys.ChipAt(0).DragContent()
	content.OnDone(transfer.ActionNone)
	if !reflect.DeepEqual(before, config.Encode(storedLayouts(k))) {
		t.Error("a drag ended outside any zone changed the layout")
	}
	if got, want := texts(sys), []string{"CPU", "Memory", "Battery"}; !slices.Equal(got, want) {
		t.Errorf("the cancelled drag left the group showing %q, want %q", got, want)
	}
}

// modules lists the items' module names (groups as "group").
func modules(items []config.BarItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = string(it.Module)
		if it.Group != nil {
			out[i] = "group"
		}
	}
	return out
}

func TestLayoutEditorRefresh(t *testing.T) {
	k, c := newTestLayout(t)
	keep := c.body.Children()[0]
	c.refresh()
	if c.body.Children()[0] != keep {
		t.Error("an unchanged refresh rebuilt the cards")
	}
	layouts := storedLayouts(k)
	layouts = append(layouts, config.BarLayout{Monitor: "HDMI-1", Show: true})
	_ = k.store.set("bar.layout", config.Encode(layouts))
	c.refresh()
	if c.tabs.Len() != 2 || c.layouts[1].Monitor != "HDMI-1" {
		t.Errorf("an outside change: %d tabs", c.tabs.Len())
	}
}

// A second launch finds the first window's guard and forwards to it
// instead of opening another window; once the first is gone, a launch
// is the primary again.
func TestSettingsIsSingleInstance(t *testing.T) {
	t.Setenv(xdg.RuntimeDirEnv, sockdir.Dir(t))
	first, primary, err := claimInstance(app.Invocation{}, func([]string) {})
	if err != nil || !primary {
		t.Fatalf("first launch: primary %v, %v", primary, err)
	}
	if _, primary, err := claimInstance(app.Invocation{}, func([]string) {}); err != nil || primary {
		t.Fatalf("second launch: primary %v, %v; want it to forward", primary, err)
	}
	first.Close()
	again, primary, err := claimInstance(app.Invocation{}, func([]string) {})
	if err != nil || !primary {
		t.Fatalf("after the first closed: primary %v, %v", primary, err)
	}
	again.Close()
}

// A row's source badge is lys-ui's quiet Badge tinted by its status:
// a source change swaps the tint, never stacks two.
func TestRowBadgeIsALysUIBadgeWithOneTint(t *testing.T) {
	k := testKit(t, "")
	spec := field("bar.dropdown-shadow")
	row := newFieldRow(k, k.store, spec)
	if row.badge.Variant() != widget.BadgeSecondary {
		t.Errorf("badge variant %v, want the quiet secondary", row.badge.Variant())
	}
	mustPartAt[*toggle](row.ctl.widget()).root.SetOn(false)
	row.refresh()
	if !row.badge.HasClass("success") {
		t.Fatal("a runtime override did not tint the badge success")
	}
	k.store.reset(spec.path)
	row.refresh()
	for _, status := range badgeStatuses {
		if row.badge.HasClass(status) {
			t.Errorf("the default source kept the %s tint", status)
		}
	}
}

// The color control shows its color: under the settings stylesheet the
// swatch has a size and paints the configured hex (it once collapsed to
// nothing, its rules written for GTK's colorbutton tree).
func TestColorEditorShowsItsColor(t *testing.T) {
	k := testKit(t, "lock:\n  background-color: \"#336699\"\n")
	c := newHexColorEditor(k, slotAt[string](k.store, "login.background-color")).button
	slot := widget.NewBox(widget.Row, 0, 0)
	slot.Append(c.widget(), false)
	cfg := config.Defaults()
	slot.AttachStylesheet(widget.NewStylesheet(styling.BundleCSS(cfg, cfg.Styling.ActivePalette(), colors.Default()), 200))
	sz := widget.SizeWithin(slot, widget.Size{W: 200, H: 100})
	slot.Arrange(render.Rect{W: sz.W, H: sz.H})
	b := c.root.Bounds()
	if b.W < 20 || b.H < 12 {
		t.Fatalf("the swatch is %v, want a visible size", b)
	}
	data := make([]byte, render.Stride(sz.W)*sz.H)
	slot.Paint(render.NewScaled(data, render.Stride(sz.W), sz.W, sz.H, render.DeviceScale{Num: 1, Denom: 1}))
	i := (b.Y+b.H/2)*render.Stride(sz.W) + (b.X+b.W/2)*4
	if got := render.RGB(data[i+2], data[i+1], data[i]); got != render.RGB(0x33, 0x66, 0x99) {
		t.Errorf("the swatch paints %#08x, want #336699", uint32(got))
	}
}

// An editor's popover opens at lys-ui's popover gap from the editor,
// the widget it names taking the keys.
func TestPickerPopoverGap(t *testing.T) {
	anchor := widget.NewBox(widget.Row, 0, 0)
	content := widget.NewBox(widget.Column, 0, 0)
	focus := widget.NewEntry(widget.TextFace{Font: treetest.Font(t), Px: 14}, 0)
	content.Append(focus, false)
	pc := pickerPopoverConfig(anchor, content, focus)
	if pc.Gap != widget.PopoverGap() || pc.Anchor != widget.Boundser(anchor) || pc.Content != widget.Widget(content) || pc.Focus != widget.Widget(focus) {
		t.Errorf("popover %+v, want the editor's content at gap %d, its entry focused", pc, widget.PopoverGap())
	}
}

// The window stands on lys-ui's parts: a page's header is a dim
// caption breadcrumb over an h4 title, each section a dim caption
// heading over lys-ui's card holding an item group of the rows, each
// row lys-ui's item with the reset role's button, and the close button
// an icon button.
func TestWindowTakesLysUiParts(t *testing.T) {
	k := testKit(t, "")
	cfg := k.store.svc.Config()
	w := newWindow(k, cfg, func(_ time.Duration, fn func()) { fn() })
	w.show("clock")
	has := func(class string, want ...string) {
		t.Helper()
		ws := treetest.WithClass(w.root, class)
		if len(ws) == 0 {
			t.Fatalf("no .%s", class)
		}
		for _, x := range ws {
			for _, cl := range want {
				if !widget.HasClass(x, cl) {
					t.Errorf(".%s lacks .%s", class, cl)
				}
			}
		}
	}
	has("settings-breadcrumb", css.Caption, css.DimLabel)
	has("settings-page-title", css.H4)
	has("settings-section-title", css.CaptionHeading, css.DimLabel)
	if len(buttonsOfRole(w.root, roleReset)) == 0 {
		t.Error("no row shows a reset button")
	}
	if close := buttonsTitled(w.root, locale.T().Get("settings-close")); len(close) != 1 || !slices.Contains(buttonsOfRole(w.root, roleIcon), close[0]) {
		t.Error("the close button is not an icon button")
	}
	for _, s := range treetest.WithClass(w.page, "settings-section") {
		cards := treetest.WithClass(s, css.Card)
		if len(cards) != 1 || len(treetest.All[*widget.ItemGroup](cards[0])) != 1 {
			t.Error("a section is not one card holding an item group of its rows")
		}
	}
	for _, r := range w.page.rows {
		if r.root.Element() != "item" || !r.root.HasClass(css.Small) {
			t.Errorf("the %s row is no small lys-ui item", r.path)
		}
	}
}

func assertPageFits(t *testing.T, w *window) {
	t.Helper()
	const winW, winH = 900, 650
	w.root.Arrange(render.Rect{W: winW, H: winH})
	if b := w.page.Bounds(); b.X+b.W > winW {
		t.Errorf("page %s runs to x=%d past the %dpx window", w.pageID, b.X+b.W, winW)
	}
}

// A card list's card is lys-ui's card, its header split from its body
// by a separator, its labels dim caption headings; a zone's add is the
// add role's button, and the layout's items are lys-ui's dismissible
// chips.
func TestCardAndListEditorsTakeLysUiParts(t *testing.T) {
	k := testKit(t, "")
	cfg := k.store.svc.Config()
	w := newWindow(k, cfg, func(_ time.Duration, fn func()) { fn() })
	w.show("bar")
	if len(buttonsTitled(w.root, locale.T().Get("settings-layout-add-module"))) == 0 {
		t.Fatal("the bar page shows no zone to add to")
	}
	adds := buttonsOfRole(w.root, roleAdd)
	for _, b := range buttonsTitled(w.root, locale.T().Get("settings-layout-add-module")) {
		if !slices.Contains(adds, b) {
			t.Error("a zone's add button is not the add role's")
		}
	}
	for _, l := range treetest.WithClass(w.root, "layout-zone-label") {
		if !widget.HasClass(l, css.CaptionHeading) || !widget.HasClass(l, css.DimLabel) {
			t.Error("a zone label is not a dim caption heading")
		}
	}
	chips := treetest.All[*widget.Chip](w.root)
	if len(chips) == 0 {
		t.Error("the layout's zones hold no lys-ui chips")
	}
	for _, ch := range chips {
		if !ch.HasClass("dismissible") {
			t.Errorf("chip %q has no dismiss button", ch.Text())
		}
	}
}

// An idle window owes no frame: once a frame has drained, laying it out
// and painting it again unchanged damages nothing, so the window stops
// repainting instead of spinning a core. A real change still damages it.
func TestIdleWindowOwesNoFrame(t *testing.T) {
	k := testKit(t, "")
	cfg := k.store.svc.Config()
	w := newWindow(k, cfg, (&fakeAfter{}).after)
	apptheme.New(cfg).Attach(w.root)
	const W, H = 1200, 900
	data := make([]byte, render.Stride(W)*H)
	frame := func() {
		widget.SizeWithin(w.root, widget.Size{W: W, H: H})
		w.root.Arrange(render.Rect{W: W, H: H})
		w.root.Paint(render.New(data, render.Stride(W), W, H))
		widget.CollectDamage(w.root)
	}
	frame()
	frame()
	gen := widget.DamageGeneration()
	frame()
	if got := widget.DamageGeneration(); got != gen {
		t.Errorf("an unchanged frame moved the damage generation %d -> %d: the window repaints itself forever", gen, got)
	}
	w.show("clock")
	frame()
	if got := widget.DamageGeneration(); got == gen {
		t.Error("switching the page damaged nothing")
	}
}

func TestOpenPageShowsAndMarksThePage(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), (&fakeAfter{}).after)
	pages := pages(k.store.svc.Config(), bothParts)
	if len(pages) == 0 || pages[0].Title == "" || pages[0].Icon == "" {
		t.Fatalf("pages = %+v", pages)
	}
	w.openPage("theme")
	if w.pageID != "theme" {
		t.Errorf("page = %q, want theme", w.pageID)
	}
	if !sidebarItem(t, w, "settings-nav-theme").HasState(widget.StateChecked) {
		t.Error("the sidebar must mark it")
	}
	w.openPage("no-such-page")
	if w.pageID != "theme" {
		t.Errorf("an unknown page moved the window to %q", w.pageID)
	}
}

func TestParseLaunch(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want launch
	}{
		{[]string{"--page", "theme"}, launch{page: "theme"}},
		{[]string{"--page=theme"}, launch{page: "theme"}},
		{[]string{"--page"}, launch{}},
		{[]string{"--setting", "bar.location"}, launch{setting: "bar.location"}},
		{[]string{"--page", "bar", "--setting=bar.location"}, launch{page: "bar", setting: "bar.location"}},
		{[]string{"--setting"}, launch{}},
		{nil, launch{}},
	} {
		if got := parseLaunch(tc.args); got != tc.want {
			t.Errorf("%v = %q, want %q", tc.args, got, tc.want)
		}
	}
}

// untippedIconButtons fails for every icon-only button under root
// without a tooltip, the only text that names what it does.
func untippedIconButtons(t *testing.T, where string, root widget.Widget) {
	t.Helper()
	treetest.Walk(root, func(w widget.Widget) {
		if b, ok := w.(*widget.Button); ok && b.HasClass(css.Icon) && b.TooltipText() == "" {
			t.Errorf("%s: an icon button %v has no tooltip", where, b.Classes())
		}
	})
}

func TestWindowIconButtonsAreNamed(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), (&fakeAfter{}).after)
	untippedIconButtons(t, "window", w.root)
}

// The dock page holds a row for every dock option and nothing else, so
// a new dock key needs a row here.
func TestTheDockPageEditsEveryDockOption(t *testing.T) {
	var rows []string
	for _, s := range dockPage(&config.Config{}).sections {
		for _, r := range s.rows {
			rows = append(rows, r.path)
		}
	}
	var keys []string
	for f := range reflect.TypeFor[config.DockConfig]().Fields() {
		key, _, _ := strings.Cut(f.Tag.Get("cfg"), ",")
		keys = append(keys, "dock."+key)
	}
	slices.Sort(rows)
	slices.Sort(keys)
	if !slices.Equal(rows, keys) {
		t.Fatalf("dock page rows %v, want the dock options %v", rows, keys)
	}
}

func TestEveryBarModuleHasAReadableNameInEveryLanguage(t *testing.T) {
	for _, lang := range []string{"en-US", "fr"} {
		l, err := i18n.Select(locale.Assets(), []i18n.LangID{i18n.MustLangID(lang)})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range config.BuiltinModules {
			if key := "settings-module-" + string(m); !l.Has(key) {
				t.Errorf("%s: no %s", lang, key)
			}
		}
		if !l.Has("settings-module-custom") {
			t.Errorf("%s: no settings-module-custom", lang)
		}
	}
}

func TestALayoutChipAndThePickerNameModulesReadably(t *testing.T) {
	if got, want := moduleTitle(config.ModuleIdleInhibit), locale.T().Get("settings-module-idle-inhibit"); got != want || got == string(config.ModuleIdleInhibit) {
		t.Fatalf("idle-inhibit reads %q, want %q", got, want)
	}
	if got := moduleTitle(config.BarModule("custom-gpu")); !strings.Contains(got, "gpu") {
		t.Fatalf("custom-gpu reads %q, want its id in it", got)
	}
	_, c := newTestLayout(t)
	root, _ := hosted(c.widget())
	if got := texts(zoneChips(t, root, c, 0, zoneRight)); !slices.Equal(got, []string{"Battery", "Audio"}) {
		t.Fatalf("the right zone shows %q", got)
	}
	p := c.pickModule(nil, func(config.BarModule) {})
	p.filter("idle-inhibit")
	p.filter("Keep Awake")
	shown := 0
	for i := range p.all {
		if p.rows.ChildAt(i).Visible() {
			shown++
		}
	}
	if shown != 1 {
		t.Fatalf("searching the readable name shows %d modules, want 1", shown)
	}
}

func TestAnimationDurationRowsStopAtTheConfigMaximum(t *testing.T) {
	k := testKit(t, "")
	p, _ := pageByID(layout(config.Defaults(), bothParts), "motion")
	var rows []rowSpec
	for _, sec := range p.sections {
		rows = append(rows, sec.rows...)
	}
	for _, s := range animationSurfaces() {
		rows = append(rows, surfaceAnimationRows(s)...)
	}
	seen := 0
	for _, r := range rows {
		if !strings.HasSuffix(r.path, "duration-ms") || r.action {
			continue
		}
		seen++
		var spin *widget.SpinButton
		switch c := fieldControl(k, k.store, r).(type) {
		case *number:
			spin = c.root.SpinButton
		case *optionalNumber:
			spin = c.root.SpinButton
		case *softRange:
			spin = c.number.root.SpinButton
		default:
			t.Fatalf("%s: a %T, not a number", r.path, c)
		}
		spin.SelectAll()
		spin.Insert("4294967295")
		spin.KeyAction(widget.KeyEnter, 0)
		if v := k.store.value(r.path); v != int64(config.AnimationMSMax) {
			t.Errorf("%s: typing 4294967295 stored %v, want %d", r.path, v, config.AnimationMSMax)
		}
		spin.SelectAll()
		spin.Insert("450")
		spin.KeyAction(widget.KeyEnter, 0)
		if v := k.store.value(r.path); v != int64(450) {
			t.Errorf("%s: typing 450 stored %v", r.path, v)
		}
	}
	if want := 5 + 2*len(animationSurfaces()); seen != want {
		t.Fatalf("%d duration rows on the animations page, want %d", seen, want)
	}
}

func TestAnEnumListAddsOnlyValuesItDoesNotHoldAndStopsWhenAllAre(t *testing.T) {
	k := testKit(t, "")
	elem := config.FieldMeta{Kind: config.FieldEnum, Variants: []string{"close", "minimize", "maximize"}}
	var stored any = []any{"close"}
	c := newListEditor(k, slotOf[[]string](memoryPlace(&stored, nil)), enumListSpec(elem))
	c.end.add.OnClick()
	c.end.add.OnClick()
	if got, _ := stored.([]any); !slices.Equal(got, []any{"close", "minimize", "maximize"}) {
		t.Fatalf("two adds stored %v, want each value once", got)
	}
	if c.end.add.Visible() {
		t.Error("the add button shows with every value listed")
	}
	c.remove(c.items[1])
	if !c.end.add.Visible() {
		t.Error("the add button stays hidden after a value is removed")
	}
	c.end.add.OnClick()
	if got, _ := stored.([]any); !slices.Equal(got, []any{"close", "maximize", "minimize"}) {
		t.Errorf("adding after a removal stored %v, want the removed value back", got)
	}
}

// A size reads px after its number in pixels, as a pixel field does,
// and nothing after a scale: its "×" read as a clear button, and the
// mode beside it already says Scale. Switching Scale and Pixels leaves
// its field as wide, so nothing beside it moves.
func TestASizeFieldReadsItsUnitAndKeepsItsWidthAcrossModes(t *testing.T) {
	k := testKit(t, "")
	c := newSizeEditor(k, slotAt[config.Size](k.store, "osd.margin"), config.OsdMarginBaseRem)
	root := widget.NewBox(widget.Column, 0, 0)
	root.AppendAligned(c.widget(), false, widget.AlignStart)
	styledLayOut(k, root, 900)
	scaleW := c.field.Bounds().W
	if got := c.unit.Text(); got != "" {
		t.Errorf("a scale reads %q after it, want nothing", got)
	}
	pickChoice(c.mode, sizePx)
	styledLayOut(k, root, 900)
	if got, want := c.unit.Text(), unitPixels.addon(); got != want {
		t.Errorf("pixels read %q after them, want %q", got, want)
	}
	if pxW := c.field.Bounds().W; pxW != scaleW {
		t.Errorf("the field is %dpx wide in pixels, %dpx as a scale", pxW, scaleW)
	}
}

// Workspaces' Icon Size described a "Scale multiplier (0.25-3.0)" while
// it was set in pixels. A size whose message describes its pixels reads
// that description in Pixels and its own in Scale.
func TestASizesDescriptionFollowsItsMode(t *testing.T) {
	win := laidOutPage(t, "", "workspaces", sweepW)
	tr := locale.T()
	const key = "settings-modules-workspaces-icon-size"
	for _, r := range win.page.rows {
		if r.path != "modules.workspaces.icon-size" {
			continue
		}
		c := mustPartAt[*sizeEditor](r.ctl.widget())
		if got, want := r.root.Description(), tr.Attr(key, "description"); c.mode.Selected() == sizeScale && got != want {
			t.Errorf("as a scale Icon Size reads %q, want %q", got, want)
		}
		pickChoice(c.mode, sizePx)
		if got, want := r.root.Description(), tr.Attr(key, pixelsDescription); got != want {
			t.Errorf("in pixels Icon Size reads %q, want %q", got, want)
		}
		pickChoice(c.mode, sizeScale)
		if got, want := r.root.Description(), tr.Attr(key, "description"); got != want {
			t.Errorf("back to a scale Icon Size reads %q, want %q", got, want)
		}
		return
	}
	t.Fatal("the Workspaces page shows no Icon Size")
}

func TestCamerasThatCannotBeListedSayWhyBesideAutomatic(t *testing.T) {
	k := testKit(t, "")
	k.cameraChoices = func() ([]devicechoice.DeviceChoice, error) {
		return nil, errors.New("list the cameras: not a directory")
	}
	cam := mustPartAt[*choiceControl](fieldControl(k, k.store, field("modules.recorder.webcam-device", webcamDevice)).widget())
	problems := partsIn[*inlineState](cam.widget())
	if len(problems) != 1 {
		t.Fatalf("%d problem lines under the camera picker, want one", len(problems))
	}
	if p := problems[0]; p.kind != stateError || p.Text() != locale.T().Get("settings-cameras-not-listed") || p.detail.Text() != "list the cameras: not a directory" {
		t.Errorf("the problem line reads %q over %q (%v)", p.Text(), p.detail.Text(), p.kind)
	}
	if items := cam.pick.Items(); len(items) != 1 {
		t.Errorf("a failed listing offers %q, want automatic alone", items)
	}
	listed := testKit(t, "")
	listed.cameraChoices = func() ([]devicechoice.DeviceChoice, error) { return devicechoice.NoCameras(), nil }
	ok := mustPartAt[*choiceControl](fieldControl(listed, listed.store, field("modules.recorder.webcam-device", webcamDevice)).widget())
	if n := len(partsIn[*inlineState](ok.widget())); n != 0 {
		t.Errorf("a listing that worked shows %d problem lines", n)
	}
}

// noNetwork is what a sign-in goes over in the tests that have none.
type noNetwork struct{}

func (noNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no network in the tests")
}
