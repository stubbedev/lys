package settings

import (
	"bytes"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/widget"
)

// structuredValues are values of the config's types that hold named fields, by
// the type's name.
var structuredValues = map[string]any{
	"DropdownSize":                    map[string]any{"width": int64(777)},
	"SurfaceAnimation":                map[string]any{"enter": "fade"},
	"Map_of_NapLevel":                 map[string]any{"org.example.Other": string(config.NapLevelNever)},
	"NightlightHours":                 map[string]any{"from": "20:00", "to": "06:00"},
	"WorkHours":                       map[string]any{"from": "08:00", "to": "16:00"},
	"AutoPlace":                       map[string]any{"name": "Other", "latitude": 55.6, "longitude": 12.5},
	"Place":                           map[string]any{"name": "Other", "latitude": 55.6, "longitude": 12.5},
	"Array_of_MailAccount":            []any{map[string]any{"id": "other"}},
	"Array_of_DndWindow":              []any{map[string]any{"from": "20:00", "to": "06:00"}},
	"Array_of_TrayItemOverride":       []any{map[string]any{"name": "other"}},
	"Array_of_CustomModuleDefinition": []any{map[string]any{"id": "other"}},
	"Array_of_ToastPreset":            []any{map[string]any{"id": "other"}},
	"Array_of_MonitorWallpaperConfig": []any{map[string]any{"name": "DP-9"}},
	"Array_of_AgentHook":              []any{map[string]any{"event": string(config.AgentHookPreToolUse), "command": []any{"other"}}},
	"Map_of_AgentMCPServer":           map[string]any{"other": map[string]any{"command": []any{"other"}}},
	"Map_of_AgentLanguageServer":      map[string]any{"other": map[string]any{"command": []any{"other"}}},
	"AIProviderList":                  map[string]any{"other": map[string]any{"type": "openai"}},
	"AIBackendList":                   map[string]any{"other": map[string]any{"kind": "command", "command": "other"}},
	"WorkspaceMap":                    map[string]any{"1": map[string]any{"label": "other"}},
}

// otherValues are values a key described by meta may take in place of cur, the
// first it takes being the one a test changes it to.
func otherValues(meta config.FieldMeta, cur any) []any {
	if v, ok := structuredValues[meta.Type]; ok {
		return []any{v}
	}
	var out []any
	switch v := cur.(type) {
	case bool:
		return []any{!v}
	case int64:
		out = append(out, v+1, v-1)
	case float64:
		out = append(out, v+0.1, v-0.1)
	}
	if meta.Kind == config.FieldInt || meta.Kind == config.FieldFloat {
		out = append(out, int64(meta.Min)+1, meta.Min+1)
	}
	for _, v := range meta.Variants {
		out = append(out, v)
	}
	out = append(out, true, "#123456", "other", "/other", int64(1), "1", "https://other.example", "Europe/Copenhagen", "10s")
	if elem := meta.Elem; elem != nil {
		for _, v := range otherValues(*elem, nil) {
			out = append(out, []any{v})
		}
	}
	return append(out, []any{}, map[string]any{"other": "value"}, map[string]any{})
}

