package client

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// The number of the week gives way first, then the names of the views, and the
// title only once nothing else can.
func TestTheTitleOfTheToolbarGivesWayLast(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarnessWith(t, aWeek(t), setup{faces: treetest.ShippedFaces(t)}).start()
	type parts struct{ week, names, title bool }
	at := func(width int) (p parts) {
		hs.run(func() {
			for range 2 {
				widget.ArrangeOwn(hs.c.Root(), render.Rect{W: width, H: windowHeight})
			}
			b := hs.c.bar
			p = parts{b.week.Visible(), b.kinds.Visible(), b.text.Bounds().W >= b.text.Measure(widget.Row, widget.Unknown).Nat}
			if b.kind.Visible() == p.names {
				t.Errorf("at %d the names of the views are on show: %t, and the list of them too", width, p.names)
			}
		})
		return p
	}
	if got := at(windowWidth); !got.title {
		t.Errorf("at its first width the window cuts the title: %+v", got)
	}
	if got, all := at(1600), (parts{true, true, true}); got != all {
		t.Errorf("with room for all it shows %+v", got)
	}
	var last parts
	var order []parts
	for width := 1600; width >= windowWidth/2; width -= 4 {
		if got := at(width); got != last {
			order, last = append(order, got), got
		}
	}
	for i, p := range order {
		if !p.title && (p.week || p.names) {
			t.Errorf("the title is cut before the rest in step %d of %+v", i, order)
		}
	}
	if len(order) < 3 || order[1] != (parts{false, true, true}) || order[2].names {
		t.Errorf("what gives way is %+v, want the week and then the names", order)
	}
	if got := at(leastViewW); got.week || got.names {
		t.Errorf("in the least width it shows %+v", got)
	}
}

func TestTheNamesOfTheViewsStayFromMonthToMonth(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarnessWith(t, aWeek(t), setup{faces: treetest.ShippedFaces(t)}).start()
	for width := 1100; width <= 1500; width += 20 {
		var named [2]bool
		for i, month := range []widget.Date{{Year: 2026, Month: 5, Day: 13}, {Year: 2026, Month: 9, Day: 16}} {
			hs.do(func() { hs.c.goTo(month) })
			hs.run(func() {
				widget.ArrangeOwn(hs.c.Root(), render.Rect{W: width, H: windowHeight})
				named[i] = hs.c.bar.kinds.Visible()
			})
		}
		if named[0] != named[1] {
			t.Errorf("at %d the names of the views are on show in May: %t, and in September: %t", width, named[0], named[1])
		}
	}
}
