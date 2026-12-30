package client

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// trying is a note with items to do, the caret at the end of the second.
func trying(t *testing.T, s setup) (*harness, *widget.Router) {
	t.Helper()
	hs := newHarness(t, func(s *served) { s.written(t, "trip.md", "# Trip\n\n- [x] Pack on Friday\n- [ ] Buy tickets\n", 0) }, s)
	r := &widget.Router{Root: hs.c.Root()}
	hs.lay(windowWidth, windowHeight)
	hs.Do(func() {
		text := hs.c.page.note.Text
		if err := r.SetFocus(text); err != nil {
			t.Fatal(err)
		}
		text.SetCaret(len([]rune(text.Text())))
	})
	return hs, r
}

func open(t *testing.T, s *service.Service) []calendarapi.Task {
	t.Helper()
	tasks, err := s.OpenTodos(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	return tasks
}

func TestAnItemWithADateIsOfferedAsATodo(t *testing.T) {
	calendar := calendartest.New(t, now, calendartest.Silent{})
	hs, _ := trying(t, setup{calendar: calendar})
	hs.types(" soon")
	if len(hs.surface.Shown) != 0 {
		t.Fatal("an item without a date is offered")
	}
	hs.types(" on Friday")
	if len(hs.surface.Shown) != 1 || len(open(t, calendar)) != 0 {
		t.Fatalf("%d offers and %d todos, want an offer alone", len(hs.surface.Shown), len(open(t, calendar)))
	}
	hs.Do(func() { hs.c.page.note.Text.TrapTab(widget.FocusForward) })
	hs.Settle()
	tasks := open(t, calendar)
	if len(tasks) != 1 {
		t.Fatalf("there are %d todos", len(tasks))
	}
	got := tasks[0].Todo
	if want := calendarapi.DayOf(now.AddDate(0, 0, 3)); got.Summary != "Buy tickets soon" || got.Due != want || got.URL != "lys:note/trip.md" {
		t.Errorf("the todo is %+v, want one due %+v that links to the note", got, want)
	}
	linked := "- [ ] [Buy tickets soon on Friday](lys:todo/" + tasks[0].UID + ")\n"
	text := func() (out string) {
		hs.Run(func() { out = hs.c.page.note.Text.Document().Markdown() })
		return out
	}
	if !strings.HasSuffix(text(), linked) {
		t.Errorf("the note holds %q, want it to end %q", text(), linked)
	}
	said := hs.Said()
	if said.Text != locale.T().Get("notes-todo-added") {
		t.Errorf("it says %q", said.Text)
	}
	hs.Do(said.Do)
	hs.Settle()
	if n := len(open(t, calendar)); n != 0 || !strings.HasSuffix(text(), "- [ ] Buy tickets soon on Friday\n") {
		t.Errorf("undone there are %d todos and the note holds %q", n, text())
	}
}

func TestAnItemRemindsAsNewTodosDo(t *testing.T) {
	for _, c := range []struct {
		is   config.CalendarReminder
		want []calendarapi.Alarm
	}{
		{config.CalendarReminderNone, nil},
		{config.CalendarReminder1Hour, []calendarapi.Alarm{{Seconds: -3600}}},
	} {
		t.Run(string(c.is), func(t *testing.T) {
			settings := config.DefaultsCalendar()
			settings.TodoReminder = c.is
			calendar := calendartest.NewWith(t, now, calendartest.Silent{}, settings)
			hs, _ := trying(t, setup{calendar: calendar})
			hs.types(" on Friday at 5pm")
			hs.Do(func() { hs.c.page.note.AddTodo() })
			hs.Settle()
			if tasks := open(t, calendar); len(tasks) != 1 || !slices.Equal(tasks[0].Todo.Alarms, c.want) {
				t.Errorf("the todos are %+v, want one that reminds %+v", tasks, c.want)
			}
		})
	}
}

func TestAnItemIsOfferedOnce(t *testing.T) {
	hs, r := trying(t, setup{calendar: calendartest.New(t, now, calendartest.Silent{})})
	hs.types(" on Friday")
	hs.Do(func() { hs.c.page.note.Text.TakeKey(xkb.KeyEscape, 0) })
	if len(hs.surface.Shown) != 0 {
		t.Fatal("Escape leaves the offer")
	}
	hs.types("!")
	hs.Do(func() { hs.c.page.note.Text.TakeKey(xkb.KeyEscape, 0) })
	hs.Do(func() { r.KeyAction(widget.KeyBackspace, 0) })
	hs.types("!")
	if n := len(hs.surface.Shown); n != 0 {
		t.Errorf("the same words are offered again, %d times", n)
	}
}

func TestATodoIsAddedByTheKey(t *testing.T) {
	calendar := calendartest.New(t, now, calendartest.Silent{})
	hs, _ := trying(t, setup{calendar: calendar})
	hs.Do(hs.c.focusNote)
	press := func() {
		hs.key('t', app.ModCtrl|app.ModShift)
		hs.Settle()
	}
	press()
	hs.types(" at 5pm")
	hs.Do(func() { hs.c.page.note.Text.SetCaret(8) })
	press()
	if n := len(open(t, calendar)); n != 0 {
		t.Errorf("an item that is done became %d todos", n)
	}
	hs.Do(func() { hs.c.page.more.OnClick() })
	listed := func() bool {
		return slices.ContainsFunc(hs.surface.Menu, func(i widget.MenuItem) bool { return i.Label == locale.T().Get("notes-add-todo") })
	}
	if listed() {
		t.Error("the menu has it for an item that is done")
	}
	hs.Do(func() { hs.c.page.note.Text.SetCaret(len("Trip\nPack on Friday\nBuy")) })
	press()
	press()
	if n := len(open(t, calendar)); n != 1 {
		t.Errorf("there are %d todos, want the one of the item", n)
	}
}

func TestWithoutACalendarNothingIsOffered(t *testing.T) {
	hs, _ := trying(t, setup{})
	hs.types(" on Friday")
	if len(hs.surface.Shown) != 0 || hs.c.page.note.Dated() {
		t.Error("a todo is offered")
	}
}

type noCalendar struct{ *service.Service }

func (noCalendar) AddTodo(context.Context, calendarapi.Place, calendarapi.Todo, calendarapi.Remind) (calendarapi.Changed, error) {
	return calendarapi.Changed{}, errors.New("away")
}

func TestATodoThatIsNotAddedIsSaidSo(t *testing.T) {
	hs, _ := trying(t, setup{calendar: noCalendar{}})
	hs.types(" on Friday")
	hs.Do(func() { hs.c.page.note.AddTodo() })
	hs.Settle()
	want := locale.T().Get("notes-todo-not-added")
	if !slices.Contains(treetest.Labels(hs.c.page.root), want) {
		t.Errorf("the note does not say %q", want)
	}
	hs.Run(func() {
		hs.c.page.note.Text.LinkBlock(func(b richtext.Block) bool {
			for _, s := range b.Spans {
				if !s.Style.Link.IsZero() {
					t.Errorf("%q is linked", s.Text)
				}
			}
			return false
		}, richtext.Link{})
	})
}
