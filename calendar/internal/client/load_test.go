package client

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/ui/widget"
)

const manyTodos = 1000

func TestTheLoadOfAWindowWithManyEvents(t *testing.T) {
	treetest.BundledIcons(t)
	f := aBusyMonth(t, manyEvents)
	for i := range manyTodos {
		f.todo(groceries, fmt.Sprintf("Todo %d", i), due(onDay(1+i%28)))
	}
	hs := newHarness(t, f).start()
	c := hs.c
	hs.do(func() { c.views.open(monthView) })
	m := &windowtest.Meter{Frames: newFrames(t, hs, windowWidth, windowHeight).d, Do: hs.do, Asked: f.asked}
	m.HoldOpening(t, windowWidth, windowHeight, func() (widget.Widget, func()) {
		c := New(c.cfg)
		c.Start()
		return c.Root(), c.Close
	}, windowtest.Load{Allocs: 32000, Bytes: 14900000, Painted: 1780000, Asked: 7})
	steps := func(at, from viewKind, open, step, changed windowtest.Load) {
		m.Hold(t, windowtest.Step{
			Name: "opening the " + viewNames[at], Do: func(i int) { c.views.open([]viewKind{from, at}[i%2]) },
			Within: open,
		},
			windowtest.Step{
				Name: "the next days of the " + viewNames[at], Do: func(i int) { c.goTo(october(8 + 7*(i%3))) },
				Within: step,
			},
			windowtest.Step{
				Name: "a change elsewhere in the " + viewNames[at], Do: func(int) { c.Changed() },
				Within: changed,
			})
	}
	steps(monthView, weekView,
		windowtest.Load{Allocs: 450, Bytes: 30000, Painted: 800000},
		windowtest.Load{Allocs: 250, Bytes: 20000, Painted: 990000},
		windowtest.Load{Allocs: 30000, Bytes: 8900000, Painted: 960000, Asked: 7})
	steps(weekView, monthView,
		windowtest.Load{Allocs: 450, Bytes: 30000, Painted: 800000},
		windowtest.Load{Allocs: 9000, Bytes: 2000000, Painted: 990000},
		windowtest.Load{Allocs: 35000, Bytes: 8200000, Painted: 960000, Asked: 5})
	steps(todosView, weekView,
		windowtest.Load{Allocs: 4000, Bytes: 7800000, Painted: 1830000},
		windowtest.Load{Allocs: 1800, Bytes: 650000, Painted: 990000},
		windowtest.Load{Allocs: 30000, Bytes: 7800000, Painted: 960000, Asked: 5})
	hs.do(c.find)
	find := hs.finder(t)
	m.Frames = newFramesOf(t, hs, find, 420, 460).d
	m.Hold(t, windowtest.Step{
		Name: "typing in the search", Do: func(i int) { find.look(windowtest.Typed("meeting", i)) },
		Within: windowtest.Load{Allocs: 5300, Bytes: 300000, Painted: 170000, Asked: 1},
	})
	hs.do(c.composeHere)
	content := hs.popover(t).Content
	m.Frames = newFramesOf(t, hs, content, 420, 700).d
	m.Hold(t, windowtest.Step{
		Name: "typing in an event", Do: func(int) { treetest.All[*widget.Entry](content)[0].Insert("a") },
		Within: windowtest.Load{Allocs: 250, Bytes: 10000, Painted: 13000},
	})
}
