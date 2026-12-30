package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// said are the names of the labels of the todo called summary.
func (hs *harness) labels(v *todos, summary string) (out []string) {
	hs.t.Helper()
	hs.run(func() {
		for _, r := range v.rows {
			if r.kind == todoLine && r.task.Todo.Summary == summary {
				for _, l := range v.labels(r) {
					out = append(out, widget.Describe(l).Name)
				}
			}
		}
	})
	return out
}

func (hs *harness) group(v *todos, g grouping) {
	hs.t.Helper()
	hs.do(func() { v.group(g) })
}

func pick(t *testing.T, items []widget.MenuItem, path ...string) func() {
	t.Helper()
	for i, label := range path {
		at := slices.IndexFunc(items, func(it widget.MenuItem) bool { return it.Label == label })
		if at < 0 {
			t.Fatalf("no %q in %+v", label, items)
		}
		if i == len(path)-1 {
			return items[at].Run()
		}
		items = items[at].Items
	}
	return nil
}

func TestTheTodosStandTogetherByWhatIsChosen(t *testing.T) {
	for _, c := range []struct {
		scope todoFilter
		by    grouping
		want  []string
	}{
		{todoFilter{scope: todosAll}, byList, []string{
			"# Work", "Send the invoice", "Call the printer", "Renew the domain", "Prepare the release", "  Write the notes", "  Ask Grace for the numbers",
			"# Groceries", "Milk", "Bread", "# Private", "Read a book",
		}},
		{todoFilter{scope: todosAll}, byDay, []string{
			"# Overdue", "Renew the domain", "# Today", "Send the invoice", "# Tomorrow", "Bread", "Call the printer",
			"# This Week", "Prepare the release", "  Write the notes", "  Ask Grace for the numbers", "# No day", "Milk", "Read a book",
		}},
		{todoFilter{scope: todosAll}, byPriority, []string{
			"# High priority", "Renew the domain", "# No priority", "Send the invoice", "Call the printer",
			"Prepare the release", "  Write the notes", "  Ask Grace for the numbers", "Milk", "Bread", "Read a book",
		}},
		{todoFilter{scope: todosAll}, byNothing, []string{
			"Send the invoice", "Call the printer", "Renew the domain", "Prepare the release", "  Write the notes", "  Ask Grace for the numbers",
			"Milk", "Bread", "Read a book",
		}},
		{todoFilter{scope: todosToday}, byList, []string{"# Work", "Renew the domain", "Send the invoice"}},
		{todoFilter{scope: todosUpcoming}, byPriority, []string{
			"# No priority", "Bread", "Call the printer", "Prepare the release", "  Write the notes", "  Ask Grace for the numbers",
		}},
	} {
		t.Run(scopeKeys[c.scope.scope]+" "+groupingNames[c.by], func(t *testing.T) {
			hs := newHarness(t, busy(aWeek(t))).start()
			v := hs.todoView(c.scope)
			hs.group(v, c.by)
			hs.expect(v, c.want...)
		})
	}
}

// A part with a day of its own stands on that day, away from its whole.
func TestAPartOfAnotherGroupStandsByItself(t *testing.T) {
	f := aList(t)
	f.todos[0].Todo.Due, f.todos[1].Todo.Due = onDay(23), onDay(21)
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.group(v, byDay)
	hs.expect(v, "# Today", "Cake", "# This Week", "Party", "  Candles", "# No day", "Milk", "Bread")
}

func TestWhatTodosStandTogetherByIsRememberedOfEachView(t *testing.T) {
	hs := newHarness(t, busy(aWeek(t))).start()
	v := hs.todoView(todoFilter{scope: todosAll})
	hs.group(v, byPriority)
	hs.todoView(ofGroceries)
	hs.expect(v, "Milk", "Bread", "# Done", "✓ Order the cake")
	hs.do(hs.c.Close)
	kept, err := hs.memory.Recall()
	if err != nil || kept.Groups[todosAll] != byPriority || len(kept.Groups) != 1 {
		t.Errorf("remembers %v, %v", kept.Groups, err)
	}
}

