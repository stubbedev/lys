package widget

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/internal/style"
)

// siblingList is a container whose children take places among their
// siblings, and the ways it changes them.
type siblingList struct {
	root   Widget
	insert func(i int, w Widget)
	remove func(i int)
	// move is nil for a container that reorders by removing and adding.
	move func(from, to int)
}

func siblingLists() map[string]func() siblingList {
	return map[string]func() siblingList{
		"box": func() siblingList {
			b := NewBox(Column, 0, 0)
			b.AddClass("list")
			return siblingList{b, func(i int, w Widget) { b.InsertAt(i, w, false) }, func(i int) { b.Remove(b.Children()[i]) }, b.Move}
		},
		"flowbox": func() siblingList {
			f := NewFlowBox(0, 0)
			f.AddClass("list")
			return siblingList{f, func(i int, w Widget) { f.Insert(i, w) }, f.RemoveAt, f.Move}
		},
		"listbox": func() siblingList {
			l := NewListBox()
			l.AddClass("list")
			return siblingList{l, func(i int, w Widget) { l.Insert(i, w) }, l.RemoveAt, l.Move}
		},
		"fixed": func() siblingList {
			f := NewFixed()
			f.AddClass("list")
			return siblingList{f, func(_ int, w Widget) { f.Put(w, 0, 0) }, func(i int) { f.Remove(f.Children()[i]) }, nil}
		},
		"pile": func() siblingList {
			p := NewPile()
			p.AddClass("list")
			return siblingList{p, p.Insert, func(i int) { p.Remove(p.Children()[i]) }, nil}
		},
	}
}

func siblingItem(mark bool) *Box {
	item, t := NewBox(Row, 0, 0), NewBox(Row, 0, 0)
	item.SetClass("mark", mark)
	t.AddClass("t")
	item.Append(t, false)
	return item
}

// newSiblings fills list with n children, every third marked and every
// fourth of another element.
func newSiblings(list siblingList, n int) siblingList {
	for i := range n {
		list.insert(i, siblingItem(false))
	}
	for i, k := range appendKids(list.root, nil) {
		kn := nodeOf(k)
		kn.SetClass("mark", i%3 == 1)
		if i%4 == 1 {
			kn.SetElement("other")
		}
	}
	return list
}

// shownStyles is the computed style of root and of every widget below it
// that is not below a hidden one.
func shownStyles(root Widget) []string {
	var out []string
	var walk func(w Widget)
	walk = func(w Widget) {
		v := styleOf(w)
		out = append(out, fmt.Sprintf("%T hidden=%v color=%v opacity=%v none=%v", w, nodeOf(w).hidden, v.Color, v.Opacity, v.Layout.Display == style.DisplayNone))
		if nodeOf(w).hidden {
			return
		}
		for _, k := range styleKids(w) {
			walk(k)
		}
	}
	walk(root)
	return out
}

var positionalSelectors = []string{
	":first-child",
	":last-child",
	":only-child",
	":not(:first-child)",
	":nth-child(odd)",
	":nth-child(3)",
	":nth-last-child(2)",
	":nth-child(2 of .mark)",
	":nth-last-child(1 of .mark)",
	":first-of-type",
	":last-of-type",
	":only-of-type",
	":nth-of-type(2)",
	":nth-last-of-type(2)",
	".mark + *",
	".mark + * + *",
	".mark ~ *",
	":first-child + *",
	":is(:first-child, .mark) + *",
	":nth-last-child(3) + * + *",
	".mark:nth-child(2) ~ *",
	":has(+ .mark)",
}

// Hiding, showing, adding, removing and moving children leaves every
// widget with the style a restyle of the whole tree gives it, whichever
// position a selector reads, on the subject or above it.
func TestPositionalSelectorsHoldAsSiblingsChange(t *testing.T) {
	type sheet struct{ selector, declarations string }
	sheets := []sheet{
		{".list:empty", "opacity: 0.5;"},
		{".list:has(> .mark:first-child)", "opacity: 0.5;"},
		{".list > :nth-child(2)", "display: none;"},
	}
	for _, s := range positionalSelectors {
		sheets = append(sheets, sheet{".list > " + s, "color: #010000;"}, sheet{".list > " + s + " .t", "color: #010000;"})
	}
	for _, s := range sheets {
		loadCSS(t, s.selector+" { "+s.declarations+" }")
		for name, build := range siblingLists() {
			t.Run(s.selector+"/"+name, func(t *testing.T) { checkSiblingChanges(t, build) })
		}
	}
}

