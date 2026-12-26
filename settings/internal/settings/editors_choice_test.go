package settings

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/wmipc/wmschema"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

var listFixtures = map[string][]choice{
	listMonitors:          {{value: "DP-1", label: "DP-1"}, {value: "HDMI-A-1", label: "HDMI-A-1"}},
	"OsdMonitor":          {{value: "DP-1", label: "DP-1"}},
	"ReplayOutput":        {{value: "DP-1", label: "DP-1"}},
	"PopupMonitor":        {{value: "DP-1", label: "DP-1"}},
	"IconTheme":           {{value: "Adwaita", label: "Adwaita"}, {value: "Papirus", label: "Papirus"}},
	wmschema.IconTheme:    {{value: "Adwaita", label: "Adwaita"}},
	"CursorTheme":         {{value: "Bibata", label: "Bibata Modern"}},
	"Program":             {{value: "foot", label: "foot"}, {value: "ssh", label: "ssh"}, {value: "xdg-open", label: "xdg-open"}},
	listBrowsers:          {{value: "firefox", label: "Firefox"}},
	listFileManager:       {{value: "nautilus", label: "Files"}},
	listSSHClients:        {{value: "mosh", label: "mosh"}, {value: "ssh", label: "ssh"}},
	listSoundNames:        {{value: "message-new-instant", label: "message-new-instant"}},
	listMediaPlayers:      {{value: "*spotify*", label: "spotify"}, {value: "*firefox*", label: "firefox"}},
	listSpellDictionaries: {{value: "en_US", label: "en_US"}, {value: "de_DE", label: "de_DE"}},
	listTimeZones:         {{value: "Local", label: "Local"}, {value: "UTC", label: "UTC"}, {value: "Asia/Tokyo", label: "Asia/Tokyo"}, {value: "America/New_York", label: "America/New_York"}},
	"NetInterface":        {{value: "eth0", label: "eth0"}, {value: "wlan0", label: "wlan0"}},
	"TempSensor":          {{value: "Tctl", label: "Tctl", group: "k10temp"}},
	"AudioSource":         {{value: "speakers.monitor", label: "Speakers monitor"}},
	"PamService":          {{value: "login", label: "login"}, {value: "lys-lock", label: "lys-lock"}},
	wmschema.DRMDevice:    {{value: "card0", label: "card0 (amdgpu)"}},
	wmschema.Layout:       {{value: "dk", label: "Danish"}, {value: "us", label: "English (US)"}},
	wmschema.Variant:      {{value: "nodeadkeys", label: "Danish (no dead keys)", group: "dk"}, {value: "intl", label: "English (US, intl.)", group: "us"}},
	wmschema.Options:      {{value: "caps:escape", label: "Caps Lock is Escape", group: "Caps Lock behavior"}, {value: "grp:alt_shift_toggle", label: "Alt+Shift", group: "Switching layout"}},
	wmschema.Model:        {{value: "pc105", label: "Generic 105-key PC"}},
	wmschema.Rules:        {{value: "evdev", label: "evdev"}},
	listLayoutNames: {
		{value: "English (US)", label: "English (US)", group: "us"},
		{value: "German", label: "German", group: "de"},
		{value: "German (no dead keys)", label: "German (no dead keys)", group: "de(nodeadkeys)"},
	},
	listXKBSource: {
		{value: "dk", label: "Danish"},
		{value: "dk(nodeadkeys)", label: "Danish (no dead keys)"},
		{value: "us", label: "English (US)"},
		{value: "us(intl)", label: "English (US, intl.)"},
	},
}

func fixedLists() map[string]lister {
	out := make(map[string]lister, len(listFixtures))
	for key, items := range listFixtures {
		out[key] = func() []choice { return slices.Clone(items) }
	}
	return out
}

func TestEveryListerHasATestFixture(t *testing.T) {
	want := slices.Sorted(maps.Keys(hostLists(osHost(), fakeclock.New())))
	if got := slices.Sorted(maps.Keys(listFixtures)); !slices.Equal(got, want) {
		t.Fatalf("fixtures %v, listers %v", got, want)
	}
}

