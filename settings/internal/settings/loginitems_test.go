package settings

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func autostartFixture(t *testing.T) (autostartDirs, string) {
	t.Helper()
	root := t.TempDir()
	d := autostartDirs{user: filepath.Join(root, "home", "autostart"), system: []string{filepath.Join(root, "etc", "autostart"), filepath.Join(root, "vendor", "autostart")}}
	entry := func(dir, id, extra string) {
		put(t, filepath.Join(dir, id), "[Desktop Entry]\nType=Application\nName="+strings.TrimSuffix(id, desktopSuffix)+"\nExec=true\n"+extra)
	}
	entry(d.system[0], "nm-applet.desktop", "Icon=nm-device-wireless\n")
	entry(d.system[0], "tracker.desktop", "")
	entry(d.system[0], "gnome-only.desktop", "OnlyShowIn=GNOME;\n")
	entry(d.system[1], "nm-applet.desktop", "Name=Shadowed\n")
	entry(d.system[1], "skipped.desktop", "X-systemd-skip=true\n")
	entry(d.user, "tracker.desktop", "Hidden=true\n")
	entry(d.user, "syncthing.desktop", "")
	put(t, filepath.Join(d.user, "notes.txt"), "")
	return d, root
}

func entryByID(t *testing.T, entries []autostartEntry, id string) autostartEntry {
	t.Helper()
	i := slices.IndexFunc(entries, func(e autostartEntry) bool { return e.id == id })
	if i < 0 {
		t.Fatalf("no %s in %+v", id, entries)
	}
	return entries[i]
}

// dirReads counts the directories its files list.
type dirReads struct {
	hostFiles
	reads map[string]int
}

func (r dirReads) ReadDir(dir string) ([]fs.DirEntry, error) {
	r.reads[dir]++
	return r.hostFiles.ReadDir(dir)
}

func TestAutostartIsReadOnceADirectoryAndMergedByName(t *testing.T) {
	d, _ := autostartFixture(t)
	reads := map[string]int{}
	entries, err := autostart{files: dirReads{osFiles{}, reads}, dirs: d}.read([]string{wmipc.Program})
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range append([]string{d.user}, d.system...) {
		if reads[dir] != 1 {
			t.Errorf("%s read %d times, want once", dir, reads[dir])
		}
	}
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.id
	}
	if want := []string{"gnome-only.desktop", "nm-applet.desktop", "skipped.desktop", "syncthing.desktop", "tracker.desktop"}; !slices.Equal(ids, want) {
		t.Fatalf("%q, want %q", ids, want)
	}
	for id, enabled := range map[string]bool{"nm-applet.desktop": true, "tracker.desktop": false, "gnome-only.desktop": false, "skipped.desktop": false, "syncthing.desktop": true} {
		if e := entryByID(t, entries, id); e.enabled != enabled {
			t.Errorf("%s enabled %v, want %v", id, e.enabled, enabled)
		}
	}
	nm := entryByID(t, entries, "nm-applet.desktop")
	if nm.name != "nm-applet" || nm.icon != "nm-device-wireless" || nm.system != filepath.Join(d.system[0], "nm-applet.desktop") || nm.user != "" || nm.removable() {
		t.Fatalf("the first system dir wins: %+v", nm)
	}
	if tr := entryByID(t, entries, "tracker.desktop"); tr.user == "" || tr.system == "" || tr.removable() {
		t.Fatalf("a user override of a system entry: %+v", tr)
	}
	if !entryByID(t, entries, "syncthing.desktop").removable() {
		t.Fatal("a user's own entry is not removable")
	}
}

