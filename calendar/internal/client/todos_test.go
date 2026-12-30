package client

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// todoView opens the todos on those of f.
func (hs *harness) todoView(f todoFilter) *todos {
	hs.t.Helper()
	hs.do(func() { hs.c.showTodos(f) })
	var v *todos
	hs.run(func() { v = hs.c.views.shown.(*todos) })
	return v
}

// lines are the rows in words: headings after a #, parts further in, and those
// that are done after a tick.
func (hs *harness) lines(v *todos) (out []string) {
	hs.run(func() {
		for _, r := range v.rows {
			switch {
			case r.kind == addLine:
				out = append(out, "+ "+r.group.title(hs.c))
			case r.isHeading() && r.folded:
				out = append(out, "> "+r.group.title(hs.c))
			case r.isHeading():
				out = append(out, "# "+r.group.title(hs.c))
			case r.task.Done != 0:
				out = append(out, strings.Repeat("  ", r.depth)+"✓ "+r.task.Todo.Summary)
			default:
				out = append(out, strings.Repeat("  ", r.depth)+r.task.Todo.Summary)
			}
		}
	})
	return out
}

func (hs *harness) expect(v *todos, want ...string) {
	hs.t.Helper()
	if got := hs.lines(v); !slices.Equal(got, want) {
		hs.t.Errorf("the todos are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func (hs *harness) choose(v *todos, summary string) {
	hs.t.Helper()
	found := false
	hs.run(func() {
		at := slices.IndexFunc(v.rows, func(r todoRow) bool { return r.kind == todoLine && r.task.Todo.Summary == summary })
		if found = at >= 0; found {
			v.list.Select(at)
		}
	})
	if !found {
		hs.t.Fatalf("no todo %q in %q", summary, hs.lines(v))
	}
}

func partOf(uid string) func(*calendarapi.Task) {
	return func(t *calendarapi.Task) { t.Parent = uid }
}

// aList is a fake with a party to plan in one list.
func aList(t *testing.T) *fakeCalendar {
	f := aWeek(t)
	f.todos = nil
	f.todo(groceries, "Party", func(t *calendarapi.Task) { t.UID = "party" })
	f.todo(groceries, "Cake", partOf("party"))
	f.todo(groceries, "Candles", partOf("party"))
	f.todo(groceries, "Milk")
	f.todo(groceries, "Bread")
	return f
}

var ofGroceries = todoFilter{scope: todosOf, list: groceries}

func TestTheTodosAreListedByDayAndByList(t *testing.T) {
	f := aWeek(t)
	f.todo(workTodos, "Renew the domain", due(onDay(19)))
	f.todo(localCalendar, "Read a book")
	hs := newHarness(t, f).start()
	v := hs.todoView(todoFilter{scope: todosToday})
	hs.expect(v, "# Overdue", "Renew the domain", "# Today", "Send the invoice")
	hs.todoView(todoFilter{scope: todosUpcoming})
	hs.expect(v, "# Tomorrow", "Call the printer", "# Friday, October 23, 2026", "# Saturday, October 24, 2026", "# Sunday, October 25, 2026",
		"# Monday, October 26, 2026", "# Tuesday, October 27, 2026", "# Wednesday, October 28, 2026")
	hs.todoView(todoFilter{scope: todosAll})
	hs.expect(v, "# Work", "Send the invoice", "Call the printer", "Renew the domain", "# Private", "Read a book")
	hs.todoView(ofGroceries)
	hs.expect(v, "# Done", "✓ Order the cake")
}

func always(_, _ calendarapi.Task) bool { return true }

func TestPartsStandBelowWhatTheyAreAPartOf(t *testing.T) {
	task := func(uid, parent string) calendarapi.Task { return calendarapi.Task{UID: uid, Parent: parent} }
	for _, c := range []struct {
		name  string
		tasks []calendarapi.Task
		want  string
	}{
		{"none", nil, ""},
		{"in the order they come in", []calendarapi.Task{task("a", ""), task("b", "")}, "a0 b0"},
		{"before their whole", []calendarapi.Task{task("b", "a"), task("a", ""), task("c", "b")}, "a0 b1 c2"},
		{"of a whole that is not there", []calendarapi.Task{task("b", "gone")}, "b0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, r := range treeOf(c.tasks, always) {
				got = append(got, r.task.UID+string(rune('0'+r.depth)))
			}
			if s := strings.Join(got, " "); s != c.want {
				t.Errorf("laid out as %q, want %q", s, c.want)
			}
		})
	}
}

