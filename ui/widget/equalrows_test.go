package widget

import (
	"maps"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// costs is what change owes root: the marks of damage it leaves.
func costs(change func()) uint64 {
	was := DamageGeneration()
	change()
	return DamageGeneration() - was
}

func TestACommandKeepsTheRowsOfItemsThatLookAsTheyDid(t *testing.T) {
	icon := testDot()
	var picked string
	groups := func(version string, labels ...string) []CommandGroup {
		g := CommandGroup{Heading: "Group"}
		for _, l := range labels {
			g.Items = append(g.Items, CommandItem{Label: l, Icon: icon, Check: CommandUnchecked, OnSelect: func() { picked = version + l }})
		}
		return []CommandGroup{g}
	}
	groups("", "a")
	c := NewCommand(TextFace{Font: entryFace(t), Px: 14}, "", groups("old ", "a", "b", "c")...)
	arrangeTree(t, c, 300, 300)
	c.moveHighlight(1)
	a, b := c.rows[0], c.rows[1]
	if n := costs(func() { c.SetGroups(groups("new ", "a", "b", "c")...) }); n != 0 {
		t.Errorf("the same items cost %d marks of damage", n)
	}
	if c.highlight != 1 {
		t.Errorf("row %d is highlighted, want the one that was", c.highlight)
	}
	if c.pick(); picked != "new b" {
		t.Errorf("it ran %q, want what the item runs now", picked)
	}
	c.SetGroups(groups("", "b", "x", "a")...)
	if c.rows[0] != b || c.rows[2] != a || c.highlight != 0 {
		t.Errorf("rows that stay are built anew, or row %d is highlighted", c.highlight)
	}
	if got := shownLabels(c); !slices.Equal(got, []string{"b", "x", "a"}) {
		t.Errorf("it shows %v", got)
	}
	c.SetQuery("x")
	c.SetGroups(groups("", "b", "x", "a")...)
	if got := shownLabels(c); c.Query() != "" || len(got) != 3 {
		t.Errorf("the query is %q after and %v shows", c.Query(), got)
	}
}

func TestAnOpenDropdownStaysOpenOverTheRowsItHas(t *testing.T) {
	face := TextFace{Font: entryFace(t), Px: 14}
	dot := NewDropdownIcon("dot", func() Widget { return testDot() })
	rows := func() []DropdownRow {
		return []DropdownRow{{Label: "Group", Header: true}, {Label: "a", Leading: dot}, {Label: "b", Detail: "more"}}
	}
	for _, tc := range []struct {
		name     string
		rows     []DropdownRow
		selected int
		open     bool
		checked  []bool
	}{
		{"the same", rows(), 1, true, []bool{true, false}},
		{"another is selected", rows(), 2, true, []bool{false, true}},
		{"another icon", append(rows()[:1], DropdownRow{Label: "a", Leading: NewDropdownIcon("dot", func() Widget { return testDot() })}, rows()[2]), 1, false, nil},
		{"another detail", append(rows()[:2], DropdownRow{Label: "b"}), 1, false, nil},
		{"one less", rows()[:2], 1, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, host := hostDropdown(t, NewDropdownRows(face, rows(), 1))
			d.Open()
			list := openedList(t, d, host)
			d.SetRows(tc.rows, tc.selected)
			if d.Opened() != tc.open || d.Selected() != tc.selected {
				t.Fatalf("open %t with %d selected", d.Opened(), d.Selected())
			}
			for i, want := range tc.checked {
				if got := list.rows[i].item.Check == CommandChecked; got != want {
					t.Errorf("row %d of the list is checked: %t", i, got)
				}
			}
		})
	}
}

func TestADropdownSeesARowItsCallerChangedInPlace(t *testing.T) {
	rows := []DropdownRow{{Label: "a"}, {Label: "b"}}
	d := NewDropdownRows(TextFace{Font: entryFace(t), Px: 14}, rows, 0)
	for _, label := range []string{"c", "d"} {
		rows[0].Label = label
		if d.SetRows(rows, 0); d.Selection() != label || d.Items()[0] != label {
			t.Errorf("it shows %q of %v, want %q", d.Selection(), d.Items(), label)
		}
	}
}

