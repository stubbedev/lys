package bar

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
)

func todosContext(t *testing.T, todos []calendarapi.Task) ModuleContext {
	t.Helper()
	source := &calendarEvents{events: callAndReview(), todos: todos, ticks: make(chan struct{})}
	_, store := agendaOf(t, source)
	ctx := calendarContext(t, store)
	ctx.Clock = fakeWallAt(march10)
	ctx.CalendarWindow = &fakeCalendarWindow{asked: make(chan calendarapi.Key, 1)}
	ctx.CalendarTodos = &fakeCalendarTodos{calls: make(chan doneCall, 1), added: make(chan addCall, 1)}
	return ctx
}

func TestTheTodosModuleCountsWhatIsDueToday(t *testing.T) {
	later := []calendarapi.Task{todoAt(4, "Bread", dayOfMarch(11)), todoAt(5, "Read a book", calendarapi.Moment{})}
	for name, c := range map[string]struct {
		todos        []calendarapi.Task
		hides        bool
		label, about string
		visible      bool
	}{
		"some due":       {marchTodos(), true, "3 (1)", "One overdue · 2 for today", true},
		"none due":       {later, true, "0", "Nothing to do today", false},
		"none due, kept": {later, false, "0", "Nothing to do today", true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := todosContext(t, c.todos)
			ctx.Config.Todos.HideWhenZero = c.hides
			ctx.Config.Todos.Format = "{{ count }}{% if late %} ({{ late }}){% endif %}"
			module, err := createOnHeadlessLoop(config.ModuleTodos, ctx)
			if err != nil {
				t.Fatal(err)
			}
			m := module.(*todosModule)
			row := widget.NewBox(widget.Row, 0, 0)
			doOnLoopOf(ctx, func() { m.setChrome(row) })
			waitHeadless(t, ctx.loop, "the count", func() bool { return m.btn.Text() == c.label && row.Visible() == c.visible })
			doOnLoopOf(ctx, func() {
				if got := m.btn.Detail(); got != c.about {
					t.Errorf("it says %q, want %q", got, c.about)
				}
			})
		})
	}
}

func TestTheTodosModuleNeedsTheCalendars(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	if _, err := newTodos(ctx); err == nil {
		t.Error("a module without calendars was made")
	}
}

func words(root widget.Widget) string { return strings.Join(treetest.Labels(root), "|") }

func openTodos(t *testing.T, todos []calendarapi.Task) (ModuleContext, *todosView) {
	t.Helper()
	ctx := todosContext(t, todos)
	v := openView(t, ctx, todosDropdown).(*todosView)
	waitHeadless(t, ctx.loop, "the todos", func() bool {
		v.refresh()
		return len(ctx.Calendar.Todos().Open) == len(todos)
	})
	return ctx, v
}

func TestTheTodosDropdownListsThemByWhenTheyAreFor(t *testing.T) {
	ctx, v := openTodos(t, marchTodos())
	doOnLoopOf(ctx, func() {
		var groups []string
		for _, g := range v.groups.Children() {
			groups = append(groups, treetest.Labels(g)[0])
		}
		if want := []string{"Overdue", "Today", "Coming up", "Any time"}; !slices.Equal(groups, want) {
			t.Errorf("the groups are %q, want %q", groups, want)
		}
		if got := words(v.groups); !strings.Contains(got, "Send the invoice|Call the printer|17:30|Coming up|Bread|Tomorrow|Any time|Read a book") {
			t.Errorf("the todos are %q", got)
		}
	})
}

func TestATodoCheckedOffInTheTodosDropdownStaysUntilItCloses(t *testing.T) {
	ctx, v := openTodos(t, marchTodos())
	doOnLoopOf(ctx, func() { treetest.All[*widget.CheckButton](v.groups)[0].OnChanged(true) })
	if got := <-ctx.CalendarTodos.(*fakeCalendarTodos).calls; got.key.Entry != 2 || !got.done {
		t.Errorf("checked off %+v, want the overdue one", got)
	}
	doOnLoopOf(ctx, func() {
		v.refresh()
		if !strings.Contains(words(v.groups), "Renew the domain") {
			t.Error("it went at once")
		}
	})
}