// Todos that are parts of each other in a ring are still listed.
func TestARingOfPartsIsNotLost(t *testing.T) {
	rows := treeOf([]calendarapi.Task{{UID: "a", Parent: "b"}, {UID: "b", Parent: "a"}, {UID: "c", Parent: "c"}}, always)
	if len(rows) != 3 {
		t.Errorf("%d of 3 todos are listed", len(rows))
	}
}

func TestTabMakesATodoAPartAndShiftTabTakesItOut(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	v := hs.todoView(ofGroceries)
	tab := func(dir widget.FocusDirection) (took bool) {
		hs.do(func() { took = v.list.TrapTab(dir) })
		return took
	}
	hs.choose(v, "Milk")
	if !tab(widget.FocusForward) {
		t.Error("Tab went on to the next control")
	}
	hs.expect(v, "Party", "  Cake", "  Candles", "  Milk", "Bread")
	hs.do(hs.said().do)
	hs.expect(v, "Party", "  Cake", "  Candles", "Milk", "Bread")

	hs.choose(v, "Candles")
	if !tab(widget.FocusBackward) {
		t.Error("Shift+Tab went back a control")
	}
	hs.expect(v, "Party", "  Cake", "Candles", "Milk", "Bread")

	hs.choose(v, "Party")
	if tab(widget.FocusForward) || tab(widget.FocusBackward) {
		t.Error("the first todo has none to be a part of, and Tab stays on it")
	}
}

func TestAltAndTheArrowsMoveATodoAmongItsLike(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	v := hs.todoView(ofGroceries)
	press := func(a widget.KeyAction) { hs.do(func() { v.list.KeyAction(a, widget.ModAlt) }) }
	hs.choose(v, "Bread")
	press(widget.KeyUp)
	hs.expect(v, "Party", "  Cake", "  Candles", "Bread", "Milk")
	press(widget.KeyUp)
	hs.expect(v, "Bread", "Party", "  Cake", "  Candles", "Milk")
	calls := len(hs.fake.called("PlaceTodo"))
	press(widget.KeyUp)
	if got := len(hs.fake.called("PlaceTodo")); got != calls {
		t.Error("the first todo was moved up")
	}
	press(widget.KeyDown)
	hs.expect(v, "Party", "  Cake", "  Candles", "Bread", "Milk")
}

func TestATodoCheckedOffStaysAMoment(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	hs.run(func() { hs.held = []func(){} })
	v := hs.todoView(todoFilter{scope: todosAll})
	hs.choose(v, "Milk")
	hs.do(func() { v.list.KeyAction(widget.KeySpace, 0) })
	hs.expect(v, "# Groceries", "Party", "  Cake", "  Candles", "✓ Milk", "Bread")
	hs.do(hs.elapse)
	hs.expect(v, "# Groceries", "Party", "  Cake", "  Candles", "✓ Milk", "Bread")
	hs.do(hs.elapse)
	hs.expect(v, "# Groceries", "Party", "  Cake", "  Candles", "Bread")
	hs.do(hs.said().do)
	hs.expect(v, "# Groceries", "Party", "  Cake", "  Candles", "Milk", "Bread")
}

