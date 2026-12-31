package settings

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/accounts"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func longPress(root widget.Widget, target widget.Boundser) bool {
	r, p := treetest.Pointer(root, target, 800, 600)
	return r.Gesture(widget.Gesture{Kind: widget.GestureLongPress, Phase: widget.GestureEnd, At: p, Fingers: 1})
}

func labels(items []widget.MenuItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Label
	}
	return out
}

func rowTitled(t *testing.T, root widget.Widget, title string) *settingRow {
	t.Helper()
	for _, r := range partsIn[*settingRow](root) {
		if r.Title() == title {
			return r
		}
	}
	t.Fatalf("no row titled %q", title)
	return nil
}

func TestAPageLinkOpensItsPageFromItsMenuTheMenuKeyAndALongPress(t *testing.T) {
	k := testKit(t, "")
	k.nav = layout(config.Defaults(), bothParts)
	var opened []string
	k.openPage = func(id string) { opened = append(opened, id) }
	link, ok := k.pageLinkRow(pageLink{"wm-keyboard", "settings-region-link-keyboard-detail"})
	if !ok {
		t.Fatal("no link to the keyboard page")
	}
	plain := k.row("Plain", "")
	root, host := rowGroup(link.widget(), plain)
	want := []menuEntry{{locale.T().Get("settings-row-open"), true}}

	rightClick(root, link.root.Item)
	menuKey(t, root, link.widget())
	if !longPress(root, link.root.Item) {
		t.Fatal("a long press on the link took no menu")
	}
	for i := range 3 {
		if got := menuEntries(host.menus[i]); !slices.Equal(got, want) {
			t.Fatalf("menu %d of the link is %v, want %v", i, got, want)
		}
	}
	menuRow(t, host.menus[0], want[0].label).OnClick()
	if !slices.Equal(opened, []string{"wm-keyboard"}) {
		t.Errorf("Open opened %q, want the keyboard page", opened)
	}

	if longPress(root, plain.Item) {
		t.Error("a long press on a row without a command was taken")
	}
	rightClick(root, plain.Item)
	if len(host.menus) != 3 {
		t.Errorf("a row without a command opened %v", host.menus[3:])
	}
}

func TestASearchResultOpensItsSettingFromItsMenu(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), (&fakeAfter{}).after)
	w.focus = func(widget.Widget) {}
	searchFor(t, w.search, "tearing mode")
	w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
	items := w.results.rows()[0].root.menuItems()
	if got, want := labels(items), []string{locale.T().Get("settings-row-open")}; !slices.Equal(got, want) {
		t.Fatalf("a search result offers %q, want %q", got, want)
	}
	items[0].OnClick()
	if w.pageID != displaysID {
		t.Errorf("Open shows page %q, want %q", w.pageID, displaysID)
	}
}

func TestADisclosureRowsMenuShowsAndHidesItsDetails(t *testing.T) {
	k := testKit(t, "")
	row := k.row("Row", "")
	open := false
	k.rowDisclosure(row, false, func(o bool) { open = o })
	root, host := rowGroup(row)
	tr := locale.T()

	rightClick(root, row.Item)
	if got, want := labels(lastMenu(t, host, 1)), []string{tr.Get("settings-card-expand")}; !slices.Equal(got, want) {
		t.Fatalf("a closed disclosure row offers %q, want %q", got, want)
	}
	lastMenu(t, host, 1)[0].OnClick()
	if !open {
		t.Fatal("Show details left the row closed")
	}
	rightClick(root, row.Item)
	if got, want := labels(lastMenu(t, host, 2)), []string{tr.Get("settings-card-collapse")}; !slices.Equal(got, want) {
		t.Fatalf("an open disclosure row offers %q, want %q", got, want)
	}
	lastMenu(t, host, 2)[0].OnClick()
	if open {
		t.Error("Hide details left the row open")
	}
}

