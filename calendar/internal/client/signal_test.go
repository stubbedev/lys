package client

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

// openTodo is the view of the todos of the groceries with the page of one that
// has parts.
func (hs *harness) openTodo(t *testing.T) *todos {
	t.Helper()
	v := hs.todoView(ofGroceries)
	hs.do(func() {
		v.page.open(v.tasks[slices.IndexFunc(v.tasks, func(t calendarapi.Task) bool { return t.UID == "party" })])
	})
	if got := hs.parts(v); len(got) != 2 {
		t.Fatalf("the page has the parts %q", got)
	}
	return v
}

func TestASignalThatChangesNothingDrawsNothing(t *testing.T) {
	treetest.BundledIcons(t)
	view := func(k viewKind) func(*testing.T, *harness) {
		return func(_ *testing.T, hs *harness) { hs.do(func() { hs.c.views.open(k) }) }
	}
	for name, open := range map[string]func(*testing.T, *harness){
		"week":   view(weekView),
		"month":  view(monthView),
		"agenda": view(agendaView),
		"year":   view(yearView),
		"todos":  func(_ *testing.T, hs *harness) { hs.todoView(todoFilter{scope: todosAll}) },
		"board": func(_ *testing.T, hs *harness) {
			v := hs.todoView(todoFilter{scope: todosAll})
			hs.do(func() { v.layOut(asBoard) })
		},
		"sifted": func(_ *testing.T, hs *harness) {
			v := hs.todoView(todoFilter{scope: todosAll})
			hs.do(func() { v.sift(sieve{Lists: []calendarapi.CalendarID{groceries}}) })
		},
		"todo": func(t *testing.T, hs *harness) { hs.openTodo(t) },
	} {
		t.Run(name, func(t *testing.T) {
			f := aList(t)
			f.problems = troubled(t).problems[:1]
			hs := newHarness(t, f).start()
			open(t, hs)
			newFrames(t, hs, windowWidth, windowHeight)
			read, was := len(f.called("Calendars")), widget.DamageGeneration()
			hs.do(hs.c.Changed)
			if now := widget.DamageGeneration(); now != was {
				t.Errorf("the same answers change what shows %d times", now-was)
			}
			if len(f.called("Calendars")) == read {
				t.Error("nothing was read")
			}
		})
	}
}

func TestACalendarThatChangesLeavesTheOthersBe(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	// rows are the lines by their names, those of calendars apart from those of
	// lists.
	type line struct{ kind, name string }
	rows := func() map[line]widget.Widget {
		out := map[line]widget.Widget{}
		hs.run(func() {
			for _, row := range hs.c.side.rows.Children() {
				said := widget.Describe(row)
				if said.Role == widget.RoleListItem {
					said = widget.Describe(widget.AppendAccessibleChildren(row, nil)[0])
				}
				out[line{fmt.Sprintf("%T", row), said.Name}] = row
			}
		})
		return out
	}
	for name, tt := range map[string]struct {
		change func()
		other  []string
	}{
		"nothing":         {change: func() {}},
		"a name":          {change: func() { f.calendars[1].Look.Name = "Crew" }, other: []string{"Team"}},
		"a colour":        {change: func() { f.calendars[3].Look.Color = "#123456" }, other: []string{"Personal"}},
		"a state":         {change: func() { f.calendars[4].State = calendarapi.Offline }, other: []string{"Family"}},
		"one that goes":   {change: func() { f.calendars[7].Holds = calendarapi.Holds{} }, other: []string{"Holidays", "Subscriptions"}},
		"one not on show": {change: func() { f.calendars[0].Look.Shown = false }},
	} {
		t.Run(name, func(t *testing.T) {
			f.mu.Lock()
			f.calendars = aWeek(t).calendars
			f.mu.Unlock()
			hs.do(hs.c.Changed)
			was := rows()
			hs.changed(tt.change)
			now := rows()
			var other []string
			for of, row := range was {
				if now[of] != row {
					other = append(other, of.name)
				}
			}
			slices.Sort(other)
			if !slices.Equal(other, tt.other) {
				t.Errorf("the rows of %q are others, want those of %q", other, tt.other)
			}
		})
	}
}