func TestGroupsAndPartsFold(t *testing.T) {
	hs := newHarness(t, busy(aWeek(t))).start()
	v := hs.todoView(todoFilter{scope: todosAll})
	press := func(a widget.KeyAction) { hs.do(func() { v.list.KeyAction(a, 0) }) }
	hs.choose(v, "Prepare the release")
	press(widget.KeyLeft)
	work := []string{"# Work", "Send the invoice", "Call the printer", "Renew the domain", "Prepare the release"}
	rest := []string{"# Groceries", "Milk", "Bread", "# Private", "Read a book"}
	hs.expect(v, append(slices.Clone(work), rest...)...)
	press(widget.KeyRight)
	hs.expect(v, append(append(slices.Clone(work), "  Write the notes", "  Ask Grace for the numbers"), rest...)...)
	hs.choose(v, "Send the invoice")
	press(widget.KeyLeft)
	hs.do(func() { v.list.Select(0) })
	press(widget.KeySpace)
	hs.expect(v, append([]string{"> Work"}, rest...)...)
	press(widget.KeyEnter)
	hs.expect(v, append(append(slices.Clone(work), "  Write the notes", "  Ask Grace for the numbers"), rest...)...)
}

func TestARowSaysWhatItsHeadingDoesNot(t *testing.T) {
	f := busy(aWeek(t))
	f.todo(workTodos, "Print the notes", partOf("release"), func(t *calendarapi.Task) { t.Done = 1 })
	hs := newHarness(t, f).start()
	v := hs.todoView(todoFilter{scope: todosAll})
	for _, c := range []struct {
		by      grouping
		summary string
		want    string
	}{
		{byList, "Prepare the release", "1 of 3 parts done|Every week|Fri, Oct 23, 12:00"},
		{byList, "Renew the domain", "High priority|Mon, Oct 19"},
		{byList, "Milk", ""},
		{byPriority, "Renew the domain", "Work|Mon, Oct 19"},
		{byDay, "Call the printer", "Work|Tomorrow, 10:30"},
		{byDay, "Bread", "Groceries"},
	} {
		hs.group(v, c.by)
		if got := strings.Join(hs.labels(v, c.summary), "|"); got != c.want {
			t.Errorf("%s, %s: %q, want %q", groupingNames[c.by], c.summary, got, c.want)
		}
	}
	hs.run(func() {
		at := slices.IndexFunc(v.rows, func(r todoRow) bool { return r.task.UID == "release" })
		if got, want := v.sentence(v.rows[at]), "Prepare the release, Fri, Oct 23, 12:00, Every week, 1 of 3 parts done, Work"; got != want {
			t.Errorf("reads %q, want %q", got, want)
		}
	})
}

func TestTheMenusOfATodoChangeIt(t *testing.T) {
	for _, c := range []struct {
		path []string
		want func(calendarapi.Task) bool
	}{
		{[]string{"Set Day", "Tomorrow"}, func(t calendarapi.Task) bool { return t.Todo.Due == onDay(22) }},
		{[]string{"Set Day", "Next Week"}, func(t calendarapi.Task) bool { return t.Todo.Due == onDay(26) }},
		{[]string{"Set Day", "No day"}, func(t calendarapi.Task) bool { return t.Todo.Due.IsZero() }},
		{[]string{"Set Priority", "Medium priority"}, func(t calendarapi.Task) bool { return t.Todo.Priority == todofield.Medium.Priority(0) }},
		{[]string{"Move to List", "Groceries"}, func(t calendarapi.Task) bool { return t.List == groceries }},
		{[]string{"Check Off"}, func(t calendarapi.Task) bool { return t.Done != 0 }},
	} {
		t.Run(strings.Join(c.path, " "), func(t *testing.T) {
			f := aWeek(t)
			hs := newHarness(t, f).start()
			hs.todoView(todoFilter{scope: todosAll})
			invoice := f.todos[0]
			hs.do(pick(t, hs.c.todoMenu(invoice), c.path...))
			at, err := f.task(invoice.Key)
			if err != nil || !c.want(f.todos[at]) {
				t.Errorf("it is %+v, %v", f.todos[at], err)
			}
		})
	}
}

