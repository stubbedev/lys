package settings

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/settings/internal/wmtest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAWorkspaceRuleIsACardTitledByItsNameNumberOrMatch(t *testing.T) {
	k, w, _, _ := wmKit(t, "workspaces:\n  - {id: 3, name: web}\n  - {id: 4}\n  - {match: single_tiled}\n")
	c := cardListFor(t, k, w, wmWorkspacesRow())
	var titles []string
	for _, cd := range c.cards {
		titles = append(titles, i18n.Unisolated(cd.title.Text()))
	}
	if want := []string{"web", "Workspace 4", "With one tiled window"}; !slices.Equal(titles, want) {
		t.Fatalf("titles %q, want %q", titles, want)
	}
}

func TestANewWorkspaceRuleTakesTheLowestFreeNumberAndKeepsUnknownKeys(t *testing.T) {
	k, w, fake, files := wmKit(t, "workspaces:\n  - {id: 1, name: web, frobnicate: 7}\n  - {id: 2}\n")
	c := cardListFor(t, k, w, wmWorkspacesRow())
	c.appendItem(c.spec.blank())
	got := fileText(t, files.runtime)
	if !strings.Contains(got, "id: 3") || !strings.Contains(got, "frobnicate: 7") || fake.checks == 0 {
		t.Fatalf("adding a rule wrote %q after %d checks", got, fake.checks)
	}
	if n := nextWorkspaceID([]map[string]any{{"id": int64(2)}, {"match": "any"}}); n != 1 {
		t.Errorf("the lowest free number is %d, want 1", n)
	}
}

func TestAWorkspaceRuleLysWMRefusesIsHeldAsADraft(t *testing.T) {
	k, w, fake, files := wmKit(t, "workspaces:\n  - {id: 1}\n")
	c := cardListFor(t, k, w, wmWorkspacesRow())
	fake.reject = "workspaces[1]: needs exactly one of id and match"
	c.appendItem(map[string]any{"id": int64(2), "match": "any"})
	noFile(t, files.runtime)
	if !failedWith(c.draft, locale.T().Get("settings-list-draft"), "needs exactly one of id and match") {
		t.Fatalf("the refused rule shows %q over %q (visible %v)", c.draft.Text(), c.draft.detail.Text(), c.draft.root.Visible())
	}
}

func TestAWorkspaceRuleTakesItsEditorsFromTheSchema(t *testing.T) {
	k, w, _, files := wmKit(t, "workspaces:\n  - {id: 1}\n")
	c := cardListFor(t, k, w, wmWorkspacesRow())
	openCard(c, 0)
	byLabel := map[string]control{}
	for i, f := range c.spec.fields {
		byLabel[f.label] = c.cards[0].controls[i]
	}
	if _, ok := partAt[*sidesEditor](byLabel["wm-workspaces-gaps-outer"].widget()); !ok {
		t.Errorf("gaps.outer takes %T, want the sides editor", byLabel["wm-workspaces-gaps-outer"])
	}
	if _, ok := partAt[*choiceEditor](byLabel["wm-workspaces-output"].widget()); !ok {
		t.Errorf("the output takes %T, want a choice of displays", byLabel["wm-workspaces-output"])
	}
	if _, ok := partAt[*choiceEditor](byLabel["wm-workspaces-on-created-empty"].widget()); !ok {
		t.Errorf("on_created_empty takes %T, want a choice of apps", byLabel["wm-workspaces-on-created-empty"])
	}
	layout, ok := partAt[*choiceControl](byLabel["wm-workspaces-layout"].widget())
	if !ok || layout.choice.unset == "" {
		t.Fatalf("the layout takes %T, want the inherit-or-pick choice", byLabel["wm-workspaces-layout"])
	}
	if got := shownValues(layout)[1:]; !slices.Equal(got, []string{"scroll", "tree"}) {
		t.Errorf("the layout offers %q", got)
	}
	sides := mustPartAt[*sidesEditor](byLabel["wm-workspaces-gaps-outer"].widget())
	sides.spins[0].OnValueChanged(12)
	if got := fileText(t, files.runtime); !strings.Contains(got, "outer:") {
		t.Fatalf("setting the top gap wrote %q", got)
	}
}

