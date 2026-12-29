package client

import (
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/ui/widget"
)

// newServed is the window on lys-calendar itself, over a bus of the test's own.
func newServed(t *testing.T) *harness {
	t.Helper()
	bus := dbustest.Start(t)
	calendartest.Serve(t, bus.Conn(t), now)
	return newHarnessWith(t, newFake(), setup{service: calendarapi.NewClient(bus.Conn(t))}).start()
}

func (hs *harness) reread() { hs.do(hs.c.Changed) }

func TestTodosAreWrittenNestedAndCheckedOffInTheService(t *testing.T) {
	hs := newServed(t)
	v := hs.todoView(todoFilter{scope: todosAll})
	for _, words := range []string{"Party", "Cake", "Milk tomorrow 9:00"} {
		hs.do(func() { v.add.OnActivate(words) })
	}
	all := []string{"# " + calendartest.Name, "Party", "Cake", "Milk"}
	hs.expect(v, all...)

	hs.choose(v, "Cake")
	hs.do(func() { v.list.TrapTab(widget.FocusForward) })
	hs.expect(v, "# "+calendartest.Name, "Party", "  Cake", "Milk")
	hs.do(hs.said().do)
	hs.expect(v, all...)

	hs.choose(v, "Milk")
	hs.do(func() { v.list.KeyAction(widget.KeyUp, widget.ModAlt) })
	hs.expect(v, "# "+calendartest.Name, "Party", "Milk", "Cake")

	hs.do(func() { v.list.KeyAction(widget.KeySpace, 0) })
	hs.reread()
	hs.expect(v, "# "+calendartest.Name, "Party", "Cake")
	hs.do(hs.said().do)
	hs.reread()
	hs.expect(v, "# "+calendartest.Name, "Party", "Milk", "Cake")
}

func TestAnEventIsWrittenChangedAndDeletedInTheService(t *testing.T) {
	hs := newServed(t)
	hs.do(hs.c.composeHere)
	e := hs.editing(t)
	hs.run(func() { e.title.SetText("Lunch with Bea friday 12:30 at Noma") })
	hs.enter(e, e.title)
	if got := hs.find(t, october(23), "Lunch with Bea"); got.Detail != "Noma" {
		t.Errorf("it is at %q", got.Detail)
	}
	e = hs.edit(t, october(23), "Lunch with Bea")
	hs.run(func() { e.title.SetText("Dinner with Bea") })
	hs.enter(e, e.title)
	hs.reread()
	id := hs.find(t, october(23), "Dinner with Bea").ID
	hs.do(func() { hs.c.removeByID(id) })
	hs.reread()
	if got := hs.titles(october(23), october(23)); len(got) != 0 {
		t.Errorf("left are %q", got)
	}
	hs.do(hs.said().do)
	hs.reread()
	hs.find(t, october(23), "Dinner with Bea")
}
