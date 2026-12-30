package widget

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// said is what assistive technology reads of an item of a list, and of what
// there is in it beside.
type said struct {
	name                 string
	position, of         int
	selectable, selected bool
	parts                []string
}

func (s said) equal(o said) bool {
	return s.name == o.name && s.position == o.position && s.of == o.of && s.selectable == o.selectable && s.selected == o.selected && slices.Equal(s.parts, o.parts)
}

// itemsOf are the items of the list w and the rest that is read in it.
func itemsOf(t *testing.T, w Widget) (items []said, others []string) {
	t.Helper()
	if role := RoleOf(w); role != RoleList {
		t.Fatalf("%T reads as a %s, want a list", w, role)
	}
	for _, k := range AppendAccessibleChildren(w, nil) {
		st := Describe(k)
		if st.Role != RoleListItem {
			others = append(others, st.Name)
			continue
		}
		item := said{st.Name, st.Position, st.SetSize, st.Selectable, st.Selected, nil}
		for _, part := range AppendAccessibleChildren(k, nil) {
			p := Describe(part)
			item.parts = append(item.parts, fmt.Sprintf("%s %s", p.Role, p.Name))
		}
		items = append(items, item)
	}
	return items, others
}

func itemLabel(t *testing.T, text string) *Label {
	t.Helper()
	return NewLabel(TextFace{Font: testFace(t), Px: 13}, text, 0)
}

// letterRow is a row as the apps make them: boxes that lay out a name and what
// else there is, all said in one sentence.
func letterRow(t *testing.T, from, subject, sentence string) *Box {
	t.Helper()
	image := NewSpacer(4, 4)
	image.SetTooltip("Unread")
	row := NewBox(Row, 0, 0)
	row.Append(image, false)
	row.Append(NewBox(Column, 0, 0).Append(itemLabel(t, from), false).Append(itemLabel(t, subject), false), true)
	row.Append(NewButton(itemLabel(t, "Archive"), 0, 0), false)
	row.SetAccessibleName(sentence)
	return row
}

func TestAnItemOfAListIsReadOnce(t *testing.T) {
	hidden := itemLabel(t, "Hidden")
	hidden.SetVisible(false)
	folded := NewBox(Row, 0, 0).Append(itemLabel(t, "Later"), false)
	folded.SetAccessibleExpansion(ExpansionCollapsed)
	for name, tc := range map[string]struct {
		row   Widget
		want  string
		parts []string
	}{
		"a bare text":                          {itemLabel(t, "Inbox"), "Inbox", nil},
		"a layout of its texts":                {NewBox(Row, 0, 0).Append(itemLabel(t, "Inbox"), false).Append(itemLabel(t, "12"), false), "Inbox", []string{"label 12"}},
		"a sentence that says all but its aim": {letterRow(t, "Ada", "Lunch", "Unread, Ada, Lunch"), "Unread, Ada, Lunch", []string{"button Archive"}},
		"a sentence that leaves a text out":    {letterRow(t, "Ada", "Lunch", "Unread, Ada"), "Unread, Ada", []string{"label Lunch", "button Archive"}},
		"a control":                            {NewButton(itemLabel(t, "Add"), 0, 0), "", []string{"button Add"}},
		"what is hidden":                       {NewBox(Row, 0, 0).Append(itemLabel(t, "Inbox"), false).Append(hidden, false), "Inbox", nil},
		"what folds":                           {folded, "Later", nil},
	} {
		t.Run(name, func(t *testing.T) {
			l := NewListBox()
			l.Append(tc.row)
			items, others := itemsOf(t, l)
			want := said{name: tc.want, position: 1, of: 1, selectable: true, parts: tc.parts}
			if len(items) != 1 || !items[0].equal(want) || others != nil {
				t.Errorf("reads %+v and %q, want %+v", items, others, want)
			}
		})
	}
	l := NewListBox()
	if got := Describe(l.Append(folded)).Expansion; got != ExpansionCollapsed {
		t.Errorf("the item of a folded row reads the expansion %d", got)
	}
}

