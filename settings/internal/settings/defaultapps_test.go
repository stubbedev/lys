package settings

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/portalrequest"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// fakeChoices is the permission store's OpenURI table: what the
// portal remembers, by content type then requester; fail fails every
// write.
type fakeChoices struct {
	mu      sync.Mutex
	entries map[string]map[string][]string
	fail    bool
}

func (f *fakeChoices) Lookup(table, id string) (map[string][]string, dbus.Variant, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	perms, ok := f.entries[id]
	if table != string(permissions.UsedApps) || !ok {
		return nil, dbus.Variant{}, dbus.NewError(portalrequest.NameNotFound, []any{"no entry " + id})
	}
	return maps.Clone(perms), dbus.MakeVariant(map[string]dbus.Variant{}), nil
}

func (f *fakeChoices) SetPermission(table string, _ bool, id, app string, perms []string) *dbus.Error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return dbusx.Failed("the store is read-only")
	}
	if f.entries[id] == nil {
		f.entries[id] = map[string][]string{}
	}
	f.entries[id][app] = perms
	return nil
}

func (f *fakeChoices) DeletePermission(table, id, app string) *dbus.Error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return dbusx.Failed("the store is read-only")
	}
	delete(f.entries[id], app)
	return nil
}

func (f *fakeChoices) remembered(contentType string) map[string][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.entries[contentType])
}

// defaultAppsFixture is a user with Firefox, Chromium and Evince, a
// mimeapps.list of their own, and a session bus whose permission store
// remembers no choice yet.
func defaultAppsFixture(t *testing.T) (config string, choices *fakeChoices) {
	t.Helper()
	bus := dbustest.Start(t)
	choices = &fakeChoices{entries: map[string]map[string][]string{}}
	if _, err := dbusx.Serve(bus.Conn(t), dbusx.Service{Name: permissions.StoreName, Path: permissions.StorePath, Interface: permissions.StoreIface, Methods: choices}); err != nil {
		t.Fatal(err)
	}
	bus.UseAsSessionBus(t)
	root := t.TempDir()
	data, config := filepath.Join(root, "data"), filepath.Join(root, "config")
	app := func(id, name, mimes string) {
		put(t, filepath.Join(data, "applications", id), "[Desktop Entry]\nType=Application\nName="+name+"\nExec=true\nIcon="+name+"\nMimeType="+mimes+"\n")
	}
	app("firefox.desktop", "Firefox", "x-scheme-handler/http;x-scheme-handler/https;text/html;")
	app("chromium.desktop", "Chromium", "x-scheme-handler/http;x-scheme-handler/https;text/html;image/png;")
	app("evince.desktop", "Evince", "application/pdf;")
	put(t, filepath.Join(config, "mimeapps.list"), "# mine\n[Added Associations]\nimage/png=chromium.desktop;\n\n[Default Applications]\nx-scheme-handler/https=firefox.desktop;\n")
	t.Setenv(xdg.DataHomeEnv, data)
	t.Setenv(xdg.DataDirsEnv, filepath.Join(root, "none"))
	t.Setenv(xdg.ConfigHomeEnv, config)
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "none"))
	t.Setenv(xdg.CurrentDesktopEnv, wmipc.Program)
	return config, choices
}

func named[W any](root widget.Widget, want string, name func(W) string) (W, bool) {
	for _, w := range partsIn[W](root) {
		if name(w) == want {
			return w, true
		}
	}
	var zero W
	return zero, false
}

func mustNamed[W any](t testing.TB, root widget.Widget, kind, want string, name func(W) string) W {
	t.Helper()
	w, ok := named(root, want, name)
	if !ok {
		t.Fatalf("no %s %q", kind, want)
	}
	return w
}

func dropdownName(d *widget.Dropdown) string { return d.AccessibleName() }

func tileName(tile *appTile) string { return tile.button.AccessibleName() }

func buttonName(b *widget.Button) string { return b.AccessibleName() }

func dropdownNamed(t testing.TB, root widget.Widget, name string) *widget.Dropdown {
	t.Helper()
	return mustNamed(t, root, "dropdown", name, dropdownName)
}

func tileNamed(t testing.TB, root widget.Widget, name string) *appTile {
	t.Helper()
	return mustNamed(t, root, "app tile", name, tileName)
}