// An autostart entry's name is read for the locales the host's
// environment asks for, never the process's: German for a German
// host under an English process, its own name for a C host.
func TestAutostartNamesFollowTheHostsLocales(t *testing.T) {
	d, _ := autostartFixture(t)
	put(t, filepath.Join(d.user, "files.desktop"), "[Desktop Entry]\nType=Application\nName=Files\nName[de]=Dateien\nExec=true\n")
	t.Setenv("LANGUAGE", "")
	t.Setenv(posixlocale.AllEnv, "en_US.UTF-8")
	for lang, want := range map[string]string{"de_DE.UTF-8": "Dateien", "C.UTF-8": "Files"} {
		h := fakeHost(t, map[string]string{posixlocale.LangEnv: lang})
		entries, err := autostart{files: h.files, dirs: d, locales: h.entryLocales()}.read(nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := entryByID(t, entries, "files.desktop").name; got != want {
			t.Errorf("under LANG=%s the entry is named %q, want %q", lang, got, want)
		}
	}
}

func TestTurningASystemEntryOffWritesAHiddenUserCopyAndLeavesTheSystemOne(t *testing.T) {
	d, _ := autostartFixture(t)
	system := filepath.Join(d.system[0], "nm-applet.desktop")
	before := fileText(t, system)
	a := autostart{files: osFiles{}, dirs: d}
	entries, err := a.read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.set(entryByID(t, entries, "nm-applet.desktop"), false); err != nil {
		t.Fatal(err)
	}
	user := filepath.Join(d.user, "nm-applet.desktop")
	if got := fileText(t, user); got != before+"Hidden=true\n" {
		t.Fatalf("the user copy is %q", got)
	}
	if fileText(t, system) != before {
		t.Fatal("the system entry changed")
	}
	entries, _ = a.read(nil)
	nm := entryByID(t, entries, "nm-applet.desktop")
	if nm.enabled || nm.user != user {
		t.Fatalf("%+v", nm)
	}
	if err := a.set(nm, true); err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, user); got != before+"Hidden=false\n" {
		t.Fatalf("turned on again: %q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(d.user, ".*")); len(left) != 0 {
		t.Fatalf("a temporary file was left: %v", left)
	}
}

func TestAnAppIsAddedAsACopyAndOnlyYourOwnEntriesAreRemoved(t *testing.T) {
	d, root := autostartFixture(t)
	apps := filepath.Join(root, "applications")
	put(t, filepath.Join(apps, "org.example.Notes.desktop"), "[Desktop Entry]\nType=Application\nName=Notes\nExec=true\n")
	app, ok := desktopentry.LoadApp("org.example.Notes.desktop", filepath.Join(apps, "org.example.Notes.desktop"), nil)
	if !ok {
		t.Fatal("the fixture app does not load")
	}
	a := autostart{files: osFiles{}, dirs: d}
	if err := a.add(app); err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, filepath.Join(d.user, "org.example.Notes.desktop")); !strings.Contains(got, "Name=Notes") {
		t.Fatalf("%q", got)
	}
	entries, _ := a.read(nil)
	if err := a.remove(entryByID(t, entries, "nm-applet.desktop")); err == nil {
		t.Fatal("a system entry was removed")
	}
	if err := a.remove(entryByID(t, entries, "org.example.Notes.desktop")); err != nil {
		t.Fatal(err)
	}
	noFile(t, filepath.Join(d.user, "org.example.Notes.desktop"))
}

type fakeSystemd struct {
	mu      sync.Mutex
	calls   map[string]int
	enabled []string
	files   map[string]struct{ path, state string }
	wants   map[string][]string
}

func (f *fakeSystemd) count(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[name]++
}

func (f *fakeSystemd) seen() (map[string]int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.calls), slices.Clone(f.enabled)
}

func (f *fakeSystemd) LoadUnit(name string) (dbus.ObjectPath, *dbus.Error) {
	f.count("LoadUnit")
	return dbus.ObjectPath("/org/freedesktop/systemd1/unit/" + strings.NewReplacer(".", "_2e", "-", "_2d").Replace(name)), nil
}

func (f *fakeSystemd) ListUnitFilesByPatterns(_, patterns []string) ([]struct{ Path, State string }, *dbus.Error) {
	f.count("ListUnitFilesByPatterns")
	var out []struct{ Path, State string }
	for _, p := range patterns {
		if file, ok := f.files[p]; ok {
			out = append(out, struct{ Path, State string }{file.path, file.state})
		}
	}
	return out, nil
}

func (f *fakeSystemd) ListUnitsByNames(names []string) ([]systemd1.ListedUnit, *dbus.Error) {
	f.count("ListUnitsByNames")
	out := make([]systemd1.ListedUnit, 0, len(names))
	for _, n := range names {
		out = append(out, systemd1.ListedUnit{Name: n, Description: "the " + n, Load: "loaded", Active: "active", Sub: "running", Path: "/", JobPath: "/"})
	}
	return out, nil
}