func TestTheItemsOfAListBoxSayTheirPlaceAndTheSelection(t *testing.T) {
	l := NewListBox()
	for _, name := range []string{"Inbox", "Drafts", "Sent", "Archive"} {
		l.Append(itemLabel(t, name))
	}
	l.SetHeaderFunc(func(r *ListBoxRow) Widget {
		if r.Index() == 2 {
			return itemLabel(t, "Others")
		}
		return nil
	})
	l.RowAt(3).SetSelectable(false)
	l.Select(2)
	l.SetFilterFunc(func(r *ListBoxRow) bool { return r.Index() != 1 })
	want := []said{{name: "Inbox", position: 1, of: 3, selectable: true}, {name: "Sent", position: 2, of: 3, selectable: true, selected: true}, {name: "Archive", position: 3, of: 3}}
	items, others := itemsOf(t, l)
	if !slices.EqualFunc(items, want, said.equal) || !slices.Equal(others, []string{"Others"}) {
		t.Errorf("reads %+v and %q, want %+v and the heading", items, others, want)
	}
	if got := AccessibleFocusOf(l); got != Widget(l.RowAt(2)) {
		t.Errorf("the focus reads as %T, want the row chosen", got)
	}
	l.UnselectAll()
	if got := AccessibleFocusOf(l); got != Widget(l) {
		t.Errorf("with nothing chosen the focus reads as %T, want the list", got)
	}
	var opened []int
	l.OnActivate = func(i int) { opened = append(opened, i) }
	l.RowAt(0).AccessibleActivate()
	if l.Selected() != 0 || !slices.Equal(opened, []int{0}) {
		t.Errorf("activating a row selected %d and opened %v", l.Selected(), opened)
	}
}

func TestTheItemsOfAVirtualListCountThoseOffScreen(t *testing.T) {
	for name, build := range map[string]func(ListModel[Widget]) (Widget, *List){
		"a list": func(m ListModel[Widget]) (Widget, *List) { l := NewList(m, 20); return l, l },
		"a grid": func(m ListModel[Widget]) (Widget, *List) { g := NewGridView(m, 50, 20); return g, &g.List },
	} {
		t.Run(name, func(t *testing.T) {
			w, l := build(newCountingModel(1000))
			SizeWithin(w, Size{W: 100, H: 60})
			l.Select(500)
			w.Arrange(render.Rect{W: 100, H: 60})
			items, _ := itemsOf(t, w)
			if len(items) == 0 || len(items) > 20 {
				t.Fatalf("%d items are read, want those on screen", len(items))
			}
			selected := 0
			for _, it := range items {
				if it.of != 1000 || !it.selectable || it.selected != (it.position == 501) {
					t.Errorf("an item reads %+v, want one of 1000", it)
				}
				if it.selected {
					selected++
				}
			}
			if selected != 1 {
				t.Errorf("%d items read as selected, want the 501st", selected)
			}
			if got := Describe(AccessibleFocusOf(w)); got.Position != 501 {
				t.Errorf("the focus reads %+v, want the item chosen", got)
			}
			var opened []int
			l.OnActivate = func(i int) { opened = append(opened, i) }
			l.SetSingleClickActivate(true)
			first := AppendAccessibleChildren(w, nil)[0]
			at := Describe(first).Position - 1
			first.(AccessibleActivator).AccessibleActivate()
			if l.Selected() != at || !slices.Equal(opened, []int{at}) {
				t.Errorf("activating item %d selected %d and opened %v", at, l.Selected(), opened)
			}
		})
	}
}

func TestAFlowBoxIsAListWhileOneCanSelectInIt(t *testing.T) {
	f := NewFlowBox(0, 0)
	for _, name := range []string{"Sea", "Forest"} {
		f.Append(itemLabel(t, name))
	}
	f.Select(1)
	items, _ := itemsOf(t, f)
	if want := []said{{name: "Sea", position: 1, of: 2, selectable: true}, {name: "Forest", position: 2, of: 2, selectable: true, selected: true}}; !slices.EqualFunc(items, want, said.equal) {
		t.Errorf("reads %+v, want %+v", items, want)
	}
	f.SetSelectionMode(SelectionNone)
	st := Describe(f.ChildAt(0))
	if RoleOf(f) != RoleNone || st.Role != RoleNone || st.SetSize != 0 {
		t.Errorf("a box that only lays out reads as a %s of %+v", RoleOf(f), st)
	}
}
