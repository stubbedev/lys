package widget

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// structuralCSS reads every kind of structural fact: the edges, nth
// forwards and backwards, both sibling combinators, :empty, and a
// position above the subject.
const structuralCSS = `
.r:first-child { color: #010000; }
.r:last-child { background-color: #020000; }
.r:only-child { opacity: 0.5; }
.r:nth-child(odd) { letter-spacing: 1px; }
.r:nth-last-child(2) { font-weight: 700; }
.r + .r.mark { font-size: 21px; }
.mark ~ .r { text-indent: 3px; }
.list:empty { opacity: 0.25; }
.r:first-child .t { color: #030000; }
`

// structuralRows is a list of n rows, each holding a label, row i
// marked when mark says so.
func structuralRows(n int, mark func(int) bool) (*Box, []*Box) {
	list := NewBox(Column, 0, 0)
	list.AddClass("list")
	rows := make([]*Box, n)
	for i := range rows {
		rows[i] = NewBox(Row, 0, 0)
		rows[i].AddClass("r")
		rows[i].SetClass("mark", mark(i))
		t := NewBox(Row, 0, 0)
		t.AddClass("t")
		rows[i].Append(t, false)
		list.Append(rows[i], false)
	}
	return list, rows
}

// styleSnapshot is each widget's computed style under root, in tree
// order, laid out for a frame.
func styleSnapshot(root Widget) []string {
	SizeWithin(root, Size{W: 300, H: 600})
	root.Arrange(render.Rect{W: 300, H: 600})
	var out []string
	var walk func(w Widget)
	walk = func(w Widget) {
		v := styleOf(w)
		out = append(out, fmt.Sprintf("%T color=%v bg=%v opacity=%v ls=%v fw=%v fs=%v indent=%v", w, v.Color, pickc(0, v, style.PropBackgroundColor, 0), v.Opacity, v.LetterSpacing, v.FontWeight, v.FontSize, v.TextIndent))
		for _, k := range styleKids(w) {
			walk(k)
		}
	}
	walk(root)
	return out
}

// A box's appends, inserts, removals and moves restyle the siblings a
// structural selector reads as a whole restyle would: every computed
// style after each change is that of a tree built in the final order.
func TestStructuralChangesRestyleAsAWholeRestyleWould(t *testing.T) {
	loadCSS(t, structuralCSS)
	mark := func(i int) bool { return i%3 == 1 }
	list, rows := structuralRows(6, mark)
	order := append([]*Box(nil), rows...)
	check := func(step string) {
		t.Helper()
		got := styleSnapshot(list)
		fresh := NewBox(Column, 0, 0)
		fresh.AddClass("list")
		for _, r := range order {
			c := NewBox(Row, 0, 0)
			c.AddClass("r")
			c.SetClass("mark", r.HasClass("mark"))
			t := NewBox(Row, 0, 0)
			t.AddClass("t")
			c.Append(t, false)
			fresh.Append(c, false)
		}
		want := styleSnapshot(fresh)
		if len(got) != len(want) {
			panic(step)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: widget %d styled %s, a fresh tree %s", step, i, got[i], want[i])
			}
		}
	}
	check("built")
	extra, _ := structuralRows(1, func(int) bool { return true })
	added := extra.Children()[0].(*Box)
	extra.Remove(added)
	list.InsertAt(0, added, false)
	order = append([]*Box{added}, order...)
	check("inserted first")
	move := func(from, to int) {
		t.Helper()
		list.Move(from, to)
		r := order[from]
		order = slices.Insert(slices.Delete(slices.Clone(order), from, from+1), to, r)
		check(fmt.Sprintf("moved %d to %d", from, to))
	}
	move(0, 4)
	move(4, 0)
	move(2, 4)
	move(4, 1)
	move(len(order)-1, 0)
	move(0, len(order)-1)
	move(1, 2)
	list.Remove(order[len(order)-1])
	order = order[:len(order)-1]
	check("removed last")
	list.Remove(order[2])
	order = append(order[:2], order[3:]...)
	check("removed in the middle")
	for len(order) > 0 {
		list.Remove(order[0])
		order = order[1:]
		check(fmt.Sprintf("down to %d", len(order)))
	}
}

// An append at the end of a long list restyles a constant few rows,
// not the whole list.
func TestAnAppendRestylesAFewSiblings(t *testing.T) {
	loadCSS(t, `.r:first-child { color: #010000; } .r:last-child { color: #020000; }`)
	list, _ := structuralRows(50, func(int) bool { return false })
	styleSnapshot(list)
	extra, _ := structuralRows(1, func(int) bool { return false })
	row := extra.Children()[0]
	extra.Remove(row)
	list.Append(row, false)
	dirty := 0
	for _, k := range list.Children() {
		if n := nodeOf(k); n.styleDirty {
			dirty++
		}
		for _, d := range styleKids(k) {
			if nodeOf(d).styleDirty {
				dirty++
			}
		}
	}
	if dirty > 5 {
		t.Errorf("appending a row marked %d widgets to restyle, want the few at the ends", dirty)
	}
}