// Each todo that is checked off has the ones before it wait with it, and the
// keyboard goes on to the next that is open.
func TestTodosCheckedOffInARowLeaveTogether(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	hs.run(func() { hs.held = []func(){} })
	v := hs.todoView(todoFilter{scope: todosAll})
	press := func(a widget.KeyAction) { hs.do(func() { v.list.KeyAction(a, 0) }) }
	hs.choose(v, "Cake")
	press(widget.KeySpace)
	var first []func()
	hs.run(func() { first, hs.held = hs.held, []func(){} })
	press(widget.KeySpace)
	hs.do(func() {
		for _, fire := range first {
			fire()
		}
	})
	hs.do(hs.elapse)
	hs.expect(v, "# Groceries", "Party", "  ✓ Cake", "  ✓ Candles", "Milk", "Bread")
	hs.do(hs.elapse)
	hs.expect(v, "# Groceries", "Party", "Milk", "Bread")
	press(widget.KeySpace)
	hs.expect(v, "# Groceries", "Party", "✓ Milk", "Bread")
	press(widget.KeyUp)
	press(widget.KeySpace)
	hs.expect(v, "# Groceries", "Party", "Milk", "Bread")
	hs.run(func() {
		if r, _ := v.list.chosenRow(); r.task.Todo.Summary != "Milk" {
			t.Errorf("the keyboard went on to %q from one that was opened again", r.task.Todo.Summary)
		}
	})
}

func TestATodoThatCouldNotBeCheckedOffIsOpenAgain(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	hs.run(func() { hs.held = []func(){} })
	v := hs.todoView(ofGroceries)
	hs.fake.refuse("SetDone", errors.New("no space"))
	hs.choose(v, "Milk")
	hs.do(func() { v.list.KeyAction(widget.KeySpace, 0) })
	hs.expect(v, "Party", "  Cake", "  Candles", "Milk", "Bread")
	hs.fake.refuse("SetDone", nil)
	hs.do(hs.said().do)
	hs.expect(v, "Party", "  Cake", "  Candles", "✓ Milk", "Bread")
}

func TestANewTodoReadsItsWords(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	v := hs.todoView(todoFilter{scope: todosToday})
	hs.key(nil, 'N', app.ModCtrl|app.ModShift)
	hs.run(func() {
		if hs.focused != widget.Widget(v.add.Entry) {
			t.Errorf("the keyboard is on %T", hs.focused)
		}
		v.add.SetText("Water the plants tomorrow 9:00")
		if got := understood(v.add); got != "Tomorrow, 09:00" {
			t.Errorf("reads %q", got)
		}
	})
	hs.do(func() { v.add.OnActivate(v.add.Text()) })
	hs.do(func() {
		if v.add.Text() != "" {
			t.Errorf("the words %q are still there", v.add.Text())
		}
		v.add.write("Tidy up")
		v.add.write("  ")
	})
	hs.expect(v, "Tidy up")
	if got := hs.fake.called("AddTodo"); !slices.Equal(got, []string{"AddTodo work-todos Water the plants", "AddTodo work-todos Tidy up"}) {
		t.Errorf("added %q", got)
	}
}

func TestATodoIsPlannedByDroppingItOnADay(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	v := hs.todoView(ofGroceries)
	win.draw(t)
	drag := func(summary string) {
		hs.choose(v, summary)
		hs.run(func() { v.list.DragContent([]int{v.list.Selected()}) })
	}
	drag("Milk")
	hs.do(func() {
		month := treetest.First[*dayDrop](t, hs.c.root)
		at := widget.Point{}
		b := hs.c.side.month.Bounds()
		for y := b.Y; y < b.Y+b.H && at == (widget.Point{}); y += 4 {
			for x := b.X; x < b.X+b.W; x += 4 {
				if d, ok := hs.c.side.month.DayAt(widget.Point{X: x, Y: y}); ok && d == october(23) {
					at = widget.Point{X: x, Y: y}
				}
			}
		}
		if month.DragEnter([]string{todoMime}, at) != todoMime || month.DragEnter([]string{mediatype.Text}, at) != "" {
			t.Error("the month takes something other than a todo")
		}
		month.Drop(todoMime, nil, at)
	})
	hs.todoView(todoFilter{scope: todosUpcoming})
	win.draw(t)
	if got := hs.lines(v); !slices.Contains(got, "Milk") || got[slices.Index(got, "Milk")-1] != "# Friday, October 23, 2026" {
		t.Errorf("the days are %q", got)
	}
}