func TestPictureCardsOfferEachChoiceAsARadioEntry(t *testing.T) {
	const path = "styling.appearance"
	k := testKit(t, "")
	row := newFieldRow(k, k.store, field(path, pictureChoice(appearancePictures)))
	cards := mustPartAt[*choiceCards](row.ctl.widget())
	root, host := rowGroup(row.widget())
	rightClick(root, cards.cards[0])
	items := lastMenu(t, host, 1)
	if len(items) <= len(cards.cards) {
		t.Fatalf("the cards' row offers %q, want a radio entry per card first", labels(items))
	}
	for i, card := range cards.cards {
		it := items[i]
		if it.Label != card.label || it.Kind != widget.ItemRadio || it.Checked != (card.value == cards.current) {
			t.Errorf("entry %d is %q kind %v checked %v, want %q checked %v", i, it.Label, it.Kind, it.Checked, card.label, card.value == cards.current)
		}
	}
	if items[len(cards.cards)].Kind != widget.ItemSeparator {
		t.Errorf("the choices are not set apart from the row's commands: %q", labels(items))
	}
	dark := slices.IndexFunc(cards.cards, func(c *choiceCard) bool { return c.value == string(config.AppearanceDark) })
	items[dark].OnClick()
	if v := k.store.value(path); v != "dark" {
		t.Errorf("choosing Dark stored %v", v)
	}
}

func TestAGridCellsMenuResetsThatCellAlone(t *testing.T) {
	const m = "modules.network"
	k := testKit(t, "")
	g := mustPartAt[*cellGrid](fieldControl(k, k.store, pageRow(t, "network", m+".wifi-disabled-icon")).widget())
	root, host := hosted(g)
	cell := g.cells[1]
	reset := locale.T().Get("settings-reset-setting")

	rightClick(root, cell.ctl.widget().(widget.Boundser))
	if got, want := menuEntries(lastMenu(t, host, 1)), []menuEntry{{reset, false}}; !slices.Equal(got, want) {
		t.Fatalf("a cell at its default offers %v, want %v", got, want)
	}
	if err := k.store.set(cell.spec.path, symbolic.Close); err != nil {
		t.Fatal(err)
	}
	g.refresh()
	rightClick(root, cell.ctl.widget().(widget.Boundser))
	items := lastMenu(t, host, 2)
	if got, want := menuEntries(items), []menuEntry{{reset, true}}; !slices.Equal(got, want) {
		t.Fatalf("a changed cell offers %v, want %v", got, want)
	}
	if err := k.store.set(g.cells[0].spec.path, "ld-y-symbolic"); err != nil {
		t.Fatal(err)
	}
	items[0].OnClick()
	if !k.store.isDefault(cell.spec.path) || k.store.isDefault(g.cells[0].spec.path) {
		t.Errorf("Reset left the cell at %v and the other at %v, want the cell alone reset", k.store.value(cell.spec.path), k.store.value(g.cells[0].spec.path))
	}

	heading := treetest.All[*widget.Label](g)[0]
	rightClick(root, heading)
	if len(host.menus) != 2 {
		t.Errorf("a right click off every cell opened %v", host.menus[2:])
	}
}

func TestACardsHeaderOffersItsButtonsAndSwitch(t *testing.T) {
	const path = "modules.systray.overrides"
	k := testKit(t, "")
	_ = k.store.set(path, []any{map[string]any{"name": "discord"}})
	c := cardListFor(t, k, k.store, field(path, trayOverrideList))
	root, host := hosted(c.widget())
	header := c.cards[0].root.Children()[0].(*commandBox)
	removeLabel := locale.T().Get("settings-list-remove")
	i := slices.IndexFunc(header.Children(), func(w widget.Widget) bool { return widget.Describe(w).Name == removeLabel })
	if i < 0 {
		t.Fatal("the card's header has no remove button")
	}
	if !longPress(root, header.Children()[i].(widget.Boundser)) {
		t.Fatal("a long press on the card's header took no menu")
	}
	rightClick(root, header.Children()[i].(widget.Boundser))
	items := lastMenu(t, host, 2)
	if !slices.Equal(labels(host.menus[0]), labels(items)) {
		t.Fatalf("a long press offers %q, a right click %q", labels(host.menus[0]), labels(items))
	}
	menuRow(t, items, removeLabel).OnClick()
	if got, _ := k.store.value(path).([]any); len(got) != 0 {
		t.Errorf("Remove left %v", got)
	}
}

func TestAPaletteColoursMenuResetsItWhileItIsOverridden(t *testing.T) {
	k, w, _, _ := wmKit(t, "")
	p := mustPartAt[*paletteGrid](fieldControl(k, w, wmPaletteRow()).widget())
	root, host := hosted(p.widget())
	label := locale.T().Get("wm-palette-reset")
	red := func() widget.Boundser { return &paletteSwatch(t, p, "red").root }

	rightClick(root, red())
	if got, want := menuEntries(lastMenu(t, host, 1)), []menuEntry{{label, false}}; !slices.Equal(got, want) {
		t.Fatalf("a built-in colour offers %v, want %v", got, want)
	}
	paletteSwatch(t, p, "red").root.OnColorSet(render.RGBA(0, 255, 0, 255))
	rightClick(root, red())
	items := lastMenu(t, host, 2)
	if got, want := menuEntries(items), []menuEntry{{label, true}}; !slices.Equal(got, want) {
		t.Fatalf("an overridden colour offers %v, want %v", got, want)
	}
	items[0].OnClick()
	if paletteResetsShown(t, p)["red"] {
		t.Error("Reset left red overridden")
	}
}