func TestAMenuTakesWhatItsRowsRunNow(t *testing.T) {
	ran := ""
	items := func(version string, wrap bool) []MenuItem {
		return []MenuItem{
			{Label: "Open", OnClick: func() { ran = version + "open" }},
			{Label: "Share", Items: []MenuItem{{Label: "Mail", OnClick: func() { ran = version + "mail" }}, {Label: "Wrap", Kind: ItemCheck, Checked: wrap, OnClick: func() {}}}},
		}
	}
	face := TextFace{Font: entryFace(t), Px: 14}
	m := NewMenu(face, items("old ", false)...)
	arrangeTree(t, m, 300, 300)
	if n := costs(func() { m.SetItems(items("new ", true)...) }); n != 0 {
		t.Errorf("rows that show the same cost %d marks of damage", n)
	}
	if m.clickRow(0); ran != "new open" {
		t.Errorf("it ran %q", ran)
	}
	if n := costs(func() { m.SetItems(MenuItem{Label: "Open", Disabled: true}, items("", true)[1]) }); n == 0 {
		t.Error("a row that is disabled now cost nothing")
	}

	s := NewMenuStack(face, items("old ", false)...)
	layStack(s)
	s.ClickAt(stackRow(s, 1))
	layStack(s)
	if n := costs(func() { s.SetItems(items("new ", false)...) }); n != 0 || s.Depth() != 2 {
		t.Errorf("the same tree cost %d marks of damage and left %d levels", n, s.Depth())
	}
	if s.ClickAt(stackRow(s, 1)); ran != "new mail" {
		t.Errorf("the submenu ran %q", ran)
	}
	if s.SetItems(items("", true)...); s.Depth() != 1 {
		t.Error("a tree that shows another submenu is not back at its root")
	}
}

func TestTheSameMatchesKeepTheHighlight(t *testing.T) {
	c := NewComboEntry(TextFace{Font: entryFace(t), Px: 14}, []string{"apple", "apricot", "banana"}, "")
	arrangeTree(t, c, 300, 100)
	c.InsertRune('a')
	c.KeyAction(KeyDown, 0)
	if n := costs(func() { c.SetItems([]string{"apple", "apricot", "cherry"}) }); n != 0 || c.completeSel != 1 {
		t.Errorf("the same matches cost %d marks of damage and highlight %d", n, c.completeSel)
	}
	if c.SetItems([]string{"apple", "avocado"}); c.completeSel != 0 || !slices.Equal(c.complete, []string{"apple", "avocado"}) {
		t.Errorf("%v show with %d highlighted", c.complete, c.completeSel)
	}
}

func TestATypedListSortedAnewKeepsItsRows(t *testing.T) {
	spy := newRecycleSpy()
	l, items := newTypedTestList(spy, 8)
	l.Select(2)
	frame := func() { arrangeTree(t, l, 100, 400); CollectDamage(l) }
	frame()
	spy.setups, spy.binds, spy.unbinds = 0, 0, 0
	l.SetSort(func(a, b int) int { return b - a })
	frame()
	if spy.setups+spy.binds+spy.unbinds != 0 {
		t.Errorf("%d rows are built, %d bound and %d unbound for the same items in another order", spy.setups, spy.binds, spy.unbinds)
	}
	if got, _ := l.SelectedItem(); got != 2 || l.Selected() != 5 {
		t.Errorf("item %d at %d is selected", got, l.Selected())
	}
	for i, r := range l.realized() {
		if got := spy.items[r.row]; got != 7-i {
			t.Errorf("row %d shows %d", i, got)
		}
	}
	if n := costs(func() { l.AddFilter(func(int) bool { return true }) }); n != 0 {
		t.Errorf("a filter that hides none costs %d marks of damage", n)
	}
	items.Notify()
	if frame(); spy.binds != 8 || spy.setups != 0 {
		t.Errorf("a change nobody tells more of binds %d of 8 rows and builds %d", spy.binds, spy.setups)
	}
}

