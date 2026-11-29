package widget

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"

	"github.com/stubbedev/lys/ui/anim"
)

// freshPage builds rows the way a settings page does: items with a
// title, a description, keycaps, a badge and a switch, grouped.
func freshPage(t *testing.T, rows int) *Box {
	t.Helper()
	face := entryFace(t)
	page := NewBox(Column, 8, 8)
	group := NewItemGroup()
	for i := range rows {
		it := NewItem(face, fmt.Sprintf("Setting %d", i), "What the setting changes, in a sentence that wraps when the row is narrow")
		it.AddTrailing(NewKbdGroup(face, "Super", "Shift", "Q"))
		it.AddTitleSuffix(NewBadge(face, "new"))
		it.AddAction(NewSwitch(i%2 == 0))
		group.Append(it)
	}
	page.Append(group, false)
	return page
}

func TestAFreshPageStylesEachNodeOnceForItsFirstLayout(t *testing.T) {
	page := freshPage(t, 40)
	t.Cleanup(Host(page, new(anim.Clock)))
	SizeWithin(page, Size{W: 900, H: 4000})
	page.Arrange(render.Rect{W: 900, H: 4000})
	nodes, twice := 0, map[string]int{}
	walkTree(page, func(w Widget, _ int) {
		n := nodeOf(w)
		if n == nil {
			return
		}
		nodes++
		if n.restyles > 1 {
			twice[fmt.Sprintf("%T", w)]++
		}
	})
	if len(twice) > 0 {
		t.Errorf("a fresh page of %d nodes styled some more than once for its first layout: %v", nodes, twice)
	}
}

func TestAFreshPageIsLaidOutInOnePass(t *testing.T) {
	page := freshPage(t, 40)
	t.Cleanup(Host(page, new(anim.Clock)))
	SizeWithin(page, Size{W: 900, H: 4000})
	page.Arrange(render.Rect{W: 900, H: 4000})
	if LayoutPending(page) {
		t.Error("a fresh page's first layout left a layout owed: its first styles and links invalidated what it had just measured")
	}
}

func TestAFreshPageAllocatesWithinBudget(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	freshPage(t, 4)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	page := freshPage(t, 40)
	t.Cleanup(Host(page, new(anim.Clock)))
	SizeWithin(page, Size{W: 900, H: 4000})
	page.Arrange(render.Rect{W: 900, H: 4000})
	runtime.ReadMemStats(&after)
	got := after.Mallocs - before.Mallocs
	const budget = 23400
	if got > budget {
		t.Errorf("a fresh page of 40 items allocated %d times to build and lay out, budget %d", got, budget)
	}
}