func TestAnAppCommandChoiceListsInstalledAppsByName(t *testing.T) {
	dockAppsFixture(t)
	choices := testKit(t, "").appCommands()
	i := slices.IndexFunc(choices, func(c choice) bool { return c.label == "Firefox" })
	if i < 0 || choices[i].value != "true" {
		t.Fatalf("the installed apps offered as commands: %+v", choices)
	}
	if slices.ContainsFunc(choices, func(c choice) bool { return c.label == "Hidden" }) {
		t.Error("an app hidden from launchers is offered")
	}
}

func TestScratchpadsAreCardsNamedByTheirKey(t *testing.T) {
	k, w, _, files := wmKit(t, "scratchpads:\n  term: {exec: foot, size: 80%x60%, frobnicate: 1}\n")
	c := cardListFor(t, k, w, wmScratchpadsRow())
	if len(c.cards) != 1 || mustPartAt[*liveText](c.cards[0].identity.widget()).root.Text() != "term" {
		t.Fatalf("%d cards", len(c.cards))
	}
	if err := c.fieldSlot(0, itemNameKey).set("console"); err != nil {
		t.Fatal(err)
	}
	got := fileText(t, files.runtime)
	if !strings.Contains(got, "console:") || !strings.Contains(got, "frobnicate: 1") || !strings.Contains(got, "exec: foot") {
		t.Fatalf("renaming wrote %q", got)
	}
	c.appendItem(c.spec.blank())
	if got := fileText(t, files.runtime); strings.Count(got, "exec:") != 1 || strings.Contains(got, `"":`) {
		t.Fatalf("an unnamed scratchpad was written: %q", got)
	}
}

func TestNamedItemsRefuseANamelessOrRepeatedItem(t *testing.T) {
	if _, err := namedItems([]map[string]any{{"exec": "foot"}}); err == nil {
		t.Error("an item without a name was taken")
	}
	if _, err := namedItems([]map[string]any{{"name": "a"}, {"name": "a"}}); err == nil {
		t.Error("a name given twice was taken")
	}
	var stored any
	s := namedItemsSlot(slotOf[map[string]any](memoryPlace(&stored, nil)))
	if err := s.set([]map[string]any{{"name": "b", "x": 1}, {"name": "a"}}); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"a": map[string]any{}, "b": map[string]any{"x": 1}}; !reflect.DeepEqual(stored, want) {
		t.Fatalf("stored %v, want %v", stored, want)
	}
	if got := s.shown(); got[0]["name"] != "b" || got[1]["name"] != "a" {
		t.Errorf("read back %v, want them as they were written", got)
	}
	if got := namedItemsSlot(slotOf[map[string]any](memoryPlace(&stored, nil))).shown(); got[0]["name"] != "a" || got[1]["name"] != "b" {
		t.Errorf("read anew %v, want the names in order", got)
	}
	if err := s.set(nil); err != nil || stored != nil {
		t.Errorf("no items left %v (%v), want the key dropped", stored, err)
	}
}