func TestATodoIsDraggedAsALink(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	v := hs.todoView(ofGroceries)
	win.draw(t)
	hs.choose(v, "Bread")
	hs.do(func() {
		d := v.list.DragContent([]int{v.list.Selected()})
		var out bytes.Buffer
		if err := d.Write(mediatype.TitledLink, &out); err != nil {
			t.Fatal(err)
		}
		links := transfer.ParseLinks(out.Bytes())
		if len(links) != 1 || links[0].Title != "Bread" {
			t.Fatalf("it is dragged as %+v", links)
		}
		if a, err := link.Parse(links[0].Address); err != nil || a.Kind != link.Todo || a.ID != hs.c.dragged.UID {
			t.Errorf("it leads to %v, %v", a, err)
		}
		if got := (&viewDrop{c: hs.c}).DragEnter(d.Mimes, widget.Point{}); got != "" {
			t.Errorf("the days take their own todo as %s", got)
		}
	})
}

func TestATodoIsDroppedAmongTheOthers(t *testing.T) {
	for _, c := range []struct {
		name string
		on   string
		// down is how far down the row it is dropped, of 4 parts.
		down  int
		inner bool
		want  []string
	}{
		{"before", "Milk", 0, false, []string{"Party", "  Cake", "  Candles", "Bread", "Milk"}},
		{"after a part", "Cake", 3, false, []string{"Party", "  Cake", "  Bread", "  Candles", "Milk"}},
		{"as a part", "Milk", 3, true, []string{"Party", "  Cake", "  Candles", "Milk", "  Bread"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			hs := newHarness(t, aList(t)).start()
			win := newFrames(t, hs, windowWidth, windowHeight)
			v := hs.todoView(ofGroceries)
			win.draw(t)
			hs.choose(v, "Bread")
			hs.do(func() {
				v.list.DragContent([]int{v.list.Selected()})
				at, ok := v.list.ItemBounds(slices.IndexFunc(v.rows, func(r todoRow) bool { return r.task.Todo.Summary == c.on }))
				if !ok {
					t.Fatalf("%q is out of view", c.on)
				}
				p := widget.Point{X: at.X + 40, Y: at.Y + 1 + c.down*(at.H-2)/4}
				if c.inner {
					p.X = at.X + at.W - 10
				}
				if v.list.DragEnter([]string{todoMime}, p) != todoMime {
					t.Error("the list does not take it")
				}
				v.list.Drop(todoMime, nil, p)
			})
			hs.expect(v, c.want...)
		})
	}
}

// A todo dropped on a part of itself stays.
func TestATodoDoesNotGoIntoItself(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	v := hs.todoView(ofGroceries)
	win.draw(t)
	hs.choose(v, "Party")
	hs.do(func() {
		v.list.DragContent([]int{v.list.Selected()})
		at, _ := v.list.ItemBounds(1)
		p := widget.Point{X: at.X + 40, Y: at.Y + at.H - 2}
		if v.list.DragEnter([]string{todoMime}, p) != "" {
			t.Error("a todo can be dropped on its own part")
		}
		v.list.Drop(todoMime, nil, p)
	})
	if got := hs.fake.called("PlaceTodo"); got != nil {
		t.Errorf("moved: %q", got)
	}
}

func TestATodoIsEditedOnItsPage(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.key(v.list, xkb.KeyReturn, 0)
	e := hs.onPage(t, v)
	hs.do(func() {
		e.title.SetText("Oat milk")
		e.planOn(october(24))
		e.clock.SetText("9:15")
		e.InterceptKey(e.title, widget.KeyEnter, 0)
	})
	hs.expect(v, "Party", "  Cake", "  Candles", "Oat milk", "Bread")
	hs.run(func() {
		if got := hs.c.words.Moment(v.rows[3].task.Todo.Planned()); got != "Sat, Oct 24, 09:15" {
			t.Errorf("due %q", got)
		}
	})
	hs.choose(v, "Oat milk")
	hs.do(func() { v.list.KeyAction(widget.KeyDelete, 0) })
	hs.expect(v, "Party", "  Cake", "  Candles", "Bread")
	hs.do(hs.said().do)
	hs.expect(v, "Party", "  Cake", "  Candles", "Oat milk", "Bread")
}