func checkSiblingChanges(t *testing.T, build func() siblingList) {
	r := rand.New(rand.NewPCG(7, 7))
	changed, whole := newSiblings(build(), 7), newSiblings(build(), 7)
	check := func(step string) {
		t.Helper()
		nodeOf(whole.root).markStyleDirty()
		restyleSubtree(whole.root)
		got, want := shownStyles(changed.root), shownStyles(whole.root)
		if len(got) != len(want) {
			t.Fatalf("%s: %d widgets shown, want %d", step, len(got), len(want))
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: widget %d styled %s, by a whole restyle %s", step, i, got[i], want[i])
			}
		}
	}
	check("built")
	both := func(change func(siblingList)) { change(changed); change(whole) }
	for range 80 / testbuild.Sample {
		n := len(appendKids(changed.root, nil))
		at, to := r.IntN(max(n, 1)), r.IntN(max(n, 1))
		switch op := r.IntN(6); {
		case n == 0 || op == 0 && n < 9:
			mark := r.IntN(2) == 0
			both(func(l siblingList) { l.insert(at, siblingItem(mark)) })
			check(fmt.Sprintf("inserted at %d of %d", at, n))
		case op <= 1:
			both(func(l siblingList) { l.remove(at) })
			check(fmt.Sprintf("removed %d of %d", at, n))
		case op == 2 && changed.move != nil:
			both(func(l siblingList) { l.move(at, to) })
			check(fmt.Sprintf("moved %d of %d to %d", at, n, to))
		case op == 3:
			bits := r.Uint32()
			both(func(l siblingList) { SetChildrenVisible(l.root, func(i int) bool { return bits>>i&1 != 0 }) })
			check(fmt.Sprintf("showed %b of %d", bits&(1<<n-1), n))
		default:
			both(func(l siblingList) {
				k := nodeOf(appendKids(l.root, nil)[at])
				k.SetVisible(!k.Visible())
			})
			check(fmt.Sprintf("toggled %d of %d", at, n))
		}
	}
}

// markedBelow counts the widgets under root owing a restyle.
func markedBelow(root Widget) int {
	marked := 0
	walkTree(root, func(w Widget, _ int) {
		if n := nodeOf(w); n != nil && n.styleDirty {
			marked++
		}
	})
	return marked
}

// Under the stock stylesheet a child that hides or shows restyles a few of
// its siblings: a list twice as long costs twice as much to filter.
func TestHidingAChildRestylesAFewSiblings(t *testing.T) {
	const marks = 12
	loadCSS(t, "")
	for name, build := range siblingLists() {
		for _, n := range []int{50, 100} {
			list, marked := newSiblings(build(), n), 0
			for _, visible := range []bool{false, true} {
				for i := range n {
					shownStyles(list.root)
					nodeOf(appendKids(list.root, nil)[i]).SetVisible(visible)
					marked += markedBelow(list.root)
				}
			}
			if marked > 2*marks*n {
				t.Errorf("%s: hiding and showing %d children one by one restyled %d widgets, want at most %d", name, n, marked, 2*marks*n)
			}
		}
	}
}

// Showing or hiding any number of children at once looks at each sibling a
// fixed number of times.
func TestFilteringChildrenLooksAtTheSiblingsOnce(t *testing.T) {
	const looks = 6
	loadCSS(t, ".list > :nth-child(odd) { color: #010000; }")
	for _, n := range []int{50, 100} {
		list := newSiblings(siblingLists()["flowbox"](), n)
		shownStyles(list.root)
		before := siblingSteps.Load()
		SetChildrenVisible(list.root, func(i int) bool { return i%2 == 0 })
		shownStyles(list.root)
		if got := siblingSteps.Load() - before; got > uint64(looks*n) {
			t.Errorf("filtering %d children looked at %d siblings, want at most %d", n, got, looks*n)
		}
		visible := slices.DeleteFunc(appendKids(list.root, nil), func(w Widget) bool { return !nodeOf(w).Visible() })
		if len(visible) != n/2 {
			t.Errorf("%d of %d children are shown, want %d", len(visible), n, n/2)
		}
	}
}