func (f *fakeSystemd) EnableUnitFiles(files []string, _, _ bool) (bool, []struct{ Type, File, Dest string }, *dbus.Error) {
	f.count("EnableUnitFiles")
	f.mu.Lock()
	f.enabled = append(f.enabled, files...)
	f.mu.Unlock()
	return true, nil, nil
}

func (f *fakeSystemd) DisableUnitFiles(files []string, _ bool) ([]struct{ Type, File, Dest string }, *dbus.Error) {
	f.count("DisableUnitFiles")
	f.mu.Lock()
	f.enabled = slices.DeleteFunc(f.enabled, func(s string) bool { return slices.Contains(files, s) })
	f.mu.Unlock()
	return nil, nil
}

func (f *fakeSystemd) Reload() *dbus.Error {
	f.count("Reload")
	return nil
}

type fakeUnitProps struct {
	f    *fakeSystemd
	name string
}

func (p fakeUnitProps) Get(iface, prop string) (dbus.Variant, *dbus.Error) {
	p.f.count("Get " + p.name)
	if iface != systemd1.UnitInterface || prop != "Wants" {
		return dbus.Variant{}, dbus.MakeFailedError(os.ErrNotExist)
	}
	return dbus.MakeVariant(p.f.wants[p.name]), nil
}

func startFakeSystemd(t *testing.T) (*fakeSystemd, *dbus.Conn) {
	t.Helper()
	bus := dbustest.Start(t)
	service := bus.Conn(t)
	f := &fakeSystemd{
		calls: map[string]int{},
		wants: map[string][]string{
			"graphical-session.target": {"lys-shell.service", "syncthing.service", "graphical-session-pre.target"},
			"lys-wm-session.target":    {"lys-shell.service", "lys-polkit.service"},
		},
		files: map[string]struct{ path, state string }{
			"lys-shell.service":  {"/nix/store/abc-lys-shell/lib/systemd/user/lys-shell.service", "enabled"},
			"syncthing.service":  {"/home/me/.config/systemd/user/syncthing.service", "enabled"},
			"lys-polkit.service": {"/usr/lib/systemd/user/lys-polkit.service", "static"},
		},
	}
	if err := service.Export(f, systemd1.Path, systemd1.ManagerInterface); err != nil {
		t.Fatal(err)
	}
	for target := range f.wants {
		path, _ := f.LoadUnit(target)
		if err := service.Export(fakeUnitProps{f, target}, path, dbusx.PropertiesInterface); err != nil {
			t.Fatal(err)
		}
	}
	f.calls = map[string]int{}
	if reply, err := service.RequestName(systemd1.BusName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", systemd1.BusName, reply, err)
	}
	return f, bus.Conn(t)
}

func TestTheSessionsServicesComeFromOneListingOfTheirUnitFiles(t *testing.T) {
	f, conn := startFakeSystemd(t)
	m := systemdUser{conn: conn, resolve: func(p string) (string, error) { return p, nil }}
	ctx := t.Context()
	units, err := m.units(ctx)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(units))
	for i, u := range units {
		names[i] = u.name
	}
	if want := []string{"lys-polkit.service", "lys-shell.service", "syncthing.service"}; !slices.Equal(names, want) {
		t.Fatalf("%q, want %q", names, want)
	}
	if calls, _ := f.seen(); calls["ListUnitFilesByPatterns"] != 1 || calls["ListUnitsByNames"] != 1 {
		t.Fatalf("calls %v, want one ListUnitFilesByPatterns and one ListUnitsByNames", calls)
	}
	for name, switchable := range map[string]bool{"lys-shell.service": false, "syncthing.service": true, "lys-polkit.service": false} {
		u := units[slices.Index(names, name)]
		if u.switchable() != switchable || u.active != "active" {
			t.Errorf("%s: %+v switchable %v, want %v", name, u, u.switchable(), switchable)
		}
	}
	if !units[slices.Index(names, "lys-shell.service")].nix() {
		t.Error("a unit in the Nix store is not marked as Nix's")
	}
	if err := m.setEnabled(ctx, "syncthing.service", false); err != nil {
		t.Fatal(err)
	}
	if err := m.setEnabled(ctx, "syncthing.service", true); err != nil {
		t.Fatal(err)
	}
	if calls, enabled := f.seen(); calls["DisableUnitFiles"] != 1 || calls["EnableUnitFiles"] != 1 || calls["Reload"] != 2 || !slices.Equal(enabled, []string{"syncthing.service"}) {
		t.Fatalf("calls %v, enabled %v", calls, enabled)
	}
}