// Until the todos are read a key changes the view, where the field to add one
// would write it.
func TestTheKeyboardOfAWindowThatBeginsInTheTodosWaitsForThem(t *testing.T) {
	begin := func(t *testing.T, f *fakeCalendar, l todoLayout) *harness {
		t.Helper()
		hs := newHarnessWith(t, f, setup{memory: remembering(t, Remembered{View: todosView, Layouts: map[todoScope]todoLayout{todosToday: l}})})
		hs.Use()
		hs.Open()
		return hs
	}
	for name, l := range map[string]todoLayout{"a list": asList, "a board": asBoard} {
		t.Run(name, func(t *testing.T) {
			hs := begin(t, aWeek(t), l)
			hs.run(func() {
				hs.c.Start()
				if hs.focused != nil {
					t.Errorf("before the todos are read the keyboard is on %T", hs.focused)
				}
			})
			hs.settle()
			if _, ok := hs.focused.(*todoList); !ok {
				t.Errorf("once they are read the keyboard is on %T", hs.focused)
			}
			hs.key(hs.focused, '4', 0)
			hs.run(func() {
				if hs.c.views.kind != monthView {
					t.Errorf("the view is still %s", viewNames[hs.c.views.kind])
				}
			})
		})
	}
	t.Run("with the view changed meanwhile", func(t *testing.T) {
		hs := begin(t, aWeek(t), asList)
		hs.run(hs.c.Start)
		hs.key(nil, '4', 0)
		if _, ok := hs.focused.(*widget.MonthGrid); !ok {
			t.Errorf("the keyboard is on %T", hs.focused)
		}
	})
	t.Run("with the user elsewhere meanwhile", func(t *testing.T) {
		hs := begin(t, aWeek(t), asList)
		hs.run(func() {
			hs.c.Start()
			hs.focused = hs.c.side.month
		})
		hs.settle()
		if hs.focused != widget.Widget(hs.c.side.month) {
			t.Errorf("the keyboard went to %T", hs.focused)
		}
	})
	t.Run("without any", func(t *testing.T) {
		f := aWeek(t)
		f.todos = nil
		hs := begin(t, f, asList)
		hs.do(hs.c.Start)
		if hs.focused != widget.Widget(hs.c.views.todos.add.Entry) {
			t.Errorf("the keyboard is on %T", hs.focused)
		}
	})
}

func TestWithoutTodosTheViewSaysWhatGoesThere(t *testing.T) {
	f := aWeek(t)
	f.todos = nil
	hs := newHarness(t, f).start()
	v := hs.todoView(todoFilter{scope: todosAll})
	hs.run(func() {
		if !v.empty.Visible() || v.focus() != widget.Widget(v.add.Entry) {
			t.Error("an empty view does not lead to its field")
		}
	})
}

func TestTheTodosTurnFromListToList(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	v := hs.todoView(todoFilter{scope: todosAll})
	said := func() (title string) {
		hs.run(func() { title = hs.title })
		return title
	}
	if said() != "All Todos" {
		t.Errorf("all of them are called %q", said())
	}
	var got []string
	for range 5 {
		hs.key(nil, xkb.KeyPageDown, app.ModCtrl)
		got = append(got, said())
	}
	hs.run(func() {
		if hs.c.bar.pages.Visible() {
			t.Error("the todos have pages to turn")
		}
	})
	if want := []string{"Work", "Groceries", "Private", "Private", "Private"}; !slices.Equal(got, want) {
		t.Errorf("went on to %q, want %q", got, want)
	}
	hs.key(nil, 't', 0)
	if said() != "Today" {
		t.Errorf("T shows %q", said())
	}
	hs.do(func() { hs.c.goTo(october(23)) })
	hs.run(func() {
		if !hs.c.bar.pages.Visible() {
			t.Error("the days have none")
		}
		if hs.c.views.kind != dayView || hs.c.views.shown == view(v) {
			t.Error("a day is not shown in the view of the day")
		}
	})
}

