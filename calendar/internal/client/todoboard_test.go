package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
)

// board shows the todos of f on the board, by g.
func (hs *harness) board(f todoFilter, g grouping) *todos {
	hs.t.Helper()
	v := hs.todoView(f)
	hs.do(func() { v.layOut(asBoard) })
	hs.group(v, g)
	return v
}

// cards are the columns of the board, each with its cards.
func (hs *harness) cards(v *todos) (out []string) {
	hs.t.Helper()
	hs.run(func() {
		for _, col := range v.board.columns {
			names := []string{}
			for _, r := range col.list.rows {
				if r.kind == todoLine {
					names = append(names, r.task.Todo.Summary)
				}
			}
			out = append(out, col.list.group.title(hs.c)+" "+col.count.Text()+": "+strings.Join(names, ", "))
		}
	})
	return out
}

func (hs *harness) expectCards(v *todos, want ...string) {
	hs.t.Helper()
	if got := hs.cards(v); !slices.Equal(got, want) {
		hs.t.Errorf("the board is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func (v *todos) column(g todoGroup) *todoList {
	return v.board.columns[slices.IndexFunc(v.board.columns, func(c *column) bool { return c.list.group == g })].list
}

func (hs *harness) chooseCard(v *todos, summary string) (l *todoList) {
	hs.t.Helper()
	hs.do(func() {
		for _, of := range v.lists() {
			if at := slices.IndexFunc(of.rows, func(r todoRow) bool { return r.task.Todo.Summary == summary }); at >= 0 {
				of.Select(at)
				l = of
			}
		}
	})
	if l == nil {
		hs.t.Fatalf("no card %q", summary)
	}
	return l
}

func TestTheBoardHasAColumnForEachGroup(t *testing.T) {
	for _, c := range []struct {
		name  string
		scope todoFilter
		by    grouping
		want  []string
	}{
		{"by list", todoFilter{scope: todosAll}, byList, []string{
			"Work 4: Send the invoice, Call the printer, Renew the domain, Prepare the release", "Groceries 2: Milk, Bread", "Private 1: Read a book",
		}},
		{"by day", todoFilter{scope: todosAll}, byDay, []string{
			"Overdue 1: Renew the domain", "Today 1: Send the invoice", "Tomorrow 2: Bread, Call the printer", "This Week 1: Prepare the release", "Later 0: ",
			"No day 2: Milk, Read a book",
		}},
		{"by priority", todoFilter{scope: todosAll}, byPriority, []string{
			"High priority 1: Renew the domain", "Medium priority 0: ", "Low priority 0: ",
			"No priority 6: Send the invoice, Call the printer, Prepare the release, Milk, Bread, Read a book",
		}},
		{"of a list", ofGroceries, byDay, []string{"Today 0: ", "Tomorrow 1: Bread", "This Week 0: ", "Later 0: ", "No day 1: Milk", "Done 1: Order the cake"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			hs := newHarness(t, busy(aWeek(t))).start()
			hs.expectCards(hs.board(c.scope, c.by), c.want...)
		})
	}
}

// drop drags the card called summary to the middle of the column of g, or to
// the top of the card called on.
func (hs *harness) drop(v *todos, summary string, g todoGroup, on string) (took bool) {
	hs.t.Helper()
	from := hs.chooseCard(v, summary)
	hs.do(func() {
		from.DragContent([]int{from.Selected()})
		to := v.column(g)
		b := to.Bounds()
		p := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
		if at := slices.IndexFunc(to.rows, func(r todoRow) bool { return r.task.Todo.Summary == on }); at >= 0 {
			over, _ := to.ItemBounds(at)
			p.Y = over.Y + 1
		}
		took = to.DragEnter([]string{todoMime}, p) == todoMime
		if took != (to.drop != nil) {
			hs.t.Error("it does not show where the card lands")
		}
		to.Drop(todoMime, nil, p)
		if to.drop != nil {
			hs.t.Error("the place is still marked")
		}
	})
	return took
}

func TestACardSaysWhatItsColumnDoes(t *testing.T) {
	for _, c := range []struct {
		name string
		by   grouping
		to   todoGroup
		on   string
		took bool
		want func(calendarapi.Task) bool
	}{
		{"a day", byDay, dayGroup{october(22)}, "", true, func(t calendarapi.Task) bool { return t.Todo.Due == onDay(22) }},
		{"a day, on another card", byDay, dayGroup{october(22)}, "Bread", true, func(t calendarapi.Task) bool { return t.Todo.Due == onDay(22) }},
		{"no day", byDay, spanNever, "", true, func(t calendarapi.Task) bool { return t.Todo.Due.IsZero() }},
		{"the days that went by", byDay, spanLate, "", false, func(t calendarapi.Task) bool { return t.Todo.Due == onDay(21) }},
		{"its own", byDay, dayGroup{october(21)}, "", false, func(t calendarapi.Task) bool { return t.Todo.Due == onDay(21) }},
		{"a priority", byPriority, levelGroup{todofield.Medium}, "", true, func(t calendarapi.Task) bool { return todofield.LevelOf(t.Todo.Priority) == todofield.Medium }},
		{"a list", byList, listGroup{groceries}, "", true, func(t calendarapi.Task) bool { return t.List == groceries }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := busy(aWeek(t))
			hs := newHarness(t, f).start()
			win := newFrames(t, hs, 1900, windowHeight)
			v := hs.board(todoFilter{scope: todosAll}, c.by)
			win.draw(t)
			invoice := f.todos[0].Key
			if took := hs.drop(v, "Send the invoice", c.to, c.on); took != c.took {
				t.Errorf("the column takes it: %t", took)
			}
			at, err := f.task(invoice)
			if err != nil || !c.want(f.todos[at]) {
				t.Errorf("it is %+v, %v", f.todos[at], err)
			}
		})
	}
}

// A column without cards shows where the one over it lands.
func TestACardOverAnEmptyColumnShowsWhereItLands(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, busy(aWeek(t))).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	v := hs.board(todoFilter{scope: todosAll}, byPriority)
	win.draw(t)
	from := hs.chooseCard(v, "Renew the domain")
	hs.do(func() {
		from.DragContent([]int{from.Selected()})
		to := v.column(levelGroup{todofield.Medium})
		b := to.Bounds()
		if len(to.rows) != 0 || to.DragEnter([]string{todoMime}, widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}) != todoMime {
			t.Fatalf("a column with %d cards does not take it", len(to.rows))
		}
		slot := to.drop.frame
		if slot.Empty() || slot != slot.Intersect(b) || slot.Y != b.Y || slot.H >= b.H {
			t.Errorf("it lands at %+v of %+v", slot, b)
		}
	})
	win.draw(t)
	win.shot(t, "todos-board-landing")
}

