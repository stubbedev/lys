package widget

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

// columnItem is an item with a control w wide in the column its group
// shares, ending in a reading.
func columnItem(face render.Font, w int) *Item {
	control := NewBox(Row, 0, 0)
	control.Append(NewSpacer(w, 10), true)
	control.Append(NewItemValue(NewSpacer(w/4, 10)), false)
	it := NewItem(face, "Title", "")
	it.SetControl(control, ItemControlColumn)
	return it
}

// Building a card or giving it other items marks each control's width a
// fixed number of times and looks at each row a fixed number of times,
// however many the cards sharing the widths hold.
func TestAnItemGroupTakesItemsInLinearWork(t *testing.T) {
	const perItem = 24
	face := testFace(t)
	loadCSS(t, "")
	for _, n := range []int{60, 240 / testbuild.Sample} {
		widths := NewItemWidths()
		other, g := NewItemGroup(), NewItemGroup()
		other.SetWidths(widths)
		g.SetWidths(widths)
		items := make([]Widget, n)
		for i := range items {
			items[i] = columnItem(face, 40)
			other.Append(columnItem(face, 40))
		}
		page := NewBox(Column, 0, 0)
		page.Append(other, false)
		page.Append(g, false)
		layOutItems(page, 700)
		pin := func(step string, change func()) {
			t.Helper()
			marks, looks := shapeGen.Load(), siblingSteps.Load()
			change()
			if got := shapeGen.Load() - marks; got > uint64(perItem*n) {
				t.Errorf("%s %d items marked %d layouts, want at most %d", step, n, got, perItem*n)
			}
			if got := siblingSteps.Load() - looks; got > uint64(perItem*n) {
				t.Errorf("%s %d items looked at %d siblings, want at most %d", step, n, got, perItem*n)
			}
			layOutItems(page, 700)
		}
		pin("appending", func() {
			for _, it := range items {
				g.Append(it)
			}
		})
		pin("reversing", func() {
			slices.Reverse(items)
			g.SetItems(items...)
		})
		pin("dropping every other of", func() {
			g.SetItems(slices.DeleteFunc(slices.Clone(items), func(w Widget) bool { return slices.Index(items, w)%2 == 0 })...)
		})
		pin("restoring", func() { g.SetItems(items...) })
	}
}

// However a card's items come and go between layouts, its controls stand
// as those of a card built with the same items at once.
func TestItemGroupChangesLayOutAsABuiltGroup(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 3))
	face, widths := testFace(t), []int{}
	group, items := NewItemGroup(), []Widget{}
	check := func() {
		t.Helper()
		layOutItems(group, 700)
		fresh, want := NewItemGroup(), make([]*Item, len(widths))
		for i, w := range widths {
			want[i] = columnItem(face, w)
			fresh.Append(want[i])
		}
		layOutItems(fresh, 700)
		for i, w := range items {
			it := w.(*Item)
			if got, wanted := it.column.Bounds(), want[i].column.Bounds(); got != wanted {
				t.Fatalf("control %d of %d at %v, in a card built at once %v", i, len(items), got, wanted)
			}
			if got, wanted := it.values[0].Bounds(), want[i].values[0].Bounds(); got != wanted {
				t.Fatalf("reading %d of %d at %v, in a card built at once %v", i, len(items), got, wanted)
			}
		}
	}
	for range 60 {
		switch n := len(items); {
		case n < 3 || r.IntN(2) == 0:
			w := 150 + r.IntN(200)
			it := columnItem(face, w)
			group.Append(it)
			items, widths = append(items, it), append(widths, w)
		case r.IntN(2) == 0:
			i := r.IntN(n)
			group.Remove(items[i])
			items, widths = slices.Delete(items, i, i+1), slices.Delete(widths, i, i+1)
		default:
			i := r.IntN(n)
			items, widths = append(items[i:n:n], items[:i]...), append(widths[i:n:n], widths[:i]...)
			items, widths = items[:n-1], widths[:n-1]
			group.SetItems(items...)
		}
		if r.IntN(3) == 0 {
			check()
		}
	}
	check()
}