// freeFormRows are the rows whose free-form text a plain text editor
// rightly edits.
func freeFormRows() []string {
	return []string{
		"modules.bitwarden.network-folder",
		"modules.bitwarden.portal-folder",
		swallowExceptPath,
		"launcher.search.contacts.carddav-url",
		"launcher.search.contacts.carddav-username",
		"launcher.search.translate.url",
	}
}

// plainTextRows are the rows on the plain text editor that are not
// among freeForm.
func plainTextRows(t *testing.T, k *kit, be backend, rows []rowSpec, freeForm []string) []string {
	t.Helper()
	var out []string
	for _, r := range rows {
		if r.editor != nil {
			continue
		}
		if tx, ok := partAt[*text](fieldControl(k, be, r).widget()); ok && tx.root.Echo() == widget.EchoNormal && !slices.Contains(freeForm, r.path) {
			out = append(out, r.path)
		}
	}
	return out
}

func shellRows() []rowSpec {
	var rows []rowSpec
	for _, s := range layout(config.Defaults(), bothParts) {
		for _, p := range s.pages {
			if p.wm {
				continue
			}
			for _, sec := range p.sections {
				for _, r := range sec.rows {
					if !r.wm {
						rows = append(rows, r)
					}
				}
			}
		}
	}
	return rows
}

func TestNoShellRowFallsBackToPlainTextUnlessItIsFreeForm(t *testing.T) {
	k := testKit(t, "")
	if got := plainTextRows(t, k, k.store, shellRows(), freeFormRows()); len(got) > 0 {
		t.Fatalf("rows on the plain text editor that are not on the free-form list: %v", got)
	}
	k2 := testKit(t, "")
	rows := append(shellRows(), field("modules.screenshot.label"))
	if got := plainTextRows(t, k2, k2.store, rows, freeFormRows()); !slices.Equal(got, []string{"modules.screenshot.label"}) {
		t.Fatalf("a text row off the list was not flagged: %v", got)
	}
	if got := plainTextRows(t, k2, k2.store, rows, append(freeFormRows(), "modules.screenshot.label")); len(got) != 0 {
		t.Fatalf("a free-form row was flagged: %v", got)
	}
}

func shellControl(t *testing.T, k *kit, path string, opts ...rowOpt) control {
	t.Helper()
	return fieldControl(k, k.store, field(path, opts...))
}

// openedChoices is a choice editor's opened list: the values it offers, in
// order, and its Command.
type openedChoices struct {
	all []string
	cmd *widget.Command
	c   *choiceEditor
}

func openChoices(t *testing.T, k *kit, c *choiceEditor) *openedChoices {
	t.Helper()
	root := widget.Widget(c.combo)
	for root.(interface{ Parent() widget.Widget }).Parent() != nil {
		root = root.(interface{ Parent() widget.Widget }).Parent()
	}
	h := &popoverHost{}
	widget.SetSurfaceHost(root, h)
	c.combo.Open()
	if len(h.opened) != 1 || !c.combo.Opened() {
		t.Fatal("the list did not open")
	}
	l := &openedChoices{cmd: treetest.First[*widget.Command](t, h.opened[0]), c: c}
	for _, o := range c.combo.Options() {
		l.all = append(l.all, o.Value)
	}
	return l
}

// pick searches the list for the option holding value and picks it.
func (l *openedChoices) pick(t *testing.T, value string) {
	t.Helper()
	at := slices.Index(l.all, value)
	if at < 0 {
		t.Fatalf("%q is not offered: %q", value, l.all)
	}
	label := l.c.combo.Options()[at].Label
	l.cmd.SetQuery(label)
	it, ok := l.cmd.Highlighted()
	if !ok || it.Label != label {
		t.Fatalf("searching %q highlights %q", label, it.Label)
	}
	it.OnSelect()
}

func pickName(t *testing.T, p *searchPicker, name string) {
	t.Helper()
	i := slices.Index(p.all, name)
	if i < 0 {
		t.Fatalf("%q is not offered: %v", name, p.all)
	}
	p.rows.OnActivate(i)
}