func defaultResetName(title string) string {
	return locale.T().Get("settings-default-reset-named", i18n.Str("name", title))
}

// shownButtonName is the name of a button that shows, "" for a hidden one.
func shownButtonName(b *widget.Button) string {
	if !b.Visible() {
		return ""
	}
	return buttonName(b)
}

func hasDefaultResetButton(root widget.Widget, title string) bool {
	_, ok := named(root, defaultResetName(title), shownButtonName)
	return ok
}

func defaultResetButton(t testing.TB, root widget.Widget, title string) *widget.Button {
	t.Helper()
	return mustNamed(t, root, "reset button", defaultResetName(title), shownButtonName)
}

func pickFromTile(t *testing.T, w *window, f *fakePickers, title, app string) []string {
	t.Helper()
	tileNamed(t, w.page, title).button.OnClick()
	if f.content == nil {
		t.Fatalf("the %s tile opened no picker", title)
	}
	flow := treetest.First[*widget.FlowBox](t, f.content)
	offered := shownLabels(flow)
	if app != "" {
		i := slices.Index(offered, app)
		if i < 0 {
			t.Fatalf("the %s picker offers %q, not %q", title, offered, app)
		}
		flow.OnActivate(i)
	}
	f.content = nil
	return offered
}

func TestPickingABrowserWritesItsThreeKeysAtOnceFromOneScan(t *testing.T) {
	config, _ := defaultAppsFixture(t)
	scans := 0
	k := testKit(t, "")
	k.scanApps = func(dirs, locales []string) []desktopentry.App { scans++; return desktopentry.AllApps(dirs, locales) }
	recorded := &recordedDefaults{defaultsWriter: k.defaults}
	k.defaults = recorded
	w, f := defaultAppsWindowOf(k)
	if scans != 1 {
		t.Fatalf("%d scans of the applications for one page, want one", scans)
	}
	mixed := locale.T().Get("settings-default-mixed")
	if got := tileNamed(t, w.page, "Web browser").app.Text(); got != mixed {
		t.Fatalf("the web browser tile reads %q, want Mixed: https opens Firefox, http Chromium", got)
	}
	if got := tileNamed(t, w.page, "PDF documents").app.Text(); got != "Evince" {
		t.Fatalf("the only PDF viewer is not shown as the default: %q", got)
	}
	if offered := pickFromTile(t, w, f, "Web browser", "Chromium"); !slices.Equal(offered, []string{"Chromium", "Firefox"}) {
		t.Fatalf("the web browser picker offered %q", offered)
	}
	if len(recorded.writes) != 1 || !slices.Equal(recorded.writes[0], []string{"x-scheme-handler/https", "x-scheme-handler/http", mediatype.HTML}) {
		t.Fatalf("writes %v, want the three browser types in one", recorded.writes)
	}
	got := fileText(t, filepath.Join(config, "mimeapps.list"))
	if !strings.HasPrefix(got, "# mine\n[Added Associations]\nimage/png=chromium.desktop;\n") {
		t.Fatalf("the rest of the file changed: %q", got)
	}
	written := opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	for _, mimeType := range []string{"x-scheme-handler/http", "x-scheme-handler/https", mediatype.HTML} {
		if a, ok := written.Default(mimeType); !ok || a.ID != "chromium.desktop" {
			t.Errorf("%s resolves to %q, want chromium.desktop", mimeType, a.ID)
		}
	}
	if scans != 1 {
		t.Fatalf("a pick rescanned the applications: %d scans", scans)
	}
	if got := tileNamed(t, w.page, "Web browser").app.Text(); got != "Chromium" {
		t.Fatalf("after the pick the web browser tile reads %q, want Chromium", got)
	}
	if tile := tileNamed(t, w.page, "Email"); widget.IsEnabled(tile.button) || tile.app.Text() != locale.T().Get("settings-default-none") {
		t.Errorf("a category no app opens reads %q, enabled %v", tile.app.Text(), widget.IsEnabled(tile.button))
	}
	filter := treetest.First[*widget.SearchEntry](t, w.page)
	searchFor(t, filter, "pdf")
	var types []string
	for _, dd := range treetest.All[*widget.Dropdown](w.page) {
		if strings.Contains(dd.AccessibleName(), "/") {
			types = append(types, dd.AccessibleName())
		}
	}
	if !slices.Equal(types, []string{mediatype.PDF}) {
		t.Fatalf("the pdf filter shows the types %q", types)
	}
}