func fixedUserManager(m userManager) func() (userManager, func(), error) {
	return func() (userManager, func(), error) { return m, func() {}, nil }
}

type staticManager struct {
	units_  []userUnit
	toggled []string
}

func (m *staticManager) units(context.Context) ([]userUnit, error) { return m.units_, nil }

func (m *staticManager) setEnabled(_ context.Context, name string, on bool) error {
	m.toggled = append(m.toggled, name+map[bool]string{true: "+", false: "-"}[on])
	return nil
}

func TestTestsNeverReadTheHostsAutostartEntries(t *testing.T) {
	dirs, err := osHost().autostartDirs()
	if err != nil {
		t.Fatal(err)
	}
	read := map[string]int{}
	if _, err := (autostart{files: dirReads{newMemFiles(nil), read}, dirs: dirs}).read([]string{wmipc.Program}); err != nil {
		t.Fatal(err)
	}
	if len(read) == 0 {
		t.Fatal("no autostart directory was read")
	}
	home := os.Getenv("HOME")
	for dir := range read {
		if !strings.HasPrefix(dir, home+"/") && !strings.HasPrefix(dir, noHostDir+"/") {
			t.Errorf("a test reads the host's autostart directory %s", dir)
		}
	}
}

func TestALongLoginItemNameStaysInsideThePage(t *testing.T) {
	for _, scale := range []string{"1", "2"} {
		t.Run("scale "+scale, func(t *testing.T) {
			d, root := autostartFixture(t)
			put(t, filepath.Join(d.user, "long.desktop"), "[Desktop Entry]\nType=Application\nName="+strings.Repeat("x", 400)+"\nExec=true\n")
			t.Setenv(xdg.ConfigHomeEnv, filepath.Dir(d.user))
			t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "etc")+":"+filepath.Join(root, "vendor"))
			k := testKit(t, "styling:\n  scale: "+scale+"\n")
			k.userManager = fixedUserManager(&staticManager{})
			win := laidOutPageOf(k, loginItemsID, windowWidth)
			rows := treetest.WithClass(win.page, "login-item")
			if len(rows) == 0 {
				t.Fatal("the page laid out no login item")
			}
			inside := func(x widget.Widget) {
				t.Helper()
				if b := x.(widget.Boundser).Bounds(); b.X+b.W > windowWidth {
					t.Errorf("%T at %v reaches past the %dpx window", x, b, windowWidth)
				}
			}
			for _, row := range rows {
				inside(row)
			}
			for _, sw := range treetest.All[*widget.Switch](win.page) {
				inside(sw)
			}
		})
	}
}

func TestTabReachesEveryLoginItemSwitch(t *testing.T) {
	d, root := autostartFixture(t)
	t.Setenv(xdg.ConfigHomeEnv, filepath.Dir(d.user))
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "etc")+":"+filepath.Join(root, "vendor"))
	manager := &staticManager{units_: []userUnit{
		{name: "syncthing.service", active: "active", fileState: "enabled", path: "/home/me/.config/systemd/user/syncthing.service"},
		{name: "lys-shell.service", active: "active", fileState: "enabled", path: "/nix/store/x/lys-shell.service"},
	}}
	k := testKit(t, "")
	k.userManager = fixedUserManager(manager)
	cfg := k.store.svc.Config()
	w := newWindow(k, cfg, func(_ time.Duration, fn func()) { fn() })
	w.stack.SetTransition(widget.StackNone, 0)
	apptheme.New(cfg).Attach(w.root)
	w.show(loginItemsID)
	w.root.Arrange(render.Rect{W: 1400, H: 6000})
	switches := treetest.All[*widget.Switch](w.page)
	if len(switches) != 6 {
		t.Fatalf("%d switches, want one per app (5) and one for the user's own service", len(switches))
	}
	router := &widget.Router{Root: w.root}
	if err := router.SetFocus(w.search); err != nil {
		t.Fatal(err)
	}
	visited := map[widget.Widget]bool{}
	for range maxTabStops {
		router.FocusNext()
		if router.Focused() == widget.Widget(w.search) {
			break
		}
		visited[router.Focused()] = true
	}
	for _, sw := range switches {
		if !visited[sw] {
			t.Errorf("the switch %q is out of Tab's reach", sw.AccessibleName())
		}
	}
	syncthing := switches[slices.IndexFunc(switches, func(s *widget.Switch) bool { return s.AccessibleName() == "syncthing.service" })]
	syncthing.Toggle()
	if !slices.Equal(manager.toggled, []string{"syncthing.service-"}) {
		t.Fatalf("toggled %v", manager.toggled)
	}
}