// What a todo is already changes nothing, and of one that only reads there is
// nothing but to open it.
func TestAMenuLeavesATodoThatIsSoAlready(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.todoView(todoFilter{scope: todosAll})
	invoice := f.todos[0]
	for _, path := range [][]string{{"Set Day", "Today"}, {"Set Priority", "No priority"}, {"Move to List", "Work"}} {
		hs.do(pick(t, hs.c.todoMenu(invoice), path...))
	}
	if got := slices.Concat(f.called("ChangeTodo"), f.called("PlaceTodo")); len(got) != 0 {
		t.Errorf("asked for %q", got)
	}
	invoice.ReadOnly = true
	hs.run(func() {
		if items := hs.c.todoMenu(invoice); len(items) != 1 || items[0].Label != "Open" {
			t.Errorf("a todo that only reads has %+v", items)
		}
	})
}

func TestATodoIsAddedInAGroup(t *testing.T) {
	for _, c := range []struct {
		name  string
		by    grouping
		group todoGroup
		text  string
		want  func(calendarapi.Task) bool
	}{
		{"a list", byList, listGroup{groceries}, "Eggs", func(t calendarapi.Task) bool { return t.List == groceries && t.Todo.Due.IsZero() }},
		{"a day", byDay, dayGroup{october(22)}, "Eggs", func(t calendarapi.Task) bool { return t.Todo.Due == onDay(22) }},
		{"a day that the words are not of", byDay, dayGroup{october(22)}, "Eggs friday", func(t calendarapi.Task) bool { return t.Todo.Due == onDay(23) }},
		{"a priority", byPriority, levelGroup{todofield.High}, "Eggs", func(t calendarapi.Task) bool { return todofield.LevelOf(t.Todo.Priority) == todofield.High }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := busy(aWeek(t))
			hs := newHarness(t, f).start()
			win := newFrames(t, hs, windowWidth, windowHeight)
			v := hs.todoView(todoFilter{scope: todosAll})
			hs.group(v, c.by)
			win.draw(t)
			hs.do(func() { v.addTo(c.group) })
			win.draw(t)
			hs.run(func() {
				if hs.focused != widget.Widget(v.inline.Entry) {
					t.Errorf("the keyboard is on %T", hs.focused)
				}
			})
			hs.do(func() { v.inline.write(c.text) })
			added := f.todos[slices.IndexFunc(f.todos, func(t calendarapi.Task) bool { return t.Todo.Summary == "Eggs" })]
			if !c.want(added) {
				t.Errorf("added %+v", added)
			}
			field := "+ " + c.group.title(hs.c)
			if !slices.Contains(hs.lines(v), field) {
				t.Error("the field left after one todo")
			}
			hs.do(func() { v.inline.OnEscape() })
			if slices.Contains(hs.lines(v), field) {
				t.Error("Escape leaves the field there")
			}
		})
	}
}

func TestNothingIsAddedToTheDaysThatWentBy(t *testing.T) {
	hs := newHarness(t, busy(aWeek(t))).start()
	v := hs.todoView(todoFilter{scope: todosAll})
	hs.group(v, byDay)
	hs.run(func() {
		for _, g := range []struct {
			group todoGroup
			takes bool
		}{{spanLate, false}, {dayGroup{october(21)}, true}, {spanWeek, true}, {spanNever, true}, {doneGroup{}, false}} {
			adds := len(treetest.All[*widget.Button](newHeadingRow(v, todoRow{kind: headLine, group: g.group}))) > 0
			if g.group.takes(hs.c) != g.takes || adds != g.takes {
				t.Errorf("%s: takes %t, has a button %t", g.group.title(hs.c), g.group.takes(hs.c), adds)
			}
		}
	})
}

// A todo that is checked off keeps its row, so that its circle fills and it
// folds away; the rows of the others are not made anew either.
func TestTheRowsStayAsATodoIsCheckedOff(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	hs.run(func() { hs.held = []func(){} })
	v := hs.todoView(ofGroceries)
	win.draw(t)
	rows := func() map[string]widget.Widget {
		out := map[string]widget.Widget{}
		hs.run(func() {
			v.list.EachRow(func(w widget.Widget) {
				if r, ok := w.(*taskRow); ok {
					out[r.r.task.Todo.Summary] = r
				}
			})
		})
		return out
	}
	before := rows()
	hs.choose(v, "Milk")
	hs.do(func() { v.list.KeyAction(widget.KeySpace, 0) })
	win.draw(t)
	after := rows()
	for name, w := range before {
		if after[name] != w {
			t.Errorf("the row of %s was made anew", name)
		}
	}
	hs.run(func() {
		if r := after["Milk"].(*taskRow); !r.check.Checked() || !strings.HasPrefix(widget.Describe(r).Name, "Milk, Done") {
			t.Errorf("it says %q", widget.Describe(r).Name)
		}
	})
	hs.do(hs.elapse)
	hs.do(hs.elapse)
	hs.expect(v, "Party", "  Cake", "  Candles", "Bread", "# Done", "✓ Milk")
}