func TestTheTerminalIsATileWritingTheLaunchersTerminal(t *testing.T) {
	defaultAppsFixture(t)
	data := os.Getenv(xdg.DataHomeEnv)
	bin := t.TempDir()
	for _, program := range []string{"foot", "footclient"} {
		put(t, filepath.Join(bin, program), "")
		if err := os.Chmod(filepath.Join(bin, program), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	put(t, filepath.Join(data, "applications", "foot.desktop"), "[Desktop Entry]\nType=Application\nName=Foot\nExec=foot --server\nIcon=foot\nCategories=System;TerminalEmulator;\n")
	put(t, filepath.Join(data, "applications", "footclient.desktop"), "[Desktop Entry]\nType=Application\nName=Foot Client\nExec=footclient\nNoDisplay=true\nCategories=System;TerminalEmulator;\n")
	w, f := defaultAppsWindow(t, "")
	tr := locale.T()
	terminal := tr.Get("settings-default-terminal")
	if got := tileNamed(t, w.page, terminal).app.Text(); got != tr.Get("settings-default-terminal-auto") {
		t.Fatalf("an unset terminal reads %q", got)
	}
	if hasDefaultResetButton(w.page, terminal) {
		t.Fatal("the automatic terminal offers a reset")
	}
	if offered := pickFromTile(t, w, f, terminal, "Foot"); !slices.Equal(offered, []string{"Foot"}) {
		t.Fatalf("the terminal picker offered %q: a hidden or non-terminal app is on offer", offered)
	}
	if v := w.k.store.value(terminalPath); v != "foot" {
		t.Fatalf("picking Foot stored %v", v)
	}
	if got := tileNamed(t, w.page, terminal).app.Text(); got != "Foot" {
		t.Fatalf("after the pick the terminal reads %q", got)
	}
	defaultResetButton(t, w.page, terminal).OnClick()
	if v := w.k.store.value(terminalPath); v != "" {
		t.Fatalf("resetting the terminal left %v", v)
	}
	wmOnly := testKit(t, "")
	wmOnly.parts = parts{wm: true}
	for _, tile := range partsIn[*appTile](defaultAppsFooter(wmOnly)) {
		if tile.button.AccessibleName() == terminal {
			t.Error("without lys-shell Default Apps offers lys-shell's terminal")
		}
	}
	other, _ := defaultAppsWindow(t, "launcher:\n  terminal: wezterm\n")
	if got := tileNamed(t, other.page, terminal).app.Text(); got != "wezterm" {
		t.Errorf("a terminal no app declares reads %q, want its command", got)
	}
}

type recordedDefaults struct {
	defaultsWriter
	writes [][]string
}

func (r *recordedDefaults) setDefaults(res opener.Resolver, id string, types []string) error {
	r.writes = append(r.writes, types)
	return r.defaultsWriter.setDefaults(res, id, types)
}

type refusedResets struct{ defaultsWriter }

func (refusedResets) resetDefaults(opener.Resolver, []string) error {
	return errors.New("the list is read-only")
}

func defaultAppsWindow(t *testing.T, config string) (*window, *fakePickers) {
	t.Helper()
	return defaultAppsWindowOf(testKit(t, config))
}

func defaultAppsWindowOf(k *kit) (*window, *fakePickers) {
	f := &fakePickers{}
	k.pickers = f
	w := newWindow(k, k.store.svc.Config(), func(_ time.Duration, fn func()) { fn() })
	w.stack.SetTransition(widget.StackNone, 0)
	w.show(defaultAppsID)
	w.root.Arrange(render.Rect{W: 1400, H: 6000})
	return w, f
}

func TestResetGivesACategoryBackToTheSystemDefault(t *testing.T) {
	config, _ := defaultAppsFixture(t)
	w, _ := defaultAppsWindow(t, "")
	if hasDefaultResetButton(w.page, "PDF documents") {
		t.Fatal("a category the user never chose for offers a reset")
	}
	defaultResetButton(t, w.page, "Web browser").OnClick()
	got := fileText(t, filepath.Join(config, "mimeapps.list"))
	if strings.Contains(got, "x-scheme-handler/https") || !strings.Contains(got, "image/png=chromium.desktop;") {
		t.Fatalf("after the reset the user's list reads %q", got)
	}
	if hasDefaultResetButton(w.page, "Web browser") {
		t.Error("the reset category still offers a reset")
	}
	if got := tileNamed(t, w.page, "Web browser").app.Text(); got != "Chromium" {
		t.Errorf("after the reset the web browser reads %q, want the first that declares the types", got)
	}
}

func TestAResetThatFailsIsSaid(t *testing.T) {
	defaultAppsFixture(t)
	k := testKit(t, "")
	k.defaults = refusedResets{k.defaults}
	w, _ := defaultAppsWindowOf(k)
	defaultResetButton(t, w.page, "Web browser").OnClick()
	if labels := strings.Join(treetest.Labels(w.page), "|"); !strings.Contains(labels, "the list is read-only") {
		t.Fatalf("a failed reset left the page reading %q", labels)
	}
	if !hasDefaultResetButton(w.page, "Web browser") {
		t.Error("a failed reset took the reset away")
	}
}

func TestAMalformedUserListIsSaidAndOffersNoReset(t *testing.T) {
	config, _ := defaultAppsFixture(t)
	put(t, filepath.Join(config, "mimeapps.list"), "x-scheme-handler/https=firefox.desktop;\n")
	w, _ := defaultAppsWindow(t, "")
	if labels := strings.Join(treetest.Labels(w.page), "|"); !strings.Contains(labels, "mimeapps.list") {
		t.Fatalf("a malformed list left the page reading %q", labels)
	}
	if hasDefaultResetButton(w.page, "Web browser") {
		t.Error("a malformed list offers a reset")
	}
}

// A type's picker offers the apps associated with it: one the lists
// add though it declares nothing, and not one they remove.
func TestAPickerOffersTheAppsTheListsAssociate(t *testing.T) {
	config, _ := defaultAppsFixture(t)
	data := os.Getenv(xdg.DataHomeEnv)
	put(t, filepath.Join(data, "applications", "okular.desktop"), "[Desktop Entry]\nType=Application\nName=Okular\nExec=true\n")
	put(t, filepath.Join(config, "mimeapps.list"), "[Added Associations]\napplication/pdf=okular.desktop;\n[Removed Associations]\napplication/pdf=evince.desktop;\n")
	ix := indexApps(desktopentry.AllApps, xdg.OS, nil, mime.Load(xdg.OS.DataSearchPath()))
	var got []string
	for _, a := range ix.candidates([]string{mediatype.PDF}) {
		got = append(got, a.ID)
	}
	if !slices.Equal(got, []string{"okular.desktop"}) {
		t.Errorf("the PDF picker offers %q, want the added okular alone", got)
	}
	if got := ix.current(mediatype.PDF); got != "okular.desktop" {
		t.Errorf("PDFs open with %q, want the added association", got)
	}
}

func TestAFileTypeReadsAsItsDescription(t *testing.T) {
	defaultAppsFixture(t)
	data := os.Getenv(xdg.DataHomeEnv)
	put(t, filepath.Join(data, "mime", "application", "pdf.xml"), `<mime-type type="application/pdf"><comment>PDF document</comment><comment xml:lang="zz">ZZ</comment></mime-type>`)
	ix := indexApps(desktopentry.AllApps, xdg.OS, nil, mime.Load(xdg.OS.DataSearchPath()))
	if got := ix.names[mediatype.PDF]; got != "PDF document" {
		t.Fatalf("application/pdf reads %q", got)
	}
	if got := ix.names[mediatype.PNG]; got != mediatype.PNG {
		t.Errorf("an undescribed type reads %q, want its own name", got)
	}
}

type fatalRecorder struct {
	testing.TB
	fatal string
}

func (r *fatalRecorder) Helper() {}

func (r *fatalRecorder) Fatalf(format string, args ...any) {
	r.fatal = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func fatalOf(t *testing.T, look func(testing.TB)) (fatal string, panicked any) {
	t.Helper()
	r := &fatalRecorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { panicked = recover() }()
		look(r)
	}()
	<-done
	return r.fatal, panicked
}

func TestALookupThatMissesFailsNamingWhatIsMissing(t *testing.T) {
	defaultAppsFixture(t)
	w, _ := defaultAppsWindow(t, "")
	for _, c := range []struct {
		want string
		look func(testing.TB)
	}{
		{`no app tile "Fax"`, func(tb testing.TB) { tileNamed(tb, w.page, "Fax").button.OnClick() }},
		{`no dropdown "Fax"`, func(tb testing.TB) { dropdownNamed(tb, w.page, "Fax").SetSelected(0) }},
		{fmt.Sprintf("no reset button %q", defaultResetName("PDF documents")), func(tb testing.TB) { defaultResetButton(tb, w.page, "PDF documents").OnClick() }},
		{"", func(tb testing.TB) { tileNamed(tb, w.page, "Web browser") }},
		{"", func(tb testing.TB) { defaultResetButton(tb, w.page, "Web browser") }},
	} {
		fatal, panicked := fatalOf(t, c.look)
		if panicked != nil {
			t.Errorf("a lookup panicked with %v, want the failure %q", panicked, c.want)
		}
		if fatal != c.want {
			t.Errorf("a lookup failed with %q, want %q", fatal, c.want)
		}
	}
}

func TestTheDefaultAppsPageTurnsRemovableDriveMountingOffAndOn(t *testing.T) {
	k := testKit(t, "")
	sw := automountToggle(t, k)
	if !sw.root.On() {
		t.Fatal("the removable drives switch starts off, want on as drives.automount is by default")
	}
	sw.root.Toggle()
	if got := k.store.value("drives.automount"); got != false {
		t.Fatalf("turning the switch off stored %v, want false", got)
	}
	sw.root.Toggle()
	if got := k.store.value("drives.automount"); got != true {
		t.Errorf("turning the switch on again stored %v, want true", got)
	}
}

func TestTheRemovableDrivesSwitchReadsAnAutomountTurnedOff(t *testing.T) {
	k := testKit(t, "drives:\n  automount: false\n")
	if automountToggle(t, k).root.On() {
		t.Error("the removable drives switch is on with drives.automount: false")
	}
}

func automountToggle(t *testing.T, k *kit) *toggle {
	t.Helper()
	ctl := fieldControl(k, k.store, pageRow(t, defaultAppsID, "drives.automount"))
	c, ok := partAt[*toggle](ctl.widget())
	if !ok {
		t.Fatalf("drives.automount on the Default Apps page is %T, want a switch", ctl)
	}
	return c
}

// A browser picked becomes, for each of its types, the choice the
// portal remembers for the host's apps, so what they open through it
// opens there without asking; a reset forgets it again.
func TestADefaultSetOrResetIsThePortalsChoiceToo(t *testing.T) {
	_, choices := defaultAppsFixture(t)
	w, f := defaultAppsWindow(t, "")
	pickFromTile(t, w, f, "Web browser", "Chromium")
	browser := []string{"x-scheme-handler/https", "x-scheme-handler/http", mediatype.HTML}
	for _, mimeType := range browser {
		want := map[string][]string{permissions.HostApp: {"chromium", "3", "3"}}
		if got := choices.remembered(mimeType); !maps.EqualFunc(got, want, slices.Equal) {
			t.Errorf("after the pick the portal remembers %v for %s, want %v", got, mimeType, want)
		}
	}
	defaultResetButton(t, w.page, "Web browser").OnClick()
	for _, mimeType := range browser {
		if got := choices.remembered(mimeType); len(got) != 0 {
			t.Errorf("after the reset the portal remembers %v for %s", got, mimeType)
		}
	}
}

// A default the portal's store refuses is said, as one the list
// refuses is.
func TestADefaultThePortalRefusesIsSaid(t *testing.T) {
	_, choices := defaultAppsFixture(t)
	choices.mu.Lock()
	choices.fail = true
	choices.mu.Unlock()
	w, f := defaultAppsWindow(t, "")
	pickFromTile(t, w, f, "Web browser", "Chromium")
	if labels := strings.Join(treetest.Labels(w.page), "|"); !strings.Contains(labels, "the store is read-only") {
		t.Fatalf("a refused portal write left the page reading %q", labels)
	}
}