// By list, a card lands before the one it is dropped on.
func TestACardLandsAmongThoseOfAList(t *testing.T) {
	hs := newHarness(t, busy(aWeek(t))).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	v := hs.board(todoFilter{scope: todosAll}, byList)
	win.draw(t)
	hs.drop(v, "Send the invoice", listGroup{groceries}, "Bread")
	if got := hs.cards(v)[1]; got != "Groceries 3: Milk, Send the invoice, Bread" {
		t.Errorf("the column is %q", got)
	}
}

func TestACardDroppedOnTheDoneIsCheckedOff(t *testing.T) {
	f := busy(aWeek(t))
	hs := newHarness(t, f).start()
	win := newFrames(t, hs, 1900, windowHeight)
	v := hs.board(ofGroceries, byDay)
	win.draw(t)
	hs.drop(v, "Milk", doneGroup{}, "")
	if at := slices.IndexFunc(f.todos, func(t calendarapi.Task) bool { return t.Todo.Summary == "Milk" }); f.todos[at].Done == 0 {
		t.Error("it is open")
	}
}

func TestTheKeysOfTheBoard(t *testing.T) {
	f := busy(aWeek(t))
	hs := newHarness(t, f).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	v := hs.todoView(todoFilter{scope: todosAll})
	hs.key(v.list, 'v', 0)
	hs.group(v, byDay)
	win.draw(t)
	l := hs.chooseCard(v, "Send the invoice")
	press := func(a widget.KeyAction, mods widget.Mods) {
		hs.do(func() { l.KeyAction(a, mods) })
		hs.run(func() {
			if on, ok := hs.focused.(*todoList); ok {
				l = on
			}
		})
	}
	press(widget.KeyRight, 0)
	hs.run(func() {
		if r, ok := l.chosenRow(); !ok || r.task.Todo.Summary != "Bread" {
			t.Errorf("Right goes on to %q", r.task.Todo.Summary)
		}
		if v.column(dayGroup{october(21)}).Selected() >= 0 {
			t.Error("two cards are chosen")
		}
	})
	press(widget.KeyLeft, 0)
	press(widget.KeyRight, widget.ModAlt)
	if at, _ := f.task(f.todos[0].Key); f.todos[at].Todo.Due != onDay(22) {
		t.Errorf("Alt+Right has it be due %+v", f.todos[at].Todo.Due)
	}
	hs.key(l, xkb.Keysym('v'), 0)
	hs.run(func() {
		if v.layout() != asList || !v.scroll.Visible() || v.board.root.Visible() {
			t.Error("the list is not back")
		}
	})
}