func TestAChangeOfARepeatingTodoAsksOnceWhichTimes(t *testing.T) {
	rename := func(e *todoEditor) { e.title.SetText("Oat milk") }
	for _, tc := range []struct {
		name   string
		change func(*todoEditor)
		answer string
		call   string
	}{
		{"its text", rename, "Only This One", "ChangeTodo this Oat milk"},
		{"its text from now on", rename, "This and Later Ones", "ChangeTodo later Oat milk"},
		{"its day", func(e *todoEditor) { e.planOn(october(24)) }, "All of Them", "ChangeTodo all Milk"},
		{"how it repeats", func(e *todoEditor) { e.todo.Rule = "FREQ=DAILY" }, "This and Later Ones", "ChangeTodo later Milk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := aList(t)
			f.todos[3].Todo.Rule = "FREQ=WEEKLY"
			hs := newHarness(t, f).start()
			v := hs.todoView(ofGroceries)
			hs.choose(v, "Milk")
			hs.key(v.list, xkb.KeyReturn, 0)
			e := hs.onPage(t, v)
			hs.do(func() {
				tc.change(e)
				e.save()
			})
			if len(f.called("ChangeTodo")) != 0 || len(hs.popovers) != 1 {
				t.Fatalf("changed %q before the answer", f.called("ChangeTodo"))
			}
			hs.press(t, hs.popover(t).Content, tc.answer)
			if got := f.called("ChangeTodo"); !slices.Equal(got, []string{tc.call}) || len(hs.popovers) != 1 {
				t.Errorf("asked for %q, want %q", got, tc.call)
			}
		})
	}
}

func TestARepeatingTodoThatIsNotAgreedToIsOfferedAgain(t *testing.T) {
	f := aList(t)
	f.todos[3].Todo.Rule = "FREQ=WEEKLY"
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.key(v.list, xkb.KeyReturn, 0)
	e := hs.onPage(t, v)
	hs.do(func() {
		e.title.SetText("Oat milk")
		v.page.close()
	})
	hs.elsewhere(t)
	hs.expect(v, "Party", "  Cake", "  Candles", "Milk", "Bread")
	if o := hs.said(); o.text != "Todo not changed" || o.label != "Edit" {
		t.Fatalf("says %+v", o)
	}
	hs.do(hs.said().do)
	if got := treetest.First[*todoEditor](t, hs.popover(t).Content).title.Text(); got != "Oat milk" {
		t.Errorf("the editor has %q", got)
	}
}

func TestCheckingOffARepeatingTodoAsksNothing(t *testing.T) {
	f := aList(t)
	f.todos[3].Todo.Rule = "FREQ=WEEKLY"
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.do(func() { v.list.KeyAction(widget.KeySpace, 0) })
	if len(hs.popovers) != 0 || len(f.called("SetDone")) != 1 {
		t.Errorf("asked %d times, %q", len(hs.popovers), f.called("SetDone"))
	}
}

// Of the rows of the sidebar only a calendar has a check. A list of nothing
// but todos is put on the calendar from its own view.
func TestAListIsPutOnTheCalendarFromItsView(t *testing.T) {
	f := aList(t)
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.run(func() {
		for _, c := range treetest.All[*widget.CheckButton](hs.c.side.root) {
			if widget.Describe(c).Name == "Groceries" {
				t.Error("the row of a list has a check")
			}
		}
		if !v.shown.Visible() || !v.shown.Checked() {
			t.Error("the list does not say that it is on the calendar")
		}
	})
	hs.do(v.shown.Toggle)
	if slices.Contains(f.shown(), "Groceries") {
		t.Error("the service still shows it")
	}
	for _, other := range []todoFilter{{scope: todosAll}, {scope: todosOf, list: localCalendar}} {
		hs.todoView(other)
		hs.run(func() {
			if v.shown.Visible() {
				t.Errorf("%+v is of more than one list of todos", other)
			}
		})
	}
}
