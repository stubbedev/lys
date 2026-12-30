package client

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

func urgent(l level) func(*calendarapi.Task) {
	return func(t *calendarapi.Task) { t.Todo.Priority = levelPriorities[l] }
}

func tagged(tags ...string) func(*calendarapi.Task) {
	return func(t *calendarapi.Task) { t.Todo.Categories = tags }
}

func aMixedList(t *testing.T) *fakeCalendar {
	f := aWeek(t)
	f.todos = nil
	f.todo(groceries, "Milk", due(onDay(24)), urgent(levelLow))
	f.todo(groceries, "apples", tagged("fruit"))
	f.todo(groceries, "Bread", due(onDay(22)), urgent(levelHigh), func(t *calendarapi.Task) { t.UID = "bread" })
	f.todo(groceries, "Yeast", partOf("bread"))
	f.todo(workTodos, "Call Ana", urgent(levelHigh), tagged("phone", "ana"))
	return f
}

func TestTheTodosAreSortedAsChosen(t *testing.T) {
	for _, c := range []struct {
		by   sorting
		want []string
	}{
		{asPlaced, []string{"Milk", "apples", "Bread", "  Yeast"}},
		{soonest, []string{"Bread", "  Yeast", "Milk", "apples"}},
		{mostUrgent, []string{"Bread", "  Yeast", "Milk", "apples"}},
		{alphabetic, []string{"apples", "Bread", "  Yeast", "Milk"}},
	} {
		t.Run(sortingNames[c.by], func(t *testing.T) {
			hs := newHarness(t, aMixedList(t)).start()
			v := hs.todoView(ofGroceries)
			hs.do(func() { v.sort(c.by) })
			hs.expect(v, c.want...)
			hs.run(func() {
				if v.ordered() != (c.by == asPlaced) {
					t.Error("a todo can be put after another where that is not the order, or not where it is")
				}
			})
		})
	}
}

func TestTheSieveLetsThroughWhatIsChosen(t *testing.T) {
	for _, c := range []struct {
		name string
		by   sieve
		want []string
	}{
		{"all", sieve{}, []string{"Milk", "apples", "Bread", "  Yeast", "Call Ana"}},
		{"a priority with the parts", sieve{Priorities: []level{levelHigh}}, []string{"Bread", "  Yeast", "Call Ana"}},
		{"one of two priorities", sieve{Priorities: []level{levelHigh, levelLow}}, []string{"Milk", "Bread", "  Yeast", "Call Ana"}},
		{"a list", sieve{Lists: []calendarapi.CalendarID{workTodos}}, []string{"Call Ana"}},
		{"a tag", sieve{Tags: []string{"fruit", "gone"}}, []string{"apples"}},
		{"both of two kinds", sieve{Priorities: []level{levelHigh}, Lists: []calendarapi.CalendarID{groceries}}, []string{"Bread", "  Yeast"}},
		{"nothing", sieve{Priorities: []level{levelMedium}}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			hs := newHarness(t, aMixedList(t)).start()
			v := hs.todoView(todoFilter{scope: todosAll})
			hs.do(func() {
				v.group(byNothing)
				v.sift(c.by)
			})
			hs.expect(v, c.want...)
			hs.run(func() {
				if v.empty.Visible() != (c.want == nil) || v.sieved.Visible() == c.by.open() {
					t.Error("an empty view or the labels show wrongly")
				}
			})
		})
	}
}

func TestALabelOfTheSieveIsDropped(t *testing.T) {
	hs := newHarness(t, aMixedList(t)).start()
	v := hs.todoView(todoFilter{scope: todosAll})
	hs.do(func() { v.group(byNothing) })
	hs.do(pick(t, v.arrangeMenu(), "Priority", "High priority"))
	hs.do(pick(t, v.arrangeMenu(), "Tag", "ana"))
	hs.expect(v, "Call Ana")
	drop := func(name string) {
		t.Helper()
		var do func()
		hs.run(func() {
			for _, b := range treetest.All[*widget.Button](v.sieved) {
				if b.AccessibleName() == name {
					do = b.OnClick
				}
			}
		})
		if do == nil {
			t.Fatalf("no label is called %q", name)
		}
		hs.do(do)
	}
	drop("Stop filtering by ana")
	hs.expect(v, "Bread", "  Yeast", "Call Ana")
	hs.do(func() { v.showOnly(ofGroceries) })
	hs.expect(v, "Milk", "apples", "Bread", "  Yeast")
	hs.do(func() { v.showOnly(todoFilter{scope: todosAll}) })
	hs.expect(v, "Bread", "  Yeast", "Call Ana")
	hs.do(pick(t, v.arrangeMenu(), "Show All"))
	hs.expect(v, "Milk", "apples", "Bread", "  Yeast", "Call Ana")
}

func TestWhatIsChosenOfTheTodosIsRemembered(t *testing.T) {
	want := Remembered{
		Sorts:  map[todoScope]sorting{todosAll: alphabetic},
		Sieves: map[todoScope]sieve{todosAll: {Priorities: []level{levelHigh, levelNone}, Tags: []string{"ana"}}},
	}
	f := remembering(t, want)
	got, err := f.Recall()
	if err != nil {
		t.Fatal(err)
	}
	if by := got.Sieves[todosAll]; got.Sorts[todosAll] != alphabetic || !slices.Equal(by.Priorities, []level{levelHigh, levelNone}) || !slices.Equal(by.Tags, []string{"ana"}) {
		t.Errorf("remembered %+v", got)
	}
}

func TestAnEmptyViewSaysWhy(t *testing.T) {
	for _, c := range []struct {
		name string
		of   todoFilter
		by   sieve
		want emptiness
	}{
		{"today", todoFilter{scope: todosToday}, sieve{}, doneForToday},
		{"all", todoFilter{scope: todosAll}, sieve{}, nothingToDo},
		{"sifted", todoFilter{scope: todosToday}, sieve{Priorities: []level{levelLow}}, nothingThrough},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := aWeek(t)
			f.todos = nil
			hs := newHarness(t, f).start()
			v := hs.todoView(c.of)
			hs.do(func() { v.sift(c.by) })
			hs.run(func() {
				for i, p := range v.empty.pages {
					if p.Visible() != (i == int(c.want)) {
						t.Errorf("page %d shows: %t", i, p.Visible())
					}
				}
			})
		})
	}
}

func TestTheSieveLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		t.Run(l.name, func(t *testing.T) {
			hs := newHarnessWith(t, busy(aWeek(t)), setup{style: l.style}).start()
			win := newFrames(t, hs, 1240, windowHeight)
			v := hs.todoView(todoFilter{scope: todosAll})
			hs.do(func() { v.sift(sieve{Priorities: []level{levelHigh}, Lists: []calendarapi.CalendarID{workTodos}}) })
			win.draw(t)
			win.shot(t, "todos-sieve-"+l.name)
		})
	}
}