func TestAScratchpadSizeIsTwoPercentages(t *testing.T) {
	var stored any = "80%x60%"
	s := memoryPlace(&stored, nil)
	k := testKit(t, "")
	c := mustPartAt[*percentSizeEditor](newPercentSizeEditor(k, s, nil).widget())
	if c.sides[0].Value() != 80 || c.sides[1].Value() != 60 || c.unknown.Visible() {
		t.Fatalf("80%%x60%% shows %v by %v (unknown %v)", c.sides[0].Value(), c.sides[1].Value(), c.unknown.Visible())
	}
	c.sides[1].SetValue(45)
	c.write()
	if stored != "80%x45%" {
		t.Fatalf("stored %v", stored)
	}
	stored = "800x600"
	c.refresh()
	if !c.unknown.Visible() || stored != "800x600" {
		t.Errorf("a size of another form shows unknown %v and became %v", c.unknown.Visible(), stored)
	}
	for _, bad := range []string{"0%x50%", "101%x50%", "50%", "50%x"} {
		if _, _, ok := parsePercentSize(bad); ok {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestWorkspaceAndScratchpadCardsWriteWhatLysWMAccepts(t *testing.T) {
	wmtest.Need(t)
	k := testKit(t, "")
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	w, err := openWM(k, installedLysWM())
	if err != nil {
		t.Fatal(err)
	}
	k.wm = w
	ws := cardListFor(t, k, w, wmWorkspacesRow())
	ws.appendItem(ws.spec.blank())
	if ws.draft.root.Visible() {
		t.Fatalf("a new workspace rule is refused: %s", ws.draft.Text())
	}
	for key, v := range map[string]any{"layout": "scroll", "name": "web", "persistent": true} {
		if err := ws.fieldSlot(0, key).set(v); err != nil {
			t.Fatal(err)
		}
	}
	if err := nestedPlace(ws.fieldSlot(0, "gaps"), []string{"outer"}).set([]any{int64(1), int64(2), int64(3), int64(4)}); err != nil {
		t.Fatal(err)
	}
	if ws.draft.root.Visible() {
		t.Fatalf("lys-wm refuses the rule the card wrote: %s", ws.draft.Text())
	}
	sp := cardListFor(t, k, w, wmScratchpadsRow())
	sp.appendItem(map[string]any{"name": "term", "exec": "foot", "size": "80%x60%"})
	if sp.draft.root.Visible() {
		t.Fatalf("lys-wm refuses the scratchpad the card wrote: %s", sp.draft.Text())
	}
	if err := w.file.Check(nil); err != nil {
		t.Fatalf("lys-wm refuses what the cards wrote: %v", err)
	}
	ws.appendItem(map[string]any{"id": int64(0)})
	var rejected *wmconfig.RejectedError
	if !ws.draft.root.Visible() || !errors.As(w.file.Check([]wmconfig.Edit{{Path: []string{"workspaces"}, Value: []any{map[string]any{"id": 0}}}}), &rejected) {
		t.Errorf("workspace 0 is not refused: draft %q", ws.draft.Text())
	}
}

// A workspace rule's card title, "Workspace 1", was a heading, heavier
// than the row titles around it. A card's title reads as a row's title:
// the same size, weight and color.
func TestAWorkspaceRulesCardTitleReadsAsARowsTitle(t *testing.T) {
	faces := map[bool]render.Font{}
	for heavy, ttf := range map[bool][]byte{false: gomedium.TTF, true: gobold.TTF} {
		f, err := render.LoadFont(ttf)
		if err != nil {
			t.Fatal(err)
		}
		faces[heavy] = f
	}
	widget.SetFaceResolver(func(_ string, weight int) (render.Font, bool) { return faces[weight > 600], true })
	t.Cleanup(func() { widget.SetFaceResolver(nil) })
	k, w, _, _ := wmKit(t, "workspaces:\n  - {id: 4}\n")
	c := cardListFor(t, k, w, wmWorkspacesRow())
	text := c.cards[0].title.Text()
	row := k.row(text, "").withControl(c.widget())
	themed(k, widget.NewItemGroup(row))
	title := treetest.All[*widget.Label](row)[0]
	if title.Text() != text {
		t.Fatalf("the row's first label reads %q, not its title %q", title.Text(), text)
	}
	card := c.cards[0].title
	if cw, tw := card.Measure(widget.Row, -1).Nat, title.Measure(widget.Row, -1).Nat; cw != tw {
		t.Errorf("the card title is %dpx wide, the row's title of the same words %dpx", cw, tw)
	}
	if cc, tc := widget.CascadeColor(card), widget.CascadeColor(title); cc != tc {
		t.Errorf("the card title reads in %#08x, the row's title in %#08x", uint32(cc), uint32(tc))
	}
}