func TestAColumnViewKeepsTheRowsAFilterLeaves(t *testing.T) {
	built := 0
	cols := []TableColumn[int]{{Title: "n", Cell: func(int) Widget { built++; return NewSpacer(10, 10) }, Sort: func(a, b int) int { return a - b }}}
	v := NewColumnView(TextFace{Font: entryFace(t), Px: 14}, SliceModel[int]{1, 2, 3}, cols)
	arrangeTree(t, v, 200, 200)
	built = 0
	if n := costs(func() {
		v.SetFilter(func(n int) bool { return n < 9 })
		v.SetFilter(nil)
	}); n != 0 || built != 0 {
		t.Errorf("filters that hide none cost %d marks of damage and build %d cells", n, built)
	}
	v.SetFilter(func(n int) bool { return n > 1 })
	arrangeTree(t, v, 200, 200)
	if v.Rows() != 2 || built != 0 {
		t.Errorf("%d rows show and %d cells are built", v.Rows(), built)
	}
}

// builtColumns are sortable columns of a table, each counting the cells it
// builds in built under its ID.
func builtColumns(built map[string]int, ids ...string) []TableColumn[int] {
	cols := make([]TableColumn[int], len(ids))
	for i, id := range ids {
		cols[i] = TableColumn[int]{
			ID: id, Title: id,
			Cell: func(int) Widget { built[id]++; return NewSpacer(10, 10) },
			Sort: func(a, b int) int { return a - b },
		}
	}
	return cols
}

func rowWidgets(v *ColumnView[int]) map[int]Widget {
	out := map[int]Widget{}
	for _, r := range v.list.realized() {
		out[v.Row(r.idx)] = r.row
	}
	return out
}

func TestAColumnViewInAnotherOrderKeepsItsRows(t *testing.T) {
	model := NewTypedItems(1, 2, 3, 4)
	for _, tc := range []struct {
		name   string
		change func(v *ColumnView[int])
		order  []int
		built  int
		// selected is where the item 2, which was selected, is.
		selected int
	}{
		{"sorted the other way", func(v *ColumnView[int]) { v.SortBy(0, Descending) }, []int{4, 3, 2, 1}, 0, 2},
		{"filtered", func(v *ColumnView[int]) { v.SetFilter(func(n int) bool { return n%2 == 0 }) }, []int{2, 4}, 0, 0},
		{"in a window that has some of them", func(v *ColumnView[int]) { v.SetWindow(1, 2) }, []int{2, 3}, 0, 0},
		{"in a window that lacks the one selected", func(v *ColumnView[int]) { v.SetWindow(2, 2) }, []int{3, 4}, 0, -1},
		{"filtered to none and back", func(v *ColumnView[int]) {
			v.SetFilter(func(int) bool { return false })
			v.SetFilter(nil)
		}, []int{1, 2, 3, 4}, 4, -1},
		{"with an item more in its model", func(v *ColumnView[int]) {
			model.Insert(0, 5)
			v.SortBy(0, Descending)
		}, []int{5, 4, 3, 2, 1}, 5, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			built := map[string]int{}
			v := NewColumnView(TextFace{Font: entryFace(t), Px: 14}, model, builtColumns(built, "n"))
			arrangeTree(t, v, 200, 400)
			v.list.Select(1)
			was := rowWidgets(v)
			clear(built)
			tc.change(v)
			arrangeTree(t, v, 200, 400)
			var order []int
			for i := range v.Rows() {
				order = append(order, v.Row(i))
			}
			if !slices.Equal(order, tc.order) || built["n"] != tc.built {
				t.Errorf("%v shows for %d cells built, want %v for %d", order, built["n"], tc.order, tc.built)
			}
			if tc.built == 0 {
				for n, w := range rowWidgets(v) {
					if w != was[n] {
						t.Errorf("the row of %d is another widget", n)
					}
				}
			}
			if got := v.list.Selected(); got != tc.selected {
				t.Errorf("row %d is selected, want %d", got, tc.selected)
			}
		})
	}
}