func TestTheAddAppPickerOffersShownAppsAndAddsThePickedOne(t *testing.T) {
	d, root := autostartFixture(t)
	t.Setenv(xdg.ConfigHomeEnv, filepath.Dir(d.user))
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "etc")+":"+filepath.Join(root, "vendor"))
	t.Setenv(xdg.DataHomeEnv, root)
	t.Setenv(xdg.DataDirsEnv, filepath.Join(root, "none"))
	put(t, filepath.Join(root, "applications", "org.example.Notes.desktop"), "[Desktop Entry]\nType=Application\nName=Notes\nExec=true\nIcon=notes\n")
	put(t, filepath.Join(root, "applications", "secret.desktop"), "[Desktop Entry]\nType=Application\nName=Secret\nExec=true\nNoDisplay=true\n")
	k := testKit(t, "")
	k.userManager = fixedUserManager(&staticManager{})
	f := &fakePickers{}
	k.pickers = f
	footer := loginItemsLead(k)
	treetest.Button(t, footer, "Add app…").ClickAt(widget.Point{})
	if f.content == nil {
		t.Fatal("Add app opened no picker")
	}
	flow := treetest.First[*widget.FlowBox](t, f.content)
	if got := shownLabels(flow); !slices.Equal(got, []string{"Notes"}) {
		t.Fatalf("offered %q, want the shown app alone", got)
	}
	if got := treetest.First[*widget.Icon](t, flow).Name(); got != "notes" {
		t.Fatalf("the offered app shows icon %q", got)
	}
	flow.OnActivate(0)
	if got := fileText(t, filepath.Join(d.user, "org.example.Notes.desktop")); !strings.Contains(got, "Name=Notes") {
		t.Fatalf("picking Notes wrote %q", got)
	}
	noFile(t, filepath.Join(d.user, "secret.desktop"))
}

func TestTheAutostartDirectoriesAreAbsoluteOrAnError(t *testing.T) {
	for _, c := range []struct {
		name   string
		env    map[string]string
		user   string
		system []string
	}{
		{"the config home and dirs", map[string]string{xdg.ConfigHomeEnv: "/cfg", "HOME": "/home/me", xdg.ConfigDirsEnv: "/a:relative::/b"}, "/cfg/autostart", []string{"/a/autostart", "/b/autostart"}},
		{"the home alone", map[string]string{"HOME": "/home/me"}, "/home/me/.config/autostart", []string{"/etc/xdg/autostart"}},
		{"a relative config home", map[string]string{xdg.ConfigHomeEnv: "cfg", "HOME": "/home/me", xdg.ConfigDirsEnv: "relative"}, "/home/me/.config/autostart", []string{"/etc/xdg/autostart"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, err := fakeHost(t, c.env).autostartDirs()
			if err != nil {
				t.Fatal(err)
			}
			if d.user != c.user || !slices.Equal(d.system, c.system) {
				t.Fatalf("%+v, want the user's %s and the system's %q", d, c.user, c.system)
			}
		})
	}
	for name, env := range map[string]map[string]string{
		"nothing set":     {xdg.ConfigDirsEnv: "/etc/xdg"},
		"a relative home": {xdg.ConfigHomeEnv: "cfg", "HOME": "me"},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := fakeHost(t, env).autostartDirs()
			if !errors.Is(err, errNoConfigHome) || !strings.Contains(err.Error(), "autostart") {
				t.Fatalf("%+v, %v: want an error naming the autostart directory and both variables", d, err)
			}
		})
	}
}