func TestAListedValueIsOfferedAndPickingItWritesExactlyIt(t *testing.T) {
	k := testKit(t, "")
	c := mustPartAt[*choiceEditor](shellControl(t, k, "launcher.icon-theme").widget())
	p := openChoices(t, k, c)
	if !slices.Equal(p.all, []string{"", "Adwaita", "Papirus"}) {
		t.Fatalf("offered %q", p.all)
	}
	p.pick(t, "Papirus")
	if v := k.store.value("launcher.icon-theme"); v != "Papirus" {
		t.Fatalf("%v", v)
	}
	if c.entry.root.Text() != "Papirus" || c.unknown.Visible() {
		t.Fatalf("shows %q, unknown %v", c.entry.root.Text(), c.unknown.Visible())
	}
	p = openChoices(t, k, c)
	p.pick(t, "")
	if v := k.store.value("launcher.icon-theme"); v != "" {
		t.Fatalf("the default entry wrote %v", v)
	}
	if c.entry.root.Placeholder() != locale.T().Get("settings-choice-default") {
		t.Fatalf("placeholder %q", c.entry.root.Placeholder())
	}
}

func TestAValueOutsideTheListIsKeptAndMarkedUnknown(t *testing.T) {
	k := testKit(t, "")
	if err := k.store.set("launcher.icon-theme", "Uninstalled"); err != nil {
		t.Fatal(err)
	}
	c := mustPartAt[*choiceEditor](shellControl(t, k, "launcher.icon-theme").widget())
	if c.entry.root.Text() != "Uninstalled" || !c.unknown.Visible() {
		t.Fatalf("shows %q, unknown %v", c.entry.root.Text(), c.unknown.Visible())
	}
	p := openChoices(t, k, c)
	if !slices.Contains(p.all, "Uninstalled") {
		t.Fatalf("the current value is not offered: %v", p.all)
	}
	if v := k.store.value("launcher.icon-theme"); v != "Uninstalled" {
		t.Fatalf("an unknown value was replaced: %v", v)
	}
	if err := k.store.set("launcher.icon-theme", "Adwaita"); err != nil {
		t.Fatal(err)
	}
	c.refresh()
	if c.unknown.Visible() {
		t.Fatal("a listed value is marked unknown")
	}
}

// A kept value lists under its heading directly after the special values,
// ahead of the listed ones.
func TestAKeptValueListsDirectlyAfterTheSpecialValues(t *testing.T) {
	k := testKit(t, "")
	const path = "modules.netstat.interface"
	if err := k.store.set(path, "ppp9"); err != nil {
		t.Fatal(err)
	}
	c := mustPartAt[*choiceEditor](shellControl(t, k, path).widget())
	p := openChoices(t, k, c)
	labels := treetest.Labels(p.cmd)
	order := []string{specialLabel("auto"), locale.T().Get("settings-choice-unknown"), "ppp9", "eth0", "wlan0"}
	at := make([]int, len(order))
	for i, l := range order {
		at[i] = slices.Index(labels, l)
	}
	if slices.Contains(at, -1) || !slices.IsSorted(at) {
		t.Errorf("the list reads %q, want %q in that order", labels, order)
	}
	if err := k.store.set(path, "eth0"); err != nil {
		t.Fatal(err)
	}
	c.refresh()
	p = openChoices(t, k, c)
	if labels := treetest.Labels(p.cmd); slices.Contains(labels, "ppp9") || slices.Contains(labels, locale.T().Get("settings-choice-unknown")) {
		t.Errorf("a listed value still shows a kept one: %q", labels)
	}
}

