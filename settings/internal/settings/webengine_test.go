package settings

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheWebEngineIsPickedByName(t *testing.T) {
	k := testKit(t, "")
	e := mustPartAt[*webEngineEditor](fieldControl(k, k.store, field(webEnginePath, webEngineRow)).widget())
	if e.pick.Selected() != 0 || e.custom.Visible() {
		t.Fatalf("the default engine shows as %d, custom %v", e.pick.Selected(), e.custom.Visible())
	}
	e.pick.OnSelect(1)
	if n, u := k.store.value(webEnginePath), k.store.value(webURLPath); n != webEngines[1].name || u != webEngines[1].url {
		t.Fatalf("picking %s stored %v %v", webEngines[1].name, n, u)
	}
	if e.custom.Visible() {
		t.Error("a listed engine shows the custom fields")
	}
	e.pick.OnSelect(len(webEngines))
	if !e.custom.Visible() {
		t.Fatal("Custom does not show the name and address")
	}
	if n := k.store.value(webEnginePath); n != webEngines[1].name {
		t.Errorf("choosing Custom rewrote the engine to %v", n)
	}
	e.inputs[0].root.SetText("Searx")
	e.inputs[1].root.SetText("https://searx.example/?q={query}")
	if n, u := k.store.value(webEnginePath), k.store.value(webURLPath); n != "Searx" || u != "https://searx.example/?q={query}" {
		t.Fatalf("the custom engine stored %v %v", n, u)
	}
	k2 := testKit(t, "launcher:\n  search:\n    web-engine: Mine\n    web-url: \"https://mine/?q={query}\"\n")
	e2 := mustPartAt[*webEngineEditor](fieldControl(k2, k2.store, field(webEnginePath, webEngineRow)).widget())
	if e2.pick.Selected() != len(webEngines) || !e2.custom.Visible() {
		t.Errorf("an unlisted engine shows as %d, custom %v", e2.pick.Selected(), e2.custom.Visible())
	}
}

func TestACustomSearchAddressIsTestedWithASampleQuery(t *testing.T) {
	k := testKit(t, "launcher:\n  search:\n    web-engine: Mine\n    web-url: \"https://mine.example/?q={query}\"\n")
	var opened []string
	k.openURI = func(uri string) error { opened = append(opened, uri); return nil }
	e := mustPartAt[*webEngineEditor](fieldControl(k, k.store, field(webEnginePath, webEngineRow)).widget())
	e.test()
	want := "https://mine.example/?q=lys+desktop"
	tr := locale.T()
	if len(opened) != 1 || opened[0] != want {
		t.Fatalf("opened %q, want %q", opened, want)
	}
	if got := e.tried.Text(); got != tr.Get("settings-web-engine-tested", i18n.Str("query", webSearchSample), i18n.Str("url", want)) || !e.tried.Visible() {
		t.Fatalf("shows %q", got)
	}
	k.openURI = func(string) error { return errors.New("no browser") }
	e.test()
	if e.tried.Visible() || !failedWith(e.problem, tr.Get("settings-web-engine-test-failed"), "no browser") {
		t.Fatalf("a failed open shows %q over %q, the tried line shown %v", e.problem.Text(), e.problem.detail.Text(), e.tried.Visible())
	}
	e.inputs[1].root.SetText("https://mine.example/?q=")
	opened = nil
	k.openURI = func(uri string) error { opened = append(opened, uri); return nil }
	e.test()
	if len(opened) != 0 || e.problem.root.Visible() || e.tried.Text() != tr.Get("settings-web-engine-no-query", i18n.Str("token", "{query}")) {
		t.Fatalf("an address without {query} opened %q and shows %q", opened, e.tried.Text())
	}
}

// The engine's choice sat under the row's label, unlike every choice
// beside it. It sits in the card's control column, ending on the edge the
// switches end on, and a custom engine's fields open under the row.
func TestTheWebEnginesChoiceSitsInTheControlColumn(t *testing.T) {
	win := laidOutPage(t, "launcher:\n  search:\n    web-engine: Mine\n    web-url: \"https://mine/?q={query}\"\n", "launcher-modes", 1664)
	e := partsIn[*webEngineEditor](win.page)
	if len(e) != 1 || !shown(e[0].custom) {
		t.Fatalf("%d engine editors, the custom fields shown %v", len(e), len(e) == 1 && shown(e[0].custom))
	}
	var row *fieldRow
	for _, r := range partsIn[*fieldRow](win.page) {
		if r.path == webEnginePath {
			row = r
		}
	}
	if row == nil || row.root.ControlFit() != widget.ItemControlColumn {
		t.Fatal("the engine's row holds its choice outside the control column")
	}
	pick, title := e[0].pick.Bounds(), treetest.WithClass(row.widget(), "title")[0].(*widget.Label).Bounds()
	if pick.Y >= title.Y+title.H {
		t.Errorf("the choice at %v sits under the title at %v", pick, title)
	}
	edge := -1
	for _, r := range partsIn[*fieldRow](win.page) {
		if sw, ok := partAt[*toggle](r.ctl.widget()); ok && shownIn(win.page, sw.widget()) {
			edge = sw.root.Bounds().X + sw.root.Bounds().W
		}
	}
	if pick.X+pick.W != edge {
		t.Errorf("the choice ends at %d, the switches at %d", pick.X+pick.W, edge)
	}
	if treetest.Contains(e[0].widget(), e[0].custom) {
		t.Error("the custom engine's fields sit in the control column")
	}
}