// A move restyles only the rows from its old index to its new one, and
// below them only the subjects of the rules reading a position above
// themselves: the rows outside it keep their positions and their
// styles, and a row's child no such rule styles keeps its own.
func TestAMoveRestylesOnlyTheRowsItShifts(t *testing.T) {
	loadCSS(t, `.r:first-child { color: #010000; } .r:nth-child(odd) { opacity: 0.5; } .r:first-child .t { color: #030000; }`)
	list, rows := structuralRows(20, func(int) bool { return false })
	for _, r := range rows {
		u := NewBox(Row, 0, 0)
		u.AddClass("u")
		r.Append(u, false)
	}
	styleSnapshot(list)
	list.Move(10, 5)
	for i, r := range list.Children() {
		inside := i >= 5 && i <= 10
		if got := nodeOf(r).styleDirty; got != inside {
			t.Errorf("row %d marked to restyle: %v, want %v", i, got, inside)
		}
		for _, k := range styleKids(r) {
			subject := k.(*Box).HasClass("t")
			if got := nodeOf(k).styleDirty; got != (inside && subject) {
				t.Errorf("row %d's child .t=%v marked to restyle: %v, want %v", i, subject, got, inside && subject)
			}
		}
	}
}

// SetItems makes the group's items those given, in order, with a
// separator between each two: the items it kept stay attached (their
// parent never cleared), dropped ones leave the group, new ones join,
// and the stack is what appending the same items builds.
func TestItemGroupSetItemsReordersWithoutDetaching(t *testing.T) {
	g := NewItemGroup()
	items := make([]*Box, 6)
	for i := range items {
		items[i] = NewBox(Row, 0, 0)
		g.Append(items[i])
	}
	styleSnapshot(g)
	removed := 0
	t.Cleanup(SetRemovedHook(func(w Widget) {
		if _, sep := w.(*Separator); !sep {
			removed++
		}
	}))
	fresh := NewBox(Row, 0, 0)
	g.SetItems(items[3], items[0], fresh, items[5])
	if removed != 3 {
		t.Errorf("reordering detached %d items, want only the three dropped", removed)
	}
	want := []Widget{items[3], items[0], fresh, items[5]}
	kids := g.box.Children()
	if len(kids) != 2*len(want)-1 {
		t.Fatalf("the stack holds %d widgets, want %d", len(kids), 2*len(want)-1)
	}
	for i, w := range want {
		if kids[2*i] != w {
			t.Errorf("item %d is %p, want %p", i, kids[2*i], w)
		}
		if i > 0 {
			if _, ok := kids[2*i-1].(*Separator); !ok {
				t.Errorf("widget %d is %T, want a separator", 2*i-1, kids[2*i-1])
			}
		}
	}
	if g.items != len(want) {
		t.Errorf("the group counts %d items, want %d", g.items, len(want))
	}
	g.SetItems()
	if len(g.box.Children()) != 0 || g.items != 0 {
		t.Errorf("an empty set leaves %d widgets and %d items", len(g.box.Children()), g.items)
	}
}

// A run of structural changes between two frames computes no style: the
// siblings they move restyle once, at the next layout, not once a
// change.
func TestStructuralChangesRestyleLazily(t *testing.T) {
	loadCSS(t, structuralCSS)
	list, rows := structuralRows(40, func(i int) bool { return i%5 == 0 })
	styleSnapshot(list)
	before := map[*node]int{}
	walkTree(list, func(w Widget, _ int) {
		if n := nodeOf(w); n != nil {
			before[n] = n.restyles
		}
	})
	for i := range 10 {
		list.Move(i, 39-i)
	}
	list.Remove(rows[7])
	extra, _ := structuralRows(1, func(int) bool { return true })
	added := extra.Children()[0]
	extra.Remove(added)
	list.InsertAt(3, added, false)
	for n, r := range before {
		if n.restyles != r {
			t.Fatalf("the changes computed a %T's style %d times before the frame, want none", n.self, n.restyles-r)
		}
	}
	styleSnapshot(list)
	walkTree(list, func(w Widget, _ int) {
		if n := nodeOf(w); n != nil && n.restyles-before[n] > 1 {
			t.Errorf("a %T restyled %d times for one frame", w, n.restyles-before[n])
		}
	})
}

// A restyle finds each child's place among its siblings without looking
// through them, so a list twice as long costs twice as much, whichever
// positions the selectors read.
func TestPlacingSiblingsLooksAtEachAFewTimes(t *testing.T) {
	const looks = 4
	for _, css := range []string{
		`.r:nth-child(odd) { opacity: 0.5; } .r:last-child { color: #010000; }`,
		`.r + .r { opacity: 0.5; }`,
		`.r:nth-of-type(odd) { opacity: 0.5; } .r:last-of-type { color: #010000; }`,
	} {
		loadCSS(t, css)
		for _, n := range []int{100, 400} {
			list, _ := structuralRows(n, func(int) bool { return false })
			before := siblingSteps.Load()
			styleSnapshot(list)
			if got := siblingSteps.Load() - before; got > uint64(looks*n) {
				t.Errorf("%s: styling %d rows looked at %d siblings, want at most %d", css, n, got, looks*n)
			}
		}
	}
}
