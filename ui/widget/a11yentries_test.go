package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

// entry is what assistive technology reads of one entry of a menu or a
// pick list.
type entry struct {
	role      Role
	name      string
	enabled   bool
	checked   bool
	selected  bool
	expansion Expansion
}

func entriesOf(w Widget) []entry {
	var out []entry
	for _, k := range AppendAccessibleChildren(w, nil) {
		st := Describe(k)
		out = append(out, entry{st.Role, st.Name, st.Enabled, st.Checked, st.Selected, st.Expansion})
	}
	return out
}

func a11yMenuItems(ran *[]string) []MenuItem {
	run := func(what string) func() { return func() { *ran = append(*ran, what) } }
	return []MenuItem{
		{Label: "File", Kind: ItemHeader},
		{Label: "Open", OnClick: run("open")},
		MenuSeparator(),
		{Label: "Wrap", Kind: ItemCheck, Checked: true, OnClick: run("wrap")},
		{Label: "Dark", Kind: ItemRadio, OnClick: run("dark")},
		{Label: "Save", Disabled: true, OnClick: run("save")},
		{Label: "Recent", Items: []MenuItem{{Label: "a.txt", OnClick: run("a.txt")}}},
	}
}

func TestAMenuReadsAsItsRows(t *testing.T) {
	var ran []string
	m := NewMenu(TextFace{Font: testFace(t), Px: 14}, a11yMenuItems(&ran)...)
	want := []entry{
		{role: RoleLabel, name: "File", enabled: true},
		{role: RoleMenuItem, name: "Open", enabled: true},
		{role: RoleSeparator, enabled: true},
		{role: RoleCheckMenuItem, name: "Wrap", enabled: true, checked: true},
		{role: RoleRadioMenuItem, name: "Dark", enabled: true},
		{role: RoleMenuItem, name: "Save"},
		{role: RoleMenuItem, name: "Recent", enabled: true, expansion: ExpansionCollapsed},
	}
	if got := entriesOf(m); !slices.Equal(got, want) {
		t.Errorf("the menu reads as\n%+v\nwant\n%+v", got, want)
	}
	m.SubmenuOpened(6)
	want[6].expansion = ExpansionExpanded
	if got := entriesOf(m); !slices.Equal(got, want) {
		t.Errorf("with its submenu open the menu reads as\n%+v\nwant\n%+v", got, want)
	}
	m.SetEnabled(false)
	for _, e := range entriesOf(m) {
		if e.enabled {
			t.Errorf("a disabled menu's %q reads as enabled", e.name)
		}
	}
}

// The focus reads as the highlighted row, and as the menu while no row
// is highlighted.
func TestAMenusFocusIsItsHighlightedRow(t *testing.T) {
	var ran []string
	m := NewMenu(TextFace{Font: testFace(t), Px: 14}, a11yMenuItems(&ran)...)
	if got := AccessibleFocusOf(m); got != Widget(m) {
		t.Errorf("without a highlight the focus reads as %T", got)
	}
	m.KeyAction(KeyDown, 0)
	if got := Describe(AccessibleFocusOf(m)).Name; got != "Open" {
		t.Errorf("after Down the focus reads as %q, want the first row that takes keys", got)
	}
	if l := NewLabel(TextFace{Font: testFace(t), Px: 14}, "plain", 0); AccessibleFocusOf(l) != Widget(l) {
		t.Error("a widget without entries does not read as its own focus")
	}
}

// A live update keeps a row the object it was, so assistive technology
// hears what changed rather than a new menu.
func TestAMenuUpdateKeepsItsRowsTheObjectsTheyWere(t *testing.T) {
	m := NewMenu(TextFace{Font: testFace(t), Px: 14}, MenuItem{Label: "a"}, MenuItem{Label: "b"}, MenuItem{Label: "c"})
	before := AppendAccessibleChildren(m, nil)
	m.SetItems(MenuItem{Label: "a"}, MenuItem{Label: "B"})
	after := AppendAccessibleChildren(m, nil)
	if !slices.Equal(after, before[:2]) {
		t.Error("an update replaced the rows")
	}
	if got := Describe(after[1]).Name; got != "B" {
		t.Errorf("the updated row reads as %q, want B", got)
	}
	m.SetItems(MenuItem{Label: "a"}, MenuSeparator())
	if got := AppendAccessibleChildren(m, nil); got[1] == after[1] || RoleOf(got[1]) != RoleSeparator || RoleOf(after[1]) != RoleMenuItem {
		t.Error("a row that became a separator is still the object that served an entry's interfaces")
	}
}