func TestAColumnViewKeepsTheCellsOfTheColumnsThatStay(t *testing.T) {
	face := TextFace{Font: entryFace(t), Px: 14}
	for _, tc := range []struct {
		name   string
		ids    []string
		built  map[string]int
		sorted int
	}{
		{"the same", []string{"a", "b", "c"}, map[string]int{}, 1},
		{"one hidden", []string{"b", "c"}, map[string]int{}, 0},
		{"the sorted one hidden", []string{"a", "c"}, map[string]int{}, -1},
		{"another between", []string{"a", "x", "b", "c"}, map[string]int{"x": 3}, 2},
		{"another order", []string{"c", "b", "a"}, map[string]int{}, 1},
		{"others", []string{"x"}, map[string]int{"x": 3}, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			built := map[string]int{}
			v := NewColumnView(face, SliceModel[int]{3, 1, 2}, builtColumns(built, "a", "b", "c"))
			v.SortBy(1, Ascending)
			arrangeTree(t, v, 300, 400)
			clear(built)
			v.SetColumns(builtColumns(built, tc.ids...))
			arrangeTree(t, v, 300, 400)
			if !maps.Equal(built, tc.built) {
				t.Errorf("built the cells %v, want %v", built, tc.built)
			}
			if at, _ := v.SortedBy(); at != tc.sorted {
				t.Errorf("column %d sorts, want %d", at, tc.sorted)
			}
			fresh := NewColumnView(face, SliceModel[int]{3, 1, 2}, builtColumns(map[string]int{}, tc.ids...))
			fresh.SortBy(tc.sorted, Ascending)
			arrangeTree(t, fresh, 300, 400)
			if got, want := placesIn(v), placesIn(fresh); !slices.Equal(got, want) {
				t.Errorf("it is laid out as %v, one built with those columns as %v", got, want)
			}
		})
	}
	built := map[string]int{}
	cols := builtColumns(built, "a", "b")
	cols[1].ID = ""
	v := NewColumnView(face, SliceModel[int]{1}, cols)
	arrangeTree(t, v, 300, 400)
	clear(built)
	v.SetColumns(cols)
	if arrangeTree(t, v, 300, 400); built["a"] != 0 || built["b"] != 1 {
		t.Errorf("built the cells %v, want those of the column without an ID alone", built)
	}
}

// placesIn is where every widget of root's tree lies.
func placesIn(root Widget) []render.Rect {
	var out []render.Rect
	walkTree(root, func(w Widget, _ int) {
		if b, ok := w.(Boundser); ok {
			out = append(out, b.Bounds())
		}
	})
	return out
}

func TestAColumnsHeadKeepsItsButtonWhenItSorts(t *testing.T) {
	v := NewColumnView(TextFace{Font: entryFace(t), Px: 14}, SliceModel[int]{1, 2}, builtColumns(map[string]int{}, "a", "b"))
	was := v.header.Children()
	button := func(i int) *Button { return v.header.Children()[i].(*sizedCell).root.(*Button) }
	button(1).OnClick()
	button(1).OnClick()
	if at, order := v.SortedBy(); at != 1 || order != Descending || !slices.Equal(v.header.Children(), was) {
		t.Errorf("column %d sorts %v, its head another widget: %t", at, order, !slices.Equal(v.header.Children(), was))
	}
	v.SetColumns(builtColumns(map[string]int{}, "b"))
	if button(0).OnClick(); v.sortBy != -1 {
		t.Errorf("a third click on the head that moved left column %d sorting", v.sortBy)
	}
}

