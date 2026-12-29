package client

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

// controls are the roles a screen reader stops at, which need a name.
var controls = []widget.Role{
	widget.RoleButton, widget.RoleToggleButton, widget.RoleEntry, widget.RoleTextArea, widget.RoleCheckBox, widget.RoleSwitch,
	widget.RoleSlider, widget.RoleComboBox, widget.RoleRadio, widget.RoleCalendar, widget.RoleList, widget.RoleTabList, widget.RoleSplitter,
}

// read visits what is on show below w as a screen reader does.
func read(w widget.Widget, visit func(widget.Widget)) {
	if !widget.IsVisible(w) {
		return
	}
	visit(w)
	for _, k := range widget.AppendAccessibleChildren(w, nil) {
		read(k, visit)
	}
}

// unlisted reports the lists of the toolkit and what they put around a line,
// which have no role in any app yet; the lines themselves are held to theirs.
func unlisted(w widget.Widget) bool {
	return strings.HasPrefix(strings.ToLower(fmt.Sprintf("%T", w)), "*widget.list")
}

// named holds every control on show under root to have a name, and what the
// keyboard goes to a role.
func (hs *harness) named(t *testing.T, where string, root widget.Widget) {
	t.Helper()
	seen := 0
	hs.run(func() {
		read(root, func(w widget.Widget) {
			d := widget.Describe(w)
			if slices.Contains(controls, d.Role) {
				seen++
				if d.Name == "" {
					t.Errorf("%s: %T, a %s, has no name", where, w, d.Role)
				}
			}
			if widget.FirstFocusable(w) == w && !unlisted(w) && d.Role == widget.RoleNone {
				t.Errorf("%s: the keyboard goes to %T, which has no role", where, w)
			}
		})
	})
	if seen == 0 {
		t.Errorf("%s: nothing to name", where)
	}
}

func TestEveryControlIsNamedForAScreenReader(t *testing.T) {
	treetest.BundledIcons(t)
	f := busy(aWeek(t))
	hs := newHarness(t, f).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	for _, v := range viewOrder {
		hs.do(func() { hs.c.views.open(v.kind) })
		win.draw(t)
		hs.named(t, viewNames[v.kind], hs.c.Root())
	}
	hs.do(func() { hs.c.views.open(weekView) })
	for name, open := range map[string]func(){
		"an event":      func() { hs.edit(t, october(21), "Demo") },
		"an invitation": func() { hs.edit(t, october(20), "Interview: Alan") },
		"a new event":   func() { hs.do(hs.c.composeHere) },
		"a repetition": func() {
			e := hs.edit(t, october(21), "Lunch with Ana")
			hs.run(func() { e.repeat.choose(len(e.repeat.rules)) })
		},
		"a todo": func() { hs.do(func() { hs.c.openTodo(f.todos[1]) }) },
		"the search": func() {
			hs.do(hs.c.find)
			v := hs.finder(t)
			hs.do(func() { v.input.SetText("re") })
		},
		"an invitation by mail": func() { hs.do(func() { hs.c.take("i.ics", calendarFile("REQUEST", "Board"), dropPlace{}) }) },
	} {
		open()
		hs.named(t, name, hs.popover(t).Content)
	}
}

// aBusyMonth is October with n events on it.
func aBusyMonth(t *testing.T, n int) *fakeCalendar {
	f := aWeek(t)
	for i := range n {
		start := time.Date(2026, time.October, 1+i%31, 6+i/31%14, 0, 0, 0, zone)
		f.event(teamCalendar, "Meeting", calendarapi.At(start), calendarapi.At(start.Add(usualLength)))
	}
	return f
}

const manyEvents = 2000

// A month of many events is read from the service once, whatever the views and
// the days shown of it, and again only once it changed.
func TestAMonthOfManyEventsIsReadOnce(t *testing.T) {
	treetest.BundledIcons(t)
	f := aBusyMonth(t, manyEvents)
	hs := newHarness(t, f).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	hs.do(func() { hs.c.views.open(monthView) })
	win.draw(t)
	before := len(f.called("Occurrences"))
	for _, kind := range []viewKind{weekView, dayView, monthView} {
		hs.do(func() { hs.c.views.open(kind) })
		win.draw(t)
	}
	hs.do(func() { hs.c.goTo(october(14)) })
	win.draw(t)
	if got := len(f.called("Occurrences")); got != before {
		t.Errorf("read %d times more", got-before)
	}
	hs.do(hs.c.Changed)
	if got := len(f.called("Occurrences")); got == before {
		t.Error("a change is not read")
	}
}

// At rest the window paints nothing and allocates nothing.
func TestTheWindowCostsNothingAtRest(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, aBusyMonth(t, manyEvents)).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	for _, v := range viewOrder {
		hs.do(func() { hs.c.views.open(v.kind) })
		win.draw(t)
		hs.run(func() {
			for range 60 {
				win.d.Frame(t)
			}
			if got := win.d.Frame(t); got.Painted != 0 || got.Arranges > 1 || testbuild.AllocBudgetsHold && got.Allocs != 0 {
				t.Errorf("%s: at rest a frame paints %d pixels and allocates %d times", viewNames[v.kind], got.Painted, got.Allocs)
			}
		})
	}
}

// Scrolling the hours moves the pixels there are and paints the strip that
// comes in.
func TestScrollingTheHoursMovesPixels(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, aWeek(t)).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	win.draw(t)
	hs.run(func() {
		grid := treetest.All[*widget.TimeGrid](hs.c.Root())[0]
		b := grid.Bounds()
		moved := 0
		for range 4 {
			grid.ScrollBy(0, 1)
			f := win.d.Frame(t)
			moved += f.Moves
			if f.Moves > 0 && f.Painted > b.W*b.H/2 {
				t.Errorf("a step paints %d pixels of %d", f.Painted, b.W*b.H)
			}
		}
		if moved == 0 {
			t.Error("no pixels were moved")
		}
	})
}