// An assistive technology's click on a row runs it as the user's does,
// and on a row that takes no input runs nothing.
func TestAClickOnAMenuRowActivatesIt(t *testing.T) {
	var ran []string
	m := NewMenu(TextFace{Font: testFace(t), Px: 14}, a11yMenuItems(&ran)...)
	dismissed, opened := 0, -1
	m.OnDismiss = func() { dismissed++ }
	m.OnSubmenu = func(i int, _ []MenuItem) { opened = i }
	rows := AppendAccessibleChildren(m, nil)
	click := func(i int) { rows[i].(Clicker).ClickAt(Point{}) }
	for _, i := range []int{0, 2, 5} {
		click(i)
	}
	if len(ran) != 0 || dismissed != 0 {
		t.Errorf("clicks on a caption, a separator and a disabled row ran %v and dismissed %d times", ran, dismissed)
	}
	click(1)
	click(3)
	if !slices.Equal(ran, []string{"open", "wrap"}) || dismissed != 2 || m.Items()[3].Checked {
		t.Errorf("ran %v, dismissed %d times, Wrap checked %t", ran, dismissed, m.Items()[3].Checked)
	}
	if click(6); opened != 6 {
		t.Errorf("a click on the submenu's row opened %d, want 6", opened)
	}
	m.SetItems(MenuItem{Label: "only", OnClick: func() { ran = append(ran, "only") }})
	if click(6); len(ran) != 2 {
		t.Errorf("a click on a row an update dropped ran %v", ran[2:])
	}
}

// A stack resolves a click on a row of its visible level as it does the
// pointer's: into a submenu, back out of it, and away with a leaf.
func TestAClickOnAMenuStacksRowNavigates(t *testing.T) {
	var ran []string
	s := NewMenuStack(TextFace{Font: testFace(t), Px: 14}, a11yMenuItems(&ran)...)
	dismissed := 0
	s.OnDismiss = func() { dismissed++ }
	click := func(i int) { AppendAccessibleChildren(s.Top(), nil)[i].(Clicker).ClickAt(Point{}) }
	if click(6); s.Depth() != 2 {
		t.Fatalf("a click on the submenu's row shows level %d, want 2", s.Depth())
	}
	if got := AccessibleFocusOf(s); got != Widget(s.Top()) {
		t.Errorf("the slid-to level's focus reads as %T, want the level", got)
	}
	if click(0); s.Depth() != 1 || dismissed != 0 {
		t.Fatalf("the back row shows level %d and dismissed %d times", s.Depth(), dismissed)
	}
	if click(1); dismissed != 1 || !slices.Equal(ran, []string{"open"}) {
		t.Errorf("a leaf ran %v and dismissed %d times", ran, dismissed)
	}
}