func TestTheLayoutOfEachViewIsRemembered(t *testing.T) {
	hs := newHarness(t, busy(aWeek(t))).start()
	v := hs.board(todoFilter{scope: todosAll}, byList)
	hs.todoView(ofGroceries)
	hs.run(func() {
		if v.layout() != asList {
			t.Error("another view is a board too")
		}
	})
	hs.do(hs.c.Close)
	kept, err := hs.memory.Recall()
	if err != nil || kept.Layouts[todosAll] != asBoard || len(kept.Layouts) != 1 {
		t.Errorf("remembers %v, %v", kept.Layouts, err)
	}
}

func TestATodoIsAddedInAColumn(t *testing.T) {
	f := busy(aWeek(t))
	hs := newHarness(t, f).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	v := hs.board(todoFilter{scope: todosAll}, byDay)
	win.draw(t)
	hs.do(func() { v.addTo(dayGroup{october(22)}) })
	win.draw(t)
	hs.run(func() {
		if hs.focused != widget.Widget(v.inline.Entry) {
			t.Errorf("the keyboard is on %T", hs.focused)
		}
	})
	hs.do(func() { v.inline.write("Eggs !high") })
	if got := hs.cards(v)[2]; got != "Tomorrow 3: Eggs, Bread, Call the printer" {
		t.Errorf("the column is %q", got)
	}
}

// The board and the field with what it understood, to be looked at.
func TestTheBoardLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		for _, by := range []grouping{byDay, byList} {
			t.Run(l.name+" "+groupingNames[by], func(t *testing.T) {
				f := busy(aWeek(t))
				f.todo(workTodos, "Print the notes", partOf("release"), func(t *calendarapi.Task) { t.Done = 1 })
				hs := newHarnessWith(t, f, setup{style: l.style}).start()
				win := newFrames(t, hs, 1240, windowHeight)
				v := hs.board(todoFilter{scope: todosAll}, by)
				hs.chooseCard(v, "Send the invoice")
				hs.do(func() { v.add.SetText("Call Ana tomorrow 9:00 !high #work") })
				win.draw(t)
				win.shot(t, "todos-board-"+groupingNames[by]+"-"+l.name)
				hs.run(func() {
					if hs.c.bar.layouts.Active() != int(asBoard) {
						t.Error("the switch does not say that it is a board")
					}
					for _, col := range v.board.columns {
						for i := range col.list.rows {
							at, ok := col.list.ItemBounds(i)
							if in := col.list.Bounds(); ok && (at.X < in.X || at.X+at.W > in.X+in.W) {
								t.Errorf("a card of %s lies at %+v outside of %+v", col.list.group.title(hs.c), at, in)
							}
						}
					}
				})
			})
		}
	}
}