// A todo that repeats comes back under its key for the next time, which is
// checked off apart from the one before.
func TestTheNextTimeOfACheckedOffTodoIsCheckedOffToo(t *testing.T) {
	ctx := todosContext(t, nil)
	rows := newCalendarRows(ctx, nil, 12, nil)
	calls := ctx.CalendarTodos.(*fakeCalendarTodos).calls
	first, next := todoAt(4, "Bread", dayOfMarch(10)), todoAt(4, "Bread", dayOfMarch(11))
	for _, task := range []calendarapi.Task{first, next} {
		doOnLoopOf(ctx, func() { rows.check(task, widget.NewBox(widget.Row, 0, 0), widget.NewCheckButton(false), true) })
		if got := waittest.For(t, calls, "the write"); got.key != task.Key || !got.done {
			t.Errorf("checked off %+v, want %v", got, task.Key)
		}
	}
	doOnLoopOf(ctx, func() {
		if kept := rows.kept(nil); len(kept) != 2 {
			t.Errorf("%d of the two times stay listed", len(kept))
		}
	})
}

func TestTheTodosDropdownAddsForToday(t *testing.T) {
	ctx, v := openTodos(t, marchTodos())
	doOnLoopOf(ctx, func() {
		v.add.field.SetText("Water the plants")
		v.add.add()
	})
	if got := <-ctx.CalendarTodos.(*fakeCalendarTodos).added; got.t.Summary != "Water the plants" || got.t.Due != dayOfMarch(10) || got.r != calendarapi.RemindUsually {
		t.Errorf("added %+v, want it for today with the usual reminders", got)
	}
}

func TestALongGroupEndsInTheWayToTheRest(t *testing.T) {
	var many []calendarapi.Task
	for i := range int64(maxDayRows + 3) {
		many = append(many, todoAt(i+1, "Todo", calendarapi.Moment{}))
	}
	ctx, v := openTodos(t, many)
	doOnLoopOf(ctx, func() {
		if got := len(treetest.All[*widget.CheckButton](v.groups)); got != maxDayRows {
			t.Errorf("%d rows, want %d", got, maxDayRows)
		}
		treetest.WithClass(v.groups, "todos-more")[0].(*widget.Button).OnClick()
	})
	if got := <-ctx.CalendarWindow.(*fakeCalendarWindow).asked; got.Entry != maxDayRows+1 {
		t.Errorf("it opened %d, want the first that is not listed", got.Entry)
	}
}

func TestWithoutTodosTheDropdownSaysSo(t *testing.T) {
	ctx := todosContext(t, nil)
	v := openView(t, ctx, todosDropdown).(*todosView)
	doOnLoopOf(ctx, func() {
		if got := v.pages.Visible(); got != noTodosPage || !strings.Contains(words(v), shelllocale.T("dropdown-todos-empty-title")) {
			t.Errorf("it shows %q: %q", got, words(v))
		}
	})
}

func TestTheTodosDropdownLaysOut(t *testing.T) {
	for name, appearance := range map[string]config.Appearance{"dark": config.AppearanceDark, "light": config.AppearanceLight} {
		t.Run(name, func(t *testing.T) {
			ctx := pictured(t, appearance)
			f := drawnDropdown(t, ctx, render.FractionalDenom, config.DropdownTodos, todosDropdown, asItOpens)
			doOnLoopOf(ctx, func() {
				v := f.view.(*todosView)
				card := f.content.(widget.Boundser).Bounds()
				for _, l := range []widget.Boundser{v.groups, v.add} {
					if b := l.Bounds(); b.Empty() || b.Intersect(card) != b {
						t.Errorf("a part lies at %+v in %+v", b, card)
					}
				}
			})
			f.kept(t, "shell-todos-"+name)
		})
	}
}