// What a check in the sidebar does comes back as a signal, which leaves the
// check and the keyboard on it.
func TestACheckStaysAsItIsPressed(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	check := hs.check(t, "Team")
	for _, want := range []bool{false, true} {
		hs.do(check.Toggle)
		if now := hs.check(t, "Team"); now != check || now.Checked() != want {
			t.Errorf("after a press the check is another: %t, and on: %t", now != check, now.Checked())
		}
	}
	hs.changed(func() { hs.fake.calendars[1].Look.Shown = false })
	if check.Checked() || len(hs.fake.called("SetLook")) != 2 {
		t.Errorf("hidden elsewhere it is on: %t, and is hidden again: %q", check.Checked(), hs.fake.called("SetLook"))
	}
}

func TestThePartsOfATodoStayAsOneChanges(t *testing.T) {
	f := aList(t)
	hs := newHarness(t, f).start()
	v := hs.openTodo(t)
	lines := func() (out []widget.Widget) {
		hs.run(func() { out = slices.Clone(v.page.lines.Children()) })
		return out
	}
	was := lines()
	hs.changed(func() { f.todos[2].Todo.Summary = "Many candles" })
	now := lines()
	if len(was) != 2 || len(now) != 2 || now[0] != was[0] || now[1] == was[1] {
		t.Errorf("of %d parts one changed, and the others stay: %t", len(now), now[0] == was[0])
	}
	if got := hs.parts(v); !slices.Equal(got, []string{"Cake", "Many candles"}) {
		t.Errorf("the parts are %q", got)
	}
	hs.changed(func() { f.calendars[5].Look.Color = "#123456" })
	if after := lines(); after[0] == now[0] {
		t.Error("the parts keep the colour their list had")
	}
}

func TestTheProblemsStayAsOneIsSettled(t *testing.T) {
	f := troubled(t)
	hs := newHarness(t, f).start()
	hs.problems(t)
	rows := func() []widget.Widget { return slices.Clone(hs.c.problems.rows.Children()) }
	was := rows()
	hs.do(hs.c.Changed)
	if !slices.Equal(rows(), was) {
		t.Error("the same problems are listed anew")
	}
	hs.changed(func() { f.problems = slices.Delete(f.problems, 1, 2) })
	if now := rows(); !slices.Equal(now, slices.Delete(was, 1, 2)) {
		t.Error("the problems that are left are listed anew")
	}
}

func TestWhatIsSiftedByStaysAsItGrows(t *testing.T) {
	hs := newHarness(t, busy(aWeek(t))).start()
	v := hs.todoView(todoFilter{scope: todosAll})
	labels := func() (out []widget.Widget) {
		for i := range v.sieved.Len() {
			out = append(out, v.sieved.ChildAt(i).Child())
		}
		return out
	}
	hs.do(func() { v.sift(sieve{Lists: []calendarapi.CalendarID{workTodos}}) })
	was := labels()
	hs.do(func() { v.sift(sieve{Lists: []calendarapi.CalendarID{workTodos, groceries}}) })
	now := labels()
	if len(was) != 1 || len(now) != 2 || now[0] != was[0] {
		t.Fatalf("one more has %d labels in the place of %d", len(now), len(was))
	}
	hs.do(now[0].(*widget.Button).OnClick)
	if by := v.sieve(); !slices.Equal(by.Lists, []calendarapi.CalendarID{groceries}) || len(by.Priorities) != 0 || v.sieved.Len() != 1 {
		t.Errorf("a label that stayed leaves %+v", by)
	}
	hs.do(func() { v.sift(sieve{Priorities: []todofield.Level{todofield.High}}) })
	if len(labels()) != 1 {
		t.Errorf("%d labels say what it is sifted by", len(labels()))
	}
}