func TestAnEnumSetsRowOffersItsMovesAndItsSwitch(t *testing.T) {
	k := testKit(t, "")
	var stored any = []any{"close"}
	c := newEnumSet(k, slotOf[[]string](memoryPlace(&stored, nil)), windowButtons)
	root, host := hosted(c.widget())
	tr := locale.T()
	rightClick(root, c.switches["close"])
	items := lastMenu(t, host, 1)
	want := []menuEntry{{tr.Get("settings-list-move-up"), false}, {tr.Get("settings-list-move-down"), true}, {c.labels["close"], true}}
	if got := menuEntries(items); !slices.Equal(got, want) {
		t.Fatalf("the first row offers %v, want %v", got, want)
	}
	if it := items[2]; it.Kind != widget.ItemCheck || !it.Checked {
		t.Fatalf("the switch's entry is kind %v checked %v, want a checked check entry", it.Kind, it.Checked)
	}
	items[2].OnClick()
	if got := stored.([]any); len(got) != 0 {
		t.Errorf("unchecking close stored %v", got)
	}
}

func TestAnAlertSoundsRowChoosesAndPlaysItFromItsMenu(t *testing.T) {
	k := testKit(t, "")
	e := alertList(t, k, "bell", "message-new-instant")
	root, host := hosted(e.widget())
	name := soundLabel("bell")
	row := rowTitled(t, e.widget(), name)
	rightClick(root, row.Item)
	items := lastMenu(t, host, 1)
	if got, want := labels(items), []string{name, locale.T().Get("settings-sound-alert-play") + ": " + name}; !slices.Equal(got, want) {
		t.Fatalf("an alert sound's row offers %q, want %q", got, want)
	}
	if items[0].Kind != widget.ItemRadio || items[0].Checked {
		t.Fatalf("the sound's entry is kind %v checked %v, want an unchecked radio entry", items[0].Kind, items[0].Checked)
	}
	items[0].OnClick()
	if got := e.checked(); !slices.Equal(got, []string{"bell"}) {
		t.Errorf("choosing the sound checks %q", got)
	}
}

func TestUserRowsOfferTheAccountCommands(t *testing.T) {
	k := testKit(t, "")
	pickers := &fakePickers{}
	k.pickers = pickers
	self := accounts.Account{Name: "alice", UID: 1000, FullName: "Alice"}
	bob := accounts.Account{Name: "bob", UID: 1001, FullName: "Bob"}
	p := &usersPanel{k: k, self: &self, admin: gapBox(widget.Column)}
	p.root = rootBox{gapBox(widget.Column), owned{p}}
	p.people = p.newPeopleList()
	p.admin.Append(p.people.rows, false)
	p.showAdmin(otherUsersListing{users: []accounts.Account{self, bob}})
	root, host := hosted(p.admin)
	tr := locale.T()

	rightClick(root, rowTitled(t, p.admin, "Bob").Item)
	items := lastMenu(t, host, 1)
	if got, want := labels(items), []string{tr.Get("settings-row-open"), tr.Get("settings-users-edit-remove")}; !slices.Equal(got, want) {
		t.Fatalf("another user's row offers %q, want %q", got, want)
	}
	items[1].OnClick()
	if n := len(pickers.dialogs); n != 1 || pickers.dialogs[0].Title != tr.Get("settings-users-remove-title", i18n.Str("name", "Bob")) {
		t.Fatalf("Remove User opened %d dialogs, want the question about Bob", n)
	}
	items[0].OnClick()
	if n := len(pickers.dialogs); n != 2 || pickers.dialogs[1].Title != "Bob" {
		t.Fatalf("Open opened %d dialogs, want Bob's details", n)
	}

	rightClick(root, rowTitled(t, p.admin, "Alice").Item)
	if got, want := labels(lastMenu(t, host, 2)), []string{tr.Get("settings-users-password-change")}; !slices.Equal(got, want) {
		t.Errorf("the user's own row offers %q, want %q", got, want)
	}
}