func TestAnEmptyListStillKeepsTypesAndClears(t *testing.T) {
	k := testKit(t, "")
	k.lists["IconTheme"] = func() []choice { return nil }
	c := mustPartAt[*choiceEditor](shellControl(t, k, "launcher.icon-theme").widget())
	p := openChoices(t, k, c)
	if !slices.Equal(p.all, []string{""}) {
		t.Fatalf("offered %q", p.all)
	}
	c.entry.root.SelectAll()
	c.entry.root.Insert("Mine")
	c.entry.root.KeyAction(widget.KeyEnter, 0)
	if v := k.store.value("launcher.icon-theme"); v != "Mine" {
		t.Fatalf("custom entry wrote %v", v)
	}
	if !c.unknown.Visible() {
		t.Fatal("a value no list holds is not marked")
	}
	p = openChoices(t, k, c)
	p.pick(t, "")
	if v := k.store.value("launcher.icon-theme"); v != "" || c.unknown.Visible() {
		t.Fatalf("clearing wrote %v, unknown %v", v, c.unknown.Visible())
	}
}

func TestSpecialValuesComeFirstWithTheirLabels(t *testing.T) {
	k := testKit(t, "")
	for path, want := range map[string][]string{
		"osd.monitor":                 {"primary", "DP-1"},
		"modules.netstat.interface":   {"auto", "eth0", "wlan0"},
		"modules.cpu.temp-sensor":     {"auto", "Tctl"},
		"modules.cava.source":         {"auto", "speakers.monitor"},
		"launcher.monitor":            {"", "DP-1", "HDMI-A-1"},
		"login.lock.pam-service":      {shellDefault("login.lock.pam-service"), "login", "lys-lock"},
		"login.greeter.cursor-theme":  {"", "Bibata"},
		"login.greeter.screen-reader": {"", "orca", "foot", "ssh", "xdg-open"},
	} {
		ctl := shellControl(t, k, path)
		if levelled, ok := partAt[*levelledDevice](ctl.widget()); ok {
			ctl = levelled.pick
		}
		p := openChoices(t, k, mustPartAt[*choiceEditor](ctl.widget()))
		if !slices.Equal(p.all, want) {
			t.Errorf("%s offers %q, want %q", path, p.all, want)
		}
	}
	if specialLabel("primary") != locale.T().Get("settings-choice-primary") || specialLabel("auto") != locale.T().Get("settings-choice-auto") {
		t.Error("the special values are not labeled")
	}
}

func TestAProgramIsAListedNameOrAPath(t *testing.T) {
	k := testKit(t, "")
	const path = "login.greeter.screen-reader"
	c := mustPartAt[*choiceEditor](shellControl(t, k, path).widget())
	for value, unknown := range map[string]bool{"ssh": false, "/opt/bin/ssh": false, "not-installed": true} {
		if err := k.store.set(path, value); err != nil {
			t.Fatal(err)
		}
		c.refresh()
		if c.unknown.Visible() != unknown {
			t.Errorf("%s: unknown %v", value, c.unknown.Visible())
		}
	}
}

func TestTheLauncherCommandsOfferWhatIsInstalledForThem(t *testing.T) {
	k := testKit(t, "")
	for path, want := range map[string][]string{
		"launcher.ssh.client":          {"mosh", "ssh"},
		"launcher.drun.url-launcher":   {"firefox"},
		"launcher.filebrowser.command": {"nautilus"},
	} {
		c, ok := partAt[*choiceEditor](fieldControl(k, k.store, pageRow(t, "launcher-modes", path)).widget())
		if !ok {
			t.Fatalf("%s is not picked from a list", path)
		}
		p := openChoices(t, k, c)
		for _, v := range want {
			if !slices.Contains(p.all, v) {
				t.Errorf("%s does not offer %q: %q", path, v, p.all)
			}
		}
		if slices.Contains(p.all, "xdg-open") || slices.Contains(p.all, "foot") {
			t.Errorf("%s offers programs that are not for it: %q", path, p.all)
		}
		if c.combo.Action() == nil {
			t.Errorf("%s does not offer to run an installed app", path)
		}
		p.pick(t, want[0])
		if v := k.store.value(path); v != want[0] {
			t.Errorf("%s stored %v", path, v)
		}
	}
}