// otherConfig is another value for every key of the config, by its path.
func otherConfig(t *testing.T) map[string]any {
	t.Helper()
	s := testStore(t, "")
	read := func(path string) any {
		v, err := s.read(path)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	out := map[string]any{}
	for _, path := range config.LeafPaths() {
		meta, _ := config.Field(path)
		cur := read(path)
		var refused error
		for _, v := range otherValues(meta, cur) {
			if refused = s.svc.SetByPath(path, v); refused == nil && !reflect.DeepEqual(read(path), cur) {
				out[path] = v
				break
			}
		}
		if _, ok := out[path]; !ok {
			t.Errorf("the test has no other value for %s, a %s: %v", path, meta.Type, refused)
		}
	}
	return out
}

// changeAtOnce sets every path of values as another program that saves the
// config does: in one publish.
func changeAtOnce(t *testing.T, k *kit, values map[string]any) {
	t.Helper()
	doc := map[string]any{}
	for path, v := range values {
		keys := strings.Split(path, ".")
		at := doc
		for _, key := range keys[:len(keys)-1] {
			next, ok := at[key].(map[string]any)
			if !ok {
				next = map[string]any{}
				at[key] = next
			}
			at = next
		}
		at[keys[len(keys)-1]] = v
	}
	text, err := config.YAMLDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	save := func() {
		if err := k.store.svc.Save(); err != nil {
			t.Fatal(err)
		}
	}
	save()
	writeFile(t, k.store.svc.RuntimePath(), text)
	save()
	for path := range values {
		if _, ok := k.store.svc.RuntimeValue(path); !ok {
			t.Fatalf("%s was not taken from %s", path, k.store.svc.RuntimePath())
		}
	}
}

// pageRect is where a test lays out a page, tall enough for most to show
// whole.
var pageRect = render.Rect{W: windowWidth, H: 4 * windowHeight}

// lookOf is what every shown widget of p says, in tree order.
func lookOf(p *settingsPage) []string {
	var out []string
	walkShown(p, func(w widget.Widget) {
		says := ""
		switch x := w.(type) {
		case *widget.Label:
			says = x.Text()
		case *widget.Icon:
			says = x.Name()
		}
		if x, ok := w.(interface{ AccessibleName() string }); ok {
			says += " " + x.AccessibleName()
		}
		if x, ok := w.(interface{ Classes() []string }); ok {
			says += " " + strings.Join(x.Classes(), ".")
		}
		out = append(out, fmt.Sprintf("%T %s", w, says))
	})
	return append(out, controlState(p)...)
}

// drawingOf is the pixels p's content draws, all of it laid out.
func drawingOf(p *settingsPage) []byte {
	r := pageRect
	p.Arrange(r)
	data := make([]byte, r.W*r.H*4)
	widget.PaintChild(render.New(data, r.W*4, r.W, r.H), p)
	return data
}

// differs is the first line in which was and now are not the same, "" for
// none.
func differs(was, now []string) string {
	for i := range max(len(was), len(now)) {
		a, b := "nothing", "nothing"
		if i < len(was) {
			a = was[i]
		}
		if i < len(now) {
			b = now[i]
		}
		if a != b {
			return fmt.Sprintf("%s, not %s", a, b)
		}
	}
	return ""
}

// refreshAll reads every part of p again, whatever changed.
func refreshAll(p *settingsPage) {
	for _, r := range p.rows {
		r.refresh()
	}
	for _, e := range p.extras {
		e.configChanged()
	}
	p.showSections()
}

// keepsWhatItShowed are the pages with a part that does not show the config as
// one built now would, whatever is refreshed, and what that part is.
var keepsWhatItShowed = map[string]string{
	"default-apps":     "the terminal found",
	"notes":            "the folder's state",
	"date-time":        "the clock, until it ticks",
	"launcher-modes":   "the mode selected",
	"launcher-sources": "the order the sources were in",
	"control-center":   "the order the tiles were in",
}

// Every key of the config, changed by another program, shows on every page
// that shows it: a page refreshed with what changed reads as one whose every
// part was read again, and as one built anew.
func TestAChangeOfAnyKeyShowsOnEveryPage(t *testing.T) {
	base := testKit(t, "")
	other := otherConfig(t)
	for _, s := range layout(base.store.svc.Config(), bothParts) {
		for _, spec := range s.pages {
			t.Run(spec.id, func(t *testing.T) {
				k := *base
				k.backdrop = nil
				k.store = testStore(t, "")
				p := buildPage(&k, spec)
				check := func(what string) {
					p.refresh()
					shown := lookOf(p)
					refreshAll(p)
					if d := differs(shown, lookOf(p)); d != "" {
						t.Errorf("after %s changed the page shows %s", what, d)
					}
				}
				followed, others := map[string]any{}, map[string]any{}
				for path, v := range other {
					c := changes{shellConfig: config.ChangesOf(path)}
					read := slices.ContainsFunc(p.rows, func(r *fieldRow) bool { return r.reads.touchedBy(c) }) ||
						slices.ContainsFunc(p.extras, func(e pageExtra) bool { return e.reads.touchedBy(c) })
					if read {
						followed[path] = v
					} else {
						others[path] = v
					}
				}
				changeAtOnce(t, &k, others)
				check("every key no part reads")
				for _, path := range slices.Sorted(maps.Keys(followed)) {
					if err := k.store.svc.SetByPath(path, followed[path]); err != nil {
						t.Fatal(err)
					}
					check(path)
				}
				if err := k.store.svc.ResetAll(); err != nil {
					t.Fatal(err)
				}
				check("every key, back to its default,")
				changeAtOnce(t, &k, others)
				p.refresh()
				drawn := drawingOf(p)
				refreshAll(p)
				if !bytes.Equal(drawn, drawingOf(p)) {
					t.Error("after every key no part reads changed the page draws what it did before")
				}
				changeAtOnce(t, &k, other)
				p.refresh()
				built := buildPage(&k, spec)
				p.Arrange(pageRect)
				built.Arrange(pageRect)
				if d := differs(lookOf(p), lookOf(built)); d != "" && keepsWhatItShowed[spec.id] == "" {
					t.Errorf("after every key changed the page shows %s as one built then does", d)
				}
			})
		}
	}
}

// costOf runs fn and says what it cost the window under root: the widgets it
// made or dropped, the restyles, whether it damaged anything; "" for nothing.
func costOf(root widget.Widget, fn func()) string {
	widgets := func() []widget.Widget {
		var out []widget.Widget
		treetest.Walk(root, func(w widget.Widget) { out = append(out, w) })
		return out
	}
	held, restyles, damage := widgets(), widget.RestyleCount(root), widget.DamageGeneration()
	fn()
	var cost []string
	if now := widgets(); !slices.Equal(held, now) {
		cost = append(cost, fmt.Sprintf("other widgets, %d after %d", len(now), len(held)))
	}
	if n := widget.RestyleCount(root) - restyles; n != 0 {
		cost = append(cost, fmt.Sprintf("%d restyles", n))
	}
	if widget.DamageGeneration() != damage {
		cost = append(cost, "damage")
	}
	return strings.Join(cost, ", ")
}

// drawnAnew are the parts whose preview is drawn anew from the settings it
// reads, by the row's path or the part's type: read again only when one of
// those changed.
var drawnAnew = []string{"bar.layout", "*settings.livePreview", "*settings.lockPreviewPanel", "*settings.dockPreview", "*settings.barItemHead"}

// costsYet are the rows whose own editor still draws again what it shows.
var costsYet = []string{
	"styling.theming-monitor", "wallpaper.monitors", "wallpaper.widgets.monitors", "hot_corners.top_left", "modules.notifications.popup-monitor",
	"osd.monitor", "launcher.monitor", "dock.monitors", "modules.systray.blacklist",
}

// Reading a part again that reads what it shows makes no widget, restyles
// none and damages nothing, whatever the config holds.
func TestAPartReadAgainThatReadsTheSameCostsNothing(t *testing.T) {
	base := testKit(t, "")
	dir := t.TempDir()
	t.Setenv(xdg.ConfigHomeEnv, dir)
	writeFile(t, filepath.Join(dir, wmipc.Program, "config.yaml"), sweepWMConfig)
	for name, values := range map[string]map[string]any{"defaults": nil, "every key set": otherConfig(t)} {
		for _, s := range layout(base.store.svc.Config(), bothParts) {
			for _, spec := range s.pages {
				t.Run(name+"/"+spec.id, func(t *testing.T) {
					k := *base
					k.backdrop = nil
					k.store = testStore(t, "")
					changeAtOnce(t, &k, values)
					p := buildPage(&k, spec)
					p.Arrange(pageRect)
					again := func(part string, refresh func()) {
						if cost := costOf(p, refresh); cost != "" && !slices.Contains(drawnAnew, part) && !slices.Contains(costsYet, part) {
							t.Errorf("%s: %s", part, cost)
						}
					}
					for _, r := range p.rows {
						again(r.path, r.refresh)
					}
					for _, e := range p.extras {
						again(fmt.Sprintf("%T", e.configWatcher), e.configChanged)
					}
				})
			}
		}
	}
}

// foreignKey is a key no page of ownWrites reads.
const foreignKey = "calendar.second-time-zone"

// A change of a key the open page shows nowhere leaves its window as it was:
// no widget, no restyle, no damage. A change of one it shows, made on the page
// or outside it, reads again that row and those that follow it alone.
func TestAPublishReachesOnlyTheRowsThatReadWhatItChanged(t *testing.T) {
	for _, c := range []struct {
		page, path string
		to         any
		follow     []string
	}{
		{"bar", "bar.dropdown-shadow", false, []string{"bar.layout"}},
		{"launcher", "launcher.width", "640px", nil},
		{"osd", "osd.margin", int64(40), nil},
		{"battery", "modules.battery.label-max-length", int64(7), nil},
	} {
		t.Run(c.page, func(t *testing.T) {
			k := testKit(t, "")
			d, win := frameWindowOf(t, k, treetest.DrawRecorded, gateSize(), c.page)
			k.onWMChange = win.refresh
			publish := func(path string, v any) func() {
				return func() {
					if err := k.store.svc.SetByPath(path, v); err != nil {
						t.Fatal(err)
					}
					win.refresh()
				}
			}
			if cost := costOf(win.root, publish(foreignKey, "Asia/Tokyo")); cost != "" {
				t.Errorf("a change of %s cost the %s page %s", foreignKey, c.page, cost)
			}
			if f := d.frame(t); f.Painted != 0 {
				t.Errorf("a change of %s painted %d px", foreignKey, f.Painted)
			}
			var read []string
			for _, r := range win.page.rows {
				r.ctl = countedControl{r.ctl, func() { read = append(read, r.path) }}
			}
			publish(c.path, c.to)()
			slices.Sort(read)
			if want := slices.Sorted(slices.Values(append(c.follow, c.path))); !slices.Equal(read, want) {
				t.Errorf("a change of %s read again %q, want %q", c.path, read, want)
			}
		})
	}
}

// countedControl is a control that says when it is read again.
type countedControl struct {
	control
	refreshed func()
}

func (c countedControl) refresh() {
	c.refreshed()
	c.control.refresh()
}

// The editor a value was typed in takes its own commit: it is the one still
// shown, with the text, once the write is published.
func TestAnEditorKeepsItsPlaceThroughItsOwnCommit(t *testing.T) {
	k := testKit(t, "")
	_, win := frameWindowOf(t, k, treetest.DrawRecorded, gateSize(), "battery")
	defer k.store.svc.Subscribe(k.store.svc.Service.Config(), func(*config.Config) { win.refresh() })()
	mouse := firstPart[*mouseActions](t, win.page)
	ed := mouse.action
	pickChoice(ed.pick.pick, ed.customIndex())
	ed.entry.SetText("notify-send typed")
	if v := k.store.value("modules.battery.left-click"); v != "notify-send typed" {
		t.Fatalf("typing a command stored %v", v)
	}
	if firstPart[*actionEditor](t, mouse.editor) != ed || ed.entry.Text() != "notify-send typed" || !ed.custom {
		t.Error("the commit replaced the editor typed in")
	}
	if err := k.store.svc.SetByPath("modules.battery.left-click", ""); err != nil {
		t.Fatal(err)
	}
	if ed.custom {
		t.Error("a command taken away outside the page still shows as typed")
	}
}

// A page out of sight shows what changed meanwhile once it is refreshed.
func TestAPageRefreshedLateShowsEveryChangeSince(t *testing.T) {
	k := testKit(t, "")
	p, other := layoutPage(t, k, "bar"), layoutPage(t, k, "bar")
	for _, path := range []string{"bar.dropdown-shadow", foreignKey} {
		if err := k.store.svc.SetByPath(path, map[string]any{"bar.dropdown-shadow": false, foreignKey: "Asia/Tokyo"}[path]); err != nil {
			t.Fatal(err)
		}
		other.refresh()
	}
	shadow := func(p *settingsPage) bool {
		return firstPart[*toggle](t, rowOf(t, p, "bar.dropdown-shadow").widget()).root.On()
	}
	if shadow(other) || !shadow(p) {
		t.Fatalf("the refreshed page reads %v, the other %v", shadow(other), shadow(p))
	}
	p.refresh()
	if shadow(p) {
		t.Error("the page refreshed late still shows what it held before")
	}
}

// The options of a launcher mode are built when it is first selected, and
// follow the config from then on as the page's rows do.
func TestOptionsBuiltLaterFollowTheConfig(t *testing.T) {
	k := testKit(t, "")
	p := layoutPage(t, k, "launcher-modes")
	c := firstPart[*launcherModeList](t, p)
	c.selected = config.LauncherModeSSH
	c.refresh()
	hosts := c.groups[groupOf(config.LauncherModeSSH)]
	at := slices.IndexFunc(hosts, func(r *fieldRow) bool { return r.path == "launcher.ssh.parse-hosts" })
	sw := firstPart[*toggle](t, hosts[at].widget()).root
	was := sw.On()
	if err := k.store.svc.SetByPath("launcher.ssh.parse-hosts", !was); err != nil {
		t.Fatal(err)
	}
	p.refresh()
	if sw.On() == was {
		t.Error("the option still shows what it held when it was built")
	}
}

// The previews over the wallpaper are painted again once it changes, though
// nothing else they show did.
func TestAnotherWallpaperRepaintsWhatStandsOnIt(t *testing.T) {
	k := testKit(t, "")
	p := layoutPage(t, k, "bar")
	painter := &countingPainter{}
	paintBackdropScreen(k.backdropFor(painter), 0)
	was := painter.invalidated
	if err := k.store.svc.SetByPath(foreignKey, "Asia/Tokyo"); err != nil {
		t.Fatal(err)
	}
	p.refresh()
	if painter.invalidated != was {
		t.Error("a change of another key repainted the backdrop")
	}
	if err := k.store.svc.SetByPath(wallpaperPath, "/other.png"); err != nil {
		t.Fatal(err)
	}
	p.refresh()
	if painter.invalidated == was {
		t.Error("another wallpaper left the backdrop as it was")
	}
}

// An edit of lys-wm's config, made on a page or in the file, reads again the
// rows of the key it changed alone.
func TestAnEditOfLysWMsConfigReachesOnlyItsRows(t *testing.T) {
	k := lysWMKit(t, sweepWMConfig)
	p := layoutPage(t, k, "wm-tiling")
	k.onWMChange = p.refresh
	var read []string
	for _, r := range p.rows {
		r.ctl = countedControl{r.ctl, func() { read = append(read, r.path) }}
	}
	cards := mustPartAt[*choiceCards](rowOf(t, p, "layout").ctl.widget())
	for _, c := range []struct {
		name, want string
		edit       func()
	}{
		{"an edit on the page", "scroll", func() { cards.choose("scroll") }},
		{"an edit of runtime.yaml", "tree", func() {
			writeFile(t, k.wm.file.Runtime(), "layout: tree\n")
			k.wm.reread()
			p.refresh()
		}},
	} {
		read = nil
		c.edit()
		if len(read) == 0 || slices.ContainsFunc(read, func(path string) bool { return path != "layout" }) {
			t.Errorf("%s read again %q, want the layout's row alone", c.name, read)
		}
		if cards.current != c.want {
			t.Errorf("%s shows %s, want %s", c.name, cards.current, c.want)
		}
		read = nil
		k.wm.reread()
		p.refresh()
		if len(read) != 0 {
			t.Errorf("after %s the same files read again %q", c.name, read)
		}
	}
}