func TestWithoutAHomeTheLoginAppsSayWhyAndReadNoRelativeDirectory(t *testing.T) {
	cwd := t.TempDir()
	put(t, filepath.Join(cwd, ".config", "autostart", "stray.desktop"), "[Desktop Entry]\nType=Application\nName=Stray\nExec=true\n")
	t.Chdir(cwd)
	k := testKit(t, "")
	k.userManager = fixedUserManager(&staticManager{})
	t.Setenv(xdg.ConfigHomeEnv, "")
	t.Setenv("HOME", "")
	footer := loginItemsLead(k)
	if labels := treetest.Labels(footer); !slices.ContainsFunc(labels, func(text string) bool { return strings.Contains(text, errNoConfigHome.Error()) }) {
		t.Fatalf("the page shows %q, not why it has no autostart directory", labels)
	}
	if rows := treetest.WithClass(footer, "login-item"); len(rows) != 0 {
		t.Fatalf("%d login items listed from a directory relative to the working directory", len(rows))
	}
	for _, b := range treetest.All[*widget.Button](footer) {
		if b.AccessibleName() == "Add app…" {
			t.Fatal("Add app is offered with no autostart directory to add to")
		}
	}
}

// heldLoginPage is the login items page over a kit whose work off the
// loop waits for the returned run, so a test releases the page first.
func heldLoginPage(t *testing.T) (*settingsPage, func()) {
	t.Helper()
	d, root := autostartFixture(t)
	t.Setenv(xdg.ConfigHomeEnv, filepath.Dir(d.user))
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "etc")+":"+filepath.Join(root, "vendor"))
	k := testKit(t, "")
	k.userManager = fixedUserManager(&staticManager{})
	run := holdAsync(k)
	return buildPage(k, loginItemsPage(nil)), run
}

func TestTheLoginPageListsNothingOnceItIsReleasedBeforeItsEntriesAreRead(t *testing.T) {
	page, run := heldLoginPage(t)
	page.close()
	run()
	if rows := treetest.WithClass(page, "login-item"); len(rows) != 0 {
		t.Fatalf("the released page listed %d login items", len(rows))
	}
}

func TestTheLoginPageListsItsEntriesWhenTheyAreReadWhileItIsOpen(t *testing.T) {
	page, run := heldLoginPage(t)
	t.Cleanup(page.close)
	run()
	if rows := treetest.WithClass(page, "login-item"); len(rows) == 0 {
		t.Fatal("the open page listed no login items")
	}
}

func TestANixUnitShowsALockAndTheCommandsFoldAwayAfterTheApps(t *testing.T) {
	d, root := autostartFixture(t)
	t.Setenv(xdg.ConfigHomeEnv, filepath.Dir(d.user))
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "etc")+":"+filepath.Join(root, "vendor"))
	manager := &staticManager{units_: []userUnit{
		{name: "syncthing.service", active: "active", fileState: "enabled", path: "/home/me/.config/systemd/user/syncthing.service"},
		{name: "lys-shell.service", active: "active", fileState: "enabled", path: "/nix/store/x/lys-shell.service"},
	}}
	k := testKit(t, "")
	k.userManager = fixedUserManager(manager)
	page := buildPage(k, loginItemsPage(nil))
	t.Cleanup(page.close)
	managed := locale.T().Get("settings-login-services-nix")
	var locks []*widget.Icon
	for _, ic := range treetest.All[*widget.Icon](page) {
		if ic.Name() == symbolic.Lock {
			locks = append(locks, ic)
		}
	}
	if len(locks) != 1 || locks[0].AccessibleName() != managed {
		t.Fatalf("%d locks for one Nix unit among two", len(locks))
	}
	for _, label := range treetest.Labels(page) {
		if strings.Contains(label, managed) {
			t.Errorf("the Nix note is still text in a row: %q", label)
		}
	}
	if len(page.advanced) != 1 || page.advanced[0].group.Visible() {
		t.Fatalf("the lys-wm commands are not folded away behind Advanced")
	}
	labels := treetest.Labels(page)
	apps := slices.Index(labels, locale.T().Get("settings-section-login-apps"))
	commands := slices.Index(labels, locale.T().Get("settings-section-login-commands"))
	if apps < 0 || commands < 0 || apps > commands {
		t.Errorf("open at login is at %d, the commands at %d", apps, commands)
	}
}