func TestACommandOffersItsDefaultAndAcceptsAnyCommand(t *testing.T) {
	k := testKit(t, "")
	const path = "modules.power.suspend-command"
	c := mustPartAt[*choiceEditor](shellControl(t, k, path).widget())
	p := openChoices(t, k, c)
	if !slices.Equal(p.all, []string{":suspend"}) {
		t.Fatalf("offered %q, want the built-in alone", p.all)
	}
	if got := commandsFor(path); len(got) != 1 || got[0].label != locale.T().Get("settings-command-builtin-suspend") {
		t.Fatalf("the built-in default is offered as %+v, want it by name", got)
	}
	p.pick(t, ":suspend")
	if v := k.store.value(path); v != ":suspend" {
		t.Fatalf("%v", v)
	}
	c.entry.root.SelectAll()
	c.entry.root.Insert("my-suspend --now")
	c.entry.root.KeyAction(widget.KeyEnter, 0)
	if v := k.store.value(path); v != "my-suspend --now" || c.unknown.Visible() {
		t.Fatalf("custom %v, unknown %v", v, c.unknown.Visible())
	}
	run := "launcher.run.run-command"
	if got := commandsFor(run); len(got) != 1 || got[0].value != shellDefault(run) || got[0].label != locale.T().Get("settings-command-default") {
		t.Fatalf("a run command offers %+v", got)
	}
}

func TestEveryPowerBuiltinIsAMessage(t *testing.T) {
	tr := locale.T()
	for _, b := range config.PowerBuiltins() {
		if key := powerBuiltinKey(b); !tr.Has(key) {
			t.Errorf("the built-in %s has no message %q", b, key)
		}
	}
}

func TestTheBitwardenServerOffersTheHostedRegions(t *testing.T) {
	k := testKit(t, "")
	c := mustPartAt[*choiceEditor](shellControl(t, k, "modules.bitwarden.server").widget())
	p := openChoices(t, k, c)
	if !slices.Equal(p.all, bitwardenServers) {
		t.Fatalf("offered %q", p.all)
	}
	p.pick(t, "bitwarden.eu")
	if v := k.store.value("modules.bitwarden.server"); v != "bitwarden.eu" {
		t.Fatalf("%v", v)
	}
}

func TestADirectoryRowPicksAFolder(t *testing.T) {
	k := testKit(t, "")
	f := &fakePickers{}
	k.pickers = f
	c := mustPartAt[*fileEditor](shellControl(t, k, "modules.screenshot.output-directory").widget())
	c.browse.ClickAt(widget.Point{})
	if f.folderFn == nil || f.fileFn != nil {
		t.Fatal("the browse button did not ask for a folder")
	}
	f.folderFn("/home/me/Shots")
	if v := k.store.value("modules.screenshot.output-directory"); v != "/home/me/Shots" {
		t.Fatalf("%v", v)
	}
	if c.entry.root.Placeholder() != locale.T().Get("settings-folder-path-placeholder") {
		t.Fatalf("placeholder %q", c.entry.root.Placeholder())
	}
	file := newFileEditor(k, slotAt[string](k.store, "login.background-image"))
	file.browse.ClickAt(widget.Point{})
	if f.fileFn == nil {
		t.Fatal("a file row stopped asking for a file")
	}
}