// A pick list reads as its headings and options, the highlighted one
// selected and the focus; under a search row the entry keeps the focus.
func TestAPickListReadsAsItsOptions(t *testing.T) {
	face := TextFace{Font: testFace(t), Px: 14}
	groups := []CommandGroup{
		{Heading: "Warm", Items: []CommandItem{{Label: "Red"}, {Label: "Ochre", Disabled: true}}},
		{Items: []CommandItem{{Label: "Blue"}}},
	}
	want := []entry{
		{role: RoleLabel, name: "Warm", enabled: true},
		{role: RoleOption, name: "Red", enabled: true},
		{role: RoleOption, name: "Ochre"},
		{role: RoleSeparator, enabled: true},
		{role: RoleOption, name: "Blue", enabled: true, selected: true},
	}
	list := NewCommandList(face, groups...)
	list.KeyAction(KeyDown, 0)
	if got := entriesOf(list); !slices.Equal(got, want) {
		t.Errorf("the list reads as\n%+v\nwant\n%+v", got, want)
	}
	if got := Describe(AccessibleFocusOf(list)).Name; RoleOf(list) != RoleList || got != "Blue" {
		t.Errorf("the %v's focus reads as %q, want the list's Blue", RoleOf(list), got)
	}

	search := NewCommand(face, "Search...", groups...)
	search.InterceptKey(search.FocusTarget(), KeyDown, 0)
	kids := entriesOf(search)
	if RoleOf(search) != RoleNone || kids[0].role != RoleEntry || !slices.Equal(kids[1:], want) {
		t.Errorf("a searched list reads as a %v of\n%+v\nwant the entry and\n%+v", RoleOf(search), kids, want)
	}
	if got := AccessibleFocusOf(search.FocusTarget()); got != search.FocusTarget() {
		t.Errorf("the search entry's focus reads as %T", got)
	}
	search.SetQuery("zzz")
	if got := entriesOf(search); len(got) != 2 || got[1].role != RoleLabel {
		t.Errorf("no match reads as %+v, want the entry and the empty state", got)
	}
}

// Reading a menu's rows into a buffer that holds them allocates nothing.
func TestReadingAMenusRowsAllocatesNothing(t *testing.T) {
	var ran []string
	m := NewMenu(TextFace{Font: testFace(t), Px: 14}, a11yMenuItems(&ran)...)
	SizeWithin(m, Size{W: 300, H: 300})
	m.Arrange(render.Rect{W: 300, H: 300})
	buf := AppendAccessibleChildren(m, nil)
	if got := testbuild.AllocsPerRun(20, func() { buf = AppendAccessibleChildren(m, buf[:0]) }); got != 0 {
		t.Errorf("%.0f allocations a read, want none", got)
	}
}

// Every trigger of a pick list reads as collapsed or expanded, and its
// action, as the bridge performs it, opens the list and closes it. A list
// that closes by itself, or that a newer one replaced, says so too.
func TestAPickListsTriggerReadsWhetherItsListShows(t *testing.T) {
	face := TextFace{Font: testFace(t), Px: 14}
	dropdown := NewDropdown(face, []string{"Light", "Dark"}, 0)
	combobox := NewCombobox(face.Font, "Pick", ComboboxOption[string]{Value: "a", Label: "A"})
	entry := NewComboboxEntry(face, ComboboxOption[string]{Value: "a", Label: "A"})
	for _, tc := range []struct {
		name    string
		root    Widget
		trigger Widget
		click   func()
		reopen  func()
	}{
		{"dropdown", dropdown, dropdown, func() { dropdown.ClickAt(Point{}) }, nil},
		{"combobox", combobox, combobox.trigger, func() { combobox.trigger.ClickAt(Point{}) }, nil},
		{"combobox entry", entry, entry, entry.AccessibleActivate, entry.Open},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &fakeSurfaceHost{}
			SetSurfaceHost(tc.root, host)
			arrangeTree(t, tc.root, 300, 40)
			marked := a11yMarks(t)
			reads := func(when string, want Expansion) {
				t.Helper()
				if got := Describe(tc.trigger).Expansion; got != want {
					t.Errorf("%s the trigger reads %v, want %v", when, got, want)
				}
				if !marked() {
					t.Errorf("nothing marked the change %s", when)
				}
			}
			if got := Describe(tc.trigger).Expansion; got != ExpansionCollapsed {
				t.Fatalf("before a click the trigger reads %v, want collapsed", got)
			}
			tc.click()
			reads("after a click", ExpansionExpanded)
			tc.click()
			reads("after a second click", ExpansionCollapsed)
			if len(host.popovers) != 1 || host.closed != 1 {
				t.Errorf("two clicks opened %d lists and closed %d, want one", len(host.popovers), host.closed)
			}
			tc.click()
			reads("after a third click", ExpansionExpanded)
			if tc.reopen != nil {
				tc.reopen()
				host.opts[len(host.opts)-2].OnClosed()
				reads("once a newer list replaced the first", ExpansionExpanded)
			}
			host.opts[len(host.opts)-1].OnClosed()
			reads("once the list closed by itself", ExpansionCollapsed)
		})
	}
}