func TestATodoOpenedAgainStays(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	hs.run(func() { hs.held = []func(){} })
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.do(func() { v.list.KeyAction(widget.KeySpace, 0) })
	hs.do(hs.said().do)
	hs.do(hs.elapse)
	hs.do(hs.elapse)
	hs.expect(v, "Party", "  Cake", "  Candles", "Milk", "Bread")
}

func TestTheKeysOfATodoAreForTheListAlone(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.run(func() {
		of := []string{setDayAction.Name, setPriorityAction.Name, setListAction.Name}
		at := slices.IndexFunc(keySections, func(s keymap.Section[*Client]) bool { return s.Name == "calendar-keys-chosen" })
		for _, a := range keySections[at].Actions {
			if !slices.Contains(of, a.Name) {
				continue
			}
			if !a.AppliesTo(hs.c, v.list) || a.AppliesTo(hs.c, hs.c.side.month) {
				t.Errorf("%s applies in the wrong place", a.Name)
			}
		}
		if hs.focused == widget.Widget(v.add.Entry) {
			t.Error("the keyboard is in the field")
		}
	})
	hs.key(v.list, xkb.KeyLeft, 0)
	hs.run(func() {
		if v.filter != ofGroceries {
			t.Error("Left went on to another list")
		}
	})
	hs.key(nil, xkb.KeyPageDown, app.ModCtrl)
	hs.run(func() {
		if v.filter == ofGroceries {
			t.Error("Ctrl+Page Down stays")
		}
	})
}

// The row of a todo that was checked off gets lower until it is gone, and those
// below move up with it; where less motion is asked for it goes at once.
func TestTheRowOfATodoCheckedOffFoldsAway(t *testing.T) {
	for _, c := range []struct {
		name   string
		motion anim.Motion
	}{{"full", anim.MotionFull}, {"reduced", anim.MotionReduced}, {"none", anim.MotionNone}} {
		t.Run(c.name, func(t *testing.T) {
			hs := newHarness(t, aList(t)).start()
			win := newFrames(t, hs, windowWidth, windowHeight)
			hs.run(func() {
				hs.after = win.d.After
				widget.SetTheme(widget.Current().WithAnimations(true))
				win.d.SetMotion(c.motion)
			})
			v := hs.todoView(todoFilter{scope: todosAll})
			win.draw(t)
			hs.choose(v, "Milk")
			bounds := func(summary string) (at render.Rect, there bool) {
				hs.run(func() {
					i := slices.IndexFunc(v.rows, func(r todoRow) bool { return r.task.Todo.Summary == summary })
					if i >= 0 {
						at, there = v.list.ItemBounds(i)
					}
				})
				return at, there
			}
			whole, _ := bounds("Milk")
			hs.do(func() { v.list.KeyAction(widget.KeySpace, 0) })
			frames, between := 0, map[int]bool{}
			for last := whole.H; ; frames++ {
				win.frame(t)
				now, there := bounds("Milk")
				if !there {
					break
				}
				if next, _ := bounds("Bread"); next.Y != now.Y+now.H {
					t.Fatalf("the row below is at %d, not at %d", next.Y, now.Y+now.H)
				}
				if now.H > last || frames > 400 {
					t.Fatalf("after %d frames it is %d high, after %d", frames, now.H, last)
				}
				if last = now.H; last > 1 && last < whole.H {
					between[last] = true
				}
			}
			if after, _ := bounds("Bread"); after.Y != whole.Y {
				t.Errorf("the next row ends at %d, not at %d", after.Y, whole.Y)
			}
			if moved := len(between) > 3; moved != c.motion.Travels() || !moved && len(between) > 0 {
				t.Errorf("it was seen at %d heights on its way", len(between))
			}
		})
	}
}