func TestEveryDirectoryRowOnAPagePicksAFolder(t *testing.T) {
	k := testKit(t, "")
	seen := 0
	for _, s := range layout(config.Defaults(), bothParts) {
		for _, p := range s.pages {
			for _, sec := range p.sections {
				for _, r := range sec.rows {
					if p.wm || r.wm || r.action {
						continue
					}
					meta, ok := k.store.field(r.path)
					if !ok || meta.Type != "Directory" {
						continue
					}
					seen++
					f := &fakePickers{}
					k.pickers = f
					c, ok := partAt[*fileEditor](fieldControl(k, k.store, r).widget())
					if !ok {
						t.Errorf("%s on %s: a directory row without a path editor", r.path, p.id)
						continue
					}
					c.browse.ClickAt(widget.Point{})
					if f.folderFn == nil || f.fileFn != nil {
						t.Errorf("%s on %s: browse asked for a file, not a folder", r.path, p.id)
					}
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no directory row on any page")
	}
}

func TestTheWallpaperCyclingDirectoryPicksAFolderAndTheWallpaperAFile(t *testing.T) {
	k := testKit(t, "")
	for path, folder := range map[string]bool{"wallpaper.cycling-directory": true, "wallpaper.wallpaper": false} {
		f := &fakePickers{}
		k.pickers = f
		var c *fileEditor
		switch ctl := fieldControl(k, k.store, pageRow(t, "wallpaper", path)).(type) {
		case *fileEditor:
			c = ctl
		case *wallpaperGrid:
			c = ctl.path
		default:
			t.Fatalf("%s is edited by a %T, with no path to browse", path, ctl)
		}
		c.browse.ClickAt(widget.Point{})
		if got := f.folderFn != nil; got != folder || (f.fileFn != nil) == folder {
			t.Errorf("%s: asked for a folder %v, want %v", path, got, folder)
		}
	}
}

func pageRow(t *testing.T, page, path string) rowSpec {
	t.Helper()
	p, ok := pageByID(layout(config.Defaults(), bothParts), page)
	if !ok {
		t.Fatalf("no page %q", page)
	}
	for _, sec := range p.sections {
		for _, r := range sec.flatRows() {
			if r.path == path && !r.action {
				return r
			}
		}
	}
	t.Fatalf("no row holding %q on page %q", path, page)
	return rowSpec{}
}

func TestASecretIsMasked(t *testing.T) {
	k := testKit(t, "")
	const path = "modules.weather.weatherapi-key"
	c := mustPartAt[*text](shellControl(t, k, path).widget())
	if c.root.Echo() != widget.EchoPassword {
		t.Fatal("a secret shows in clear text")
	}
	c.root.Insert("s3cret")
	c.root.KeyAction(widget.KeyEnter, 0)
	if v := k.store.value(path); v != "s3cret" {
		t.Fatalf("%v", v)
	}
	if plain := mustPartAt[*text](shellControl(t, k, "modules.screenshot.label").widget()); plain.root.Echo() != widget.EchoNormal {
		t.Fatal("a free-form row is masked")
	}
}

func TestAStrftimeFieldOffersPresetsWithAPreview(t *testing.T) {
	k := testKit(t, "")
	const path = "login.clock-format"
	b := mustPartAt[*labelBuilder](shellControl(t, k, path).widget())
	current, _ := k.store.value(path).(string)
	f, err := config.ParseStrftimeFormat(current)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.preview.Text(), f.Format(formatSampleTime)) {
		t.Fatalf("preview %q", b.preview.Text())
	}
	fp := &fakePickers{}
	k.pickers = fp
	b.parts.add.ClickAt(widget.Point{})
	if !slices.Contains(b.parts.picker.all, "%Y-%m-%d") {
		t.Fatalf("offered %q", b.parts.picker.all)
	}
	pickName(t, b.parts.picker, "%Y-%m-%d")
	if v := k.store.value(path); v != "%Y-%m-%d" || !strings.Contains(b.preview.Text(), "2026-03-14") {
		t.Fatalf("%v, preview %q", v, b.preview.Text())
	}
	c := b.raw
	c.entry.root.SelectAll()
	c.entry.root.Insert("%Q")
	if want := locale.T().Get("settings-format-invalid"); c.preview.Text() != want || c.preview.sample.Visible() || c.preview.invalid.detail.Text() == "" || c.preview.invalid.reveal.open {
		t.Fatalf("a bad pattern previews %q, want %q with the error %q in the closed detail", c.preview.Text(), want, c.preview.invalid.detail.Text())
	}
	if v := k.store.value(path); v != "%Y-%m-%d" {
		t.Fatalf("typing wrote %v", v)
	}
}

func TestAFormatFieldInsertsItsPlaceholdersWithAPreview(t *testing.T) {
	k := testKit(t, "")
	const path = "modules.battery.format"
	ps := config.Placeholders(path)
	if len(ps) == 0 {
		t.Fatal("lys-shell declares no placeholders")
	}
	c := mustPartAt[*labelBuilder](shellControl(t, k, path).widget()).raw
	fp := &fakePickers{}
	k.pickers = fp
	c.open.ClickAt(widget.Point{})
	if !slices.Equal(c.picker.all, []string{ps[0].Token}) {
		t.Fatalf("offered %q", c.picker.all)
	}
	c.entry.root.SelectAll()
	c.entry.root.Insert("Bat ")
	pickName(t, c.picker, ps[0].Token)
	if v := k.store.value(path); v != "Bat "+ps[0].Token {
		t.Fatalf("%v", v)
	}
	if want := "Bat " + ps[0].Sample; !strings.Contains(c.preview.Text(), want) {
		t.Fatalf("preview %q, want %q", c.preview.Text(), want)
	}
	if got, err := placeholderFormat(ps).render("{{percent}}%"); err != nil || got != ps[0].Sample+"%" {
		t.Fatalf("a compact token renders %q, %v", got, err)
	}
}

func TestToggleListAddsAndRemovesInOrder(t *testing.T) {
	items := listFixtures[wmschema.Layout]
	got := toggleList("us", items)
	if got[0].value != "us,dk" || strings.HasPrefix(got[0].label, checkMark) {
		t.Fatalf("%+v", got[0])
	}
	if got[1].value != "" || !strings.HasPrefix(got[1].label, checkMark) {
		t.Fatalf("%+v", got[1])
	}
	if !allListed("us,dk", items) || allListed("us,xx", items) || !allListed("", items) {
		t.Fatal("known")
	}
	opts := toggleList("", listFixtures[wmschema.Options])
	if opts[0].label != "Caps Lock behavior: Caps Lock is Escape" || opts[0].value != "caps:escape" {
		t.Fatalf("%+v", opts[0])
	}
}

func TestVariantsFollowTheChosenLayouts(t *testing.T) {
	items := listFixtures[wmschema.Variant]
	layouts := func() []string { return []string{"us", "dk"} }
	got := variantChoices(layouts)("", items)
	values := make([]string, len(got))
	for i, o := range got {
		values[i] = o.value
	}
	if !slices.Equal(values, []string{"intl", ",nodeadkeys"}) {
		t.Fatalf("%q", values)
	}
	got = variantChoices(layouts)("intl", items)
	if got[0].value != "" || !strings.HasPrefix(got[0].label, checkMark) || got[1].value != "intl,nodeadkeys" {
		t.Fatalf("%+v", got)
	}
	if got := variantChoices(func() []string { return []string{"dk"} })("", items); len(got) != 1 || got[0].value != "nodeadkeys" {
		t.Fatalf("a variant of a layout not chosen is offered: %+v", got)
	}
	known := variantsListed(layouts)
	if !known(",nodeadkeys", items) || known("nodeadkeys", items) || known(",,intl", items) {
		t.Fatal("known")
	}
}

// Keyboard options, GPU and Replay Output are each one combobox: one
// focus stop, its chevron inside the field, no button beside it.
func TestAChoiceOfTextIsOneCombobox(t *testing.T) {
	k, w, _, _ := wmKit(t, "")
	for path, ctl := range map[string]control{
		"input.keyboard.options":         fieldControl(k, w, wmField("input.keyboard.options")),
		"gpu":                            fieldControl(k, w, wmField("gpu")),
		"modules.recorder.replay.output": fieldControl(k, k.store, pageRow(t, "recorder", "modules.recorder.replay.output")),
	} {
		c, ok := partAt[*choiceEditor](ctl.widget())
		if !ok {
			t.Errorf("%s takes %T, want a choice of text", path, ctl)
			continue
		}
		focusable, buttons := 0, 0
		treetest.Walk(c.widget(), func(x widget.Widget) {
			if widget.Describe(x).Focusable {
				focusable++
			}
			if _, ok := x.(*widget.Button); ok {
				buttons++
			}
		})
		combos := treetest.All[*widget.ComboboxEntry](c.widget())
		if focusable != 1 || buttons != 0 || len(combos) != 1 || widget.RoleOf(combos[0]) != widget.RoleComboBox {
			t.Errorf("%s: %d focus stops, %d buttons, %d comboboxes; want one combobox and nothing beside it", path, focusable, buttons, len(combos))
		}
	}
}

func TestALauncherTemplatePreviewDropsTheBracketsOfItsOptionalParts(t *testing.T) {
	f := placeholderFormat(config.Placeholders("launcher.drun.display-format"))
	if got, err := f.render("{name} [({generic})]"); err != nil || got != "Firefox (Web Browser)" {
		t.Fatalf("a filled optional part renders %q, %v", got, err)
	}
	w := placeholderFormat(config.Placeholders("launcher.window.format"))
	if got, err := w.render("{t}[ ({r})]"); err != nil || got != "GitHub" {
		t.Fatalf("an optional part with an empty value renders %q, %v", got, err)
	}
}

func TestTheScreenReaderReadsByItsNameAndIsMarkedWhenNotInstalled(t *testing.T) {
	k := testKit(t, "")
	path := "login.greeter.screen-reader"
	c := mustPartAt[*choiceEditor](shellControl(t, k, path, screenReaderRow).widget())
	if c.entry.root.Text() != "Orca" || !c.unknown.Visible() {
		t.Fatalf("an uninstalled orca shows %q, not found %v", c.entry.root.Text(), c.unknown.Visible())
	}

	k.lists["Program"] = fixed("foot", "orca")
	c = mustPartAt[*choiceEditor](shellControl(t, k, path, screenReaderRow).widget())
	if c.entry.root.Text() != "Orca" || c.unknown.Visible() {
		t.Fatalf("an installed orca shows %q, not found %v", c.entry.root.Text(), c.unknown.Visible())
	}
	p := openChoices(t, k, c)
	if !slices.Contains(p.all, "orca") || slices.Contains(p.all, "foot") {
		t.Fatalf("offered %q, want the screen readers alone", p.all)
	}
	c.entry.root.SelectAll()
	c.entry.root.Insert("/opt/reader")
	c.entry.root.KeyAction(widget.KeyEnter, 0)
	if v := k.store.value(path); v != "/opt/reader" || c.unknown.Visible() {
		t.Fatalf("a path wrote %v, not found %v", v, c.unknown.Visible())
	}
	p = openChoices(t, k, c)
	p.pick(t, "orca")
	if v := k.store.value(path); v != "orca" || c.entry.root.Text() != "Orca" {
		t.Fatalf("picking Orca wrote %v and shows %q", v, c.entry.root.Text())
	}
}

// A field left empty says what it takes or what empty does, never a
// blank box: the screenshot label, the Bitwarden email, a trusted
// installer and the vault folders, which read None.
func TestEmptyFieldsSayWhatTheyTake(t *testing.T) {
	k := testKit(t, "")
	tr := locale.T()
	for path, want := range map[string]string{
		"modules.screenshot.label": tr.Get("settings-screenshot-label-placeholder"),
		"modules.bitwarden.email":  shelllocale.T("dropdown-bitwarden-email-placeholder"),
	} {
		page := strings.Split(path, ".")[1]
		c, ok := partAt[*text](fieldControl(k, k.store, pageRow(t, page, path)).widget())
		if !ok || c.root.Text() != "" || c.root.Placeholder() != want || want == "" {
			t.Errorf("%s: a %T reading %q, placeholder %q, want %q", path, c, c.root.Text(), c.root.Placeholder(), want)
		}
	}
	installers := mustPartAt[*listEditor[string]](fieldControl(k, k.store, pageRow(t, "privacy", "portal.dynamic-launcher.install-token-apps")).widget())
	installers.appendRow("")
	if got := mustPartAt[*textItem](installers.items[0].widget()).root.Placeholder(); got != tr.Get("settings-portal-installer-placeholder") {
		t.Errorf("a new trusted installer's entry says %q", got)
	}
	for _, path := range []string{"modules.bitwarden.network-folder", "modules.bitwarden.portal-folder"} {
		c := mustPartAt[*choiceEditor](fieldControl(k, k.store, pageRow(t, "bitwarden", path)).widget())
		if got := c.combo.Entry().Placeholder(); c.slot.shown() != "" || got != tr.Get("settings-choice-none") {
			t.Errorf("%s empty reads %q, want None", path, got)
		}
	}
}