func TestARowSortedElsewhereIsDraggedFromWhereItIs(t *testing.T) {
	v := NewColumnView(TextFace{Font: entryFace(t), Px: 14}, SliceModel[int]{1, 2, 3}, builtColumns(map[string]int{}, "n"))
	v.EnableRowDrag(true)
	arrangeTree(t, v, 200, 400)
	var from, to int
	v.OnRowReorder = func(f, at int) { from, to = f, at }
	v.SortBy(0, Descending)
	arrangeTree(t, v, 200, 400)
	first, last := v.rows.Row(0).(*dragRow[int]), v.rows.Row(2).(*dragRow[int])
	last.Drop(rowReorderMime, []byte(rowKey(v.rowOf(first.src))), Point{})
	if from != 0 || to != 2 {
		t.Errorf("row %d dropped on %d, want 0 on 2", from, to)
	}
}

func TestADataTableHidesAColumnAtTheCostOfThatColumn(t *testing.T) {
	built := map[string]int{}
	tbl := NewDataTable(entryFace(t), SliceModel[int]{1, 2, 3}, builtColumns(built, "a", "b"), nil)
	arrangeTree(t, tbl, 700, 600)
	tbl.SortBy(1, Descending)
	arrangeTree(t, tbl, 700, 600)
	clear(built)
	tbl.SetColumnVisible(0, false)
	arrangeTree(t, tbl, 700, 600)
	if at, _ := tbl.view.SortedBy(); len(built) != 0 || at != 1 || tbl.view.Row(0) != 3 {
		t.Errorf("built the cells %v and column %d sorts, want none and 1", built, at)
	}
	tbl.SetColumnVisible(0, true)
	arrangeTree(t, tbl, 700, 600)
	if !maps.Equal(built, map[string]int{"a": 3}) {
		t.Errorf("built the cells %v, want the column's alone", built)
	}
}

func TestAFileFilterThatPassesTheSameFilesCostsNothing(t *testing.T) {
	c := newChooser(t, FileModeOpen, []FileFilter{{Name: "All"}, {Name: "Every", Patterns: []string{"*"}}, {Name: "Notes", Patterns: []string{"*.md"}}})
	arrangeTree(t, c, 400, 400)
	c.list.Select(c.rowFor(t, "notes.md"))
	if n := costs(func() { c.setFilter(1) }); n != 0 {
		t.Errorf("it costs %d marks of damage", n)
	}
	c.setFilter(2)
	if got := c.list.Selected(); got != c.rowFor(t, "notes.md") {
		t.Errorf("row %d is selected, want the file that was", got)
	}
}

func TestASplitAskedForAgainAfterADragIsTaken(t *testing.T) {
	for name, set := range map[string]func(*Paned, int){"position": (*Paned).SetPosition, "end size": (*Paned).SetEndSize} {
		t.Run(name, func(t *testing.T) {
			p := NewPaned(Row, NewSpacer(10, 10), NewSpacer(10, 10))
			set(p, 120)
			panedFrame(p, 400, 100)
			asked := p.Position()
			if n := costs(func() { set(p, 120) }); n != 0 {
				t.Errorf("the split there is costs %d marks of damage", n)
			}
			p.sep.held.move(p, asked+40)
			set(p, 120)
			if panedFrame(p, 400, 100); p.Position() != asked {
				t.Errorf("the divider is at %d, want %d", p.Position(), asked)
			}
		})
	}
}

func TestTheActiveItemSetAgainStaysWhereItIsScrolled(t *testing.T) {
	const id = "Last"
	s, _ := newGroupedSidebar(t, 10, true, 1000, 300)
	s.AddGroup("", SidebarItem{Label: id})
	s.SetActive(id)
	arrangeTree(t, s, 1000, 300)
	if s.scroll.AxisRange(Column).Offset == 0 {
		t.Fatal("the last item shows without a scroll")
	}
	s.scroll.SetOffset(0, 0)
	arrangeTree(t, s, 1000, 300)
	if n := costs(func() { s.SetActive(id) }); n != 0 {
		t.Errorf("it costs %d marks of damage", n)
	}
	if arrangeTree(t, s, 1000, 300); s.scroll.AxisRange(Column).Offset != 0 {
		t.Error("it scrolled back to the active item")
	}
}