func TestAServiceThatFailedAtLoginSaysSo(t *testing.T) {
	d, root := autostartFixture(t)
	t.Setenv(xdg.ConfigHomeEnv, filepath.Dir(d.user))
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "etc")+":"+filepath.Join(root, "vendor"))
	manager := &staticManager{units_: []userUnit{
		{name: "syncthing.service", description: "Syncthing", active: "failed", fileState: "enabled", path: "/home/me/.config/systemd/user/syncthing.service"},
		{name: "mpd.service", description: "Music Player Daemon", active: "active", fileState: "enabled", path: "/home/me/.config/systemd/user/mpd.service"},
	}}
	k := testKit(t, "")
	k.userManager = fixedUserManager(manager)
	cfg := k.store.svc.Config()
	w := newWindow(k, cfg, func(_ time.Duration, fn func()) { fn() })
	w.show(loginItemsID)
	failed := locale.T().Get("settings-login-services-failed")
	var badges []string
	for _, b := range treetest.All[*widget.Badge](w.page) {
		if b.Text() == failed {
			badges = append(badges, b.Text())
		}
	}
	if len(badges) != 1 {
		t.Fatalf("%d failed badges, want one for syncthing alone", len(badges))
	}
	var details []string
	for _, l := range treetest.All[*widget.Label](w.page) {
		details = append(details, i18n.Unisolated(l.Text()))
	}
	if !slices.Contains(details, "syncthing.service · Failed, on at login") || !slices.Contains(details, "mpd.service · Running, on at login") {
		t.Fatalf("the services read %q", details)
	}
}

func TestAUnitsStateIsOneOfFourStatuses(t *testing.T) {
	for active, want := range map[string]unitStatus{
		"active": unitRunning, "activating": unitChanging, "deactivating": unitChanging, "reloading": unitChanging,
		"failed": unitFailed, "inactive": unitStopped, "maintenance": unitStopped, "": unitStopped,
	} {
		if got := (userUnit{active: active}).status(); got != want {
			t.Errorf("%q is status %d, want %d", active, got, want)
		}
	}
	th := widget.Current()
	colors := map[render.Color]unitStatus{}
	for _, s := range []unitStatus{unitStopped, unitRunning, unitChanging, unitFailed} {
		if other, ok := colors[s.color(th)]; ok {
			t.Errorf("statuses %d and %d share a color", other, s)
		}
		colors[s.color(th)] = s
	}
}

func servicesPage(t *testing.T, units []userUnit) (widget.Widget, *widget.SearchEntry) {
	t.Helper()
	d, root := autostartFixture(t)
	t.Setenv(xdg.ConfigHomeEnv, filepath.Dir(d.user))
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "etc")+":"+filepath.Join(root, "vendor"))
	k := testKit(t, "")
	k.userManager = fixedUserManager(&staticManager{units_: units})
	content := loginItemsLead(k)
	return content, treetest.First[*widget.SearchEntry](t, content)
}

func serviceNames(root widget.Widget) []string {
	var out []string
	for _, row := range treetest.WithClass(root, "login-item") {
		if dots := treetest.WithClass(row, "login-item-status"); len(dots) == 1 {
			out = append(out, treetest.Labels(row)[0]+"="+dots[0].(*widget.DrawingArea).AccessibleName())
		}
	}
	return out
}

func TestEachServiceShowsAStatusDotAndTheFilterNarrowsThemByNameOrDescription(t *testing.T) {
	page, filter := servicesPage(t, []userUnit{
		{name: "mpd.service", description: "Music Player Daemon", active: "active", fileState: "enabled"},
		{name: "syncthing.service", description: "Syncthing", active: "failed", fileState: "enabled"},
		{name: "pipewire.service", description: "PipeWire Multimedia Service", active: "inactive", fileState: "static"},
	})
	running, failed, stopped := locale.T().Get("settings-login-services-status", i18n.Str("active", "active")), locale.T().Get("settings-login-services-status", i18n.Str("active", "failed")), locale.T().Get("settings-login-services-status", i18n.Str("active", "inactive"))
	if got := serviceNames(page); !slices.Equal(got, []string{"Music Player Daemon=" + running, "Syncthing=" + failed, "PipeWire Multimedia Service=" + stopped}) {
		t.Fatalf("the services read %q", got)
	}
	if !mustPartAt[*loginItems](page).filterRow.root.Visible() {
		t.Fatal("the filter is hidden with three services")
	}
	searchFor(t, filter, "SYNC")
	if got := serviceNames(page); !slices.Equal(got, []string{"Syncthing=" + failed}) {
		t.Fatalf("filtering by description shows %q", got)
	}
	searchFor(t, filter, "mpd.service")
	if got := serviceNames(page); !slices.Equal(got, []string{"Music Player Daemon=" + running}) {
		t.Fatalf("filtering by unit name shows %q", got)
	}
	searchFor(t, filter, "bluetooth")
	if got := serviceNames(page); len(got) != 0 || !slices.Contains(treetest.Labels(page), locale.T().Get("settings-login-services-no-match")) {
		t.Fatalf("a filter matching nothing shows %q and says %q", got, treetest.Labels(page))
	}
}

func TestWithoutServicesThereIsNothingToFilter(t *testing.T) {
	page, _ := servicesPage(t, nil)
	if mustPartAt[*loginItems](page).filterRow.root.Visible() {
		t.Error("the filter shows with no service")
	}
	if !slices.Contains(treetest.Labels(page), locale.T().Get("settings-login-services-none")) {
		t.Errorf("no service reads %q", treetest.Labels(page))
	}
}

// Removing a login item deletes its file, so it asks first: cancelling
// keeps the file, confirming deletes it; without a window it deletes
// nothing and says why.
func TestRemovingALoginItemAsksBeforeDeletingItsFile(t *testing.T) {
	d, root := autostartFixture(t)
	t.Setenv(xdg.ConfigHomeEnv, filepath.Dir(d.user))
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "etc")+":"+filepath.Join(root, "vendor"))
	t.Setenv(xdg.DataHomeEnv, root)
	t.Setenv(xdg.DataDirsEnv, filepath.Join(root, "none"))
	file := filepath.Join(d.user, "syncthing.desktop")
	k := testKit(t, "")
	k.userManager = fixedUserManager(&staticManager{})
	footer := loginItemsLead(k)
	remove := func() *widget.Button {
		for _, b := range treetest.All[*widget.Button](footer) {
			if b.TooltipText() == locale.T().Get("settings-login-apps-remove") {
				return b
			}
		}
		t.Fatal("no removable login item")
		return nil
	}

	remove().OnClick()
	if _, err := os.Stat(file); err != nil || !slices.ContainsFunc(treetest.Labels(footer), func(l string) bool { return strings.Contains(l, errNoWindow.Error()) }) {
		t.Fatalf("without a window: %v, the page reads %q", err, treetest.Labels(footer))
	}

	pickers := &fakePickers{}
	k.pickers = pickers
	remove().OnClick()
	if len(pickers.dialogs) != 1 || pickers.dialogs[0].Title != locale.T().Get("settings-login-apps-delete-title", i18n.Str("name", "syncthing")) {
		t.Fatalf("Remove asked %+v", pickers.dialogs)
	}
	pickers.respond(app.ResponseCancel)
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("cancelling deleted the file: %v", err)
	}
	pickers.respond(responseConfirm)
	noFile(t, file)
}

// Login Items said its apps list was empty in a card state, a large
// icon over a line, with Add app on a row of its own, while its commands
// list said so in a list's end. An empty apps list ends as every list
// does: its empty line, then its end leading with Add app.
func TestAnEmptyLoginAppsListEndsAsEveryListDoes(t *testing.T) {
	empty := t.TempDir()
	t.Setenv(xdg.ConfigHomeEnv, empty)
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(empty, "none"))
	win := laidOutPage(t, "", loginItemsID, windowWidth)
	l := firstPart[*loginItems](t, win.page)
	if shown(l.appsState.widget()) {
		t.Errorf("the empty apps list shows a card state reading %q", shownTexts(l.appsState.widget()))
	}
	note := treetest.LabelReading(t, l.apps, locale.T().Get("settings-login-apps-none"))
	if !shown(note) || !note.HasClass("list-empty") {
		t.Errorf("the empty apps list's line is shown %v, a list's empty line %v", shown(note), note.HasClass("list-empty"))
	}
	ends := treetest.WithClass(l.apps, "list-end")
	if len(ends) != 1 || !isListAdd(ends[0].(*widget.Box).Children()[0]) || boundsOf(ends[0]).Y <= note.Bounds().Y {
		t.Errorf("the apps list has %d ends, want one under its empty line leading with Add app", len(ends))
	}
}
