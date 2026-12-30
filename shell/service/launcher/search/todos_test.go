package search

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/undoing/undoingtest"
)

// todosNow is a Thursday.
var todosNow = time.Date(2027, 3, 11, 10, 0, 0, 0, time.UTC)

func clockOf(t time.Time) func() time.Time { return func() time.Time { return t } }

// fakeTodos keeps todos and lists, and fails with err.
type fakeTodos struct {
	agenda.Todos
	added   []calendarapi.Todo
	places  []calendarapi.Place
	reminds []calendarapi.Remind
	done    []calendarapi.Key
	deleted []calendarapi.Key
	shown   []calendarapi.Key
	offers  undoingtest.Offers
	undone  []calendarapi.Token
	err     error
}

func (f *fakeTodos) OpenTodos(context.Context, calendarapi.CalendarID) ([]calendarapi.Task, error) {
	return slices.Clone(f.Open), f.err
}

func (f *fakeTodos) AddTodo(_ context.Context, at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error) {
	f.added, f.places, f.reminds = append(f.added, t), append(f.places, at), append(f.reminds, r)
	return calendarapi.Changed{Undo: "added"}, f.err
}

func (f *fakeTodos) SetDone(_ context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error) {
	if done {
		f.done = append(f.done, keys...)
	}
	return "done", f.err
}

func (f *fakeTodos) DeleteTodos(_ context.Context, keys []calendarapi.Key, _ calendarapi.Reach) (calendarapi.Token, error) {
	f.deleted = append(f.deleted, keys...)
	return "deleted", f.err
}

func (f *fakeTodos) Undo(_ context.Context, token calendarapi.Token) (calendarapi.Token, error) {
	f.undone = append(f.undone, token)
	return "", nil
}

func (f *fakeTodos) ShowTodo(_ context.Context, k calendarapi.Key) error {
	f.shown = append(f.shown, k)
	return f.err
}

// plainWords say things as they are kept.
type plainWords struct{}

func (plainWords) Moment(at calendarapi.Moment) string {
	if at.Kind == calendarapi.Day {
		return at.In(time.UTC).Format("Jan 2")
	}
	return at.In(time.UTC).Format("Jan 2 15:04")
}

func (plainWords) Rule(rule string) string { return rule }

func (plainWords) Priority(priority int64) string {
	return "priority " + strconv.FormatInt(priority, 10)
}

func (f *fakeTodos) deps() TodoDeps {
	return TodoDeps{Store: f, Windows: f, Words: plainWords{}, Known: func() agenda.Todos { return f.Todos }, Reader: quickadd.For("en")}
}

func listOf(id calendarapi.CalendarID, name string) calendarapi.Calendar {
	return calendarapi.Calendar{ID: id, Look: calendarapi.Look{Name: name}}
}

func dayTodo(entry int64, name string, list calendarapi.CalendarID, day int) calendarapi.Task {
	t := calendarapi.Task{Key: calendarapi.Key{Entry: entry}, List: list, Todo: calendarapi.Todo{Summary: name}}
	if day != 0 {
		t.Todo.Due = calendarapi.DayOf(time.Date(2027, 3, day, 0, 0, 0, 0, time.UTC))
	}
	return t
}

func someTodos() *fakeTodos {
	return &fakeTodos{
		Lists: []calendarapi.Calendar{listOf("home", "Home"), listOf("work", "Work")},
		Open: []calendarapi.Task{
			dayTodo(1, "Water the plants", "home", 0), dayTodo(2, "Book the train", "work", 12),
			dayTodo(3, "Pay the rent", "home", 9), dayTodo(4, "Buy milk", "home", 11),
		},
	}
}

func TestATodoIsAddedAsItsWordsSay(t *testing.T) {
	at := func(day, hour int) calendarapi.Moment {
		return calendarapi.At(time.Date(2027, 3, day, hour, 0, 0, 0, time.UTC))
	}
	for query, want := range map[string]struct {
		said  string
		todo  calendarapi.Todo
		place calendarapi.Place
	}{
		"todo call the bank":                    {"call the bank", calendarapi.Todo{Summary: "call the bank"}, calendarapi.Place{}},
		"Todo call Ana tomorrow 9:00 !!! #work": {"call Ana · Mar 12 09:00 · priority 1 · Work", calendarapi.Todo{Summary: "call Ana", Due: at(12, 9), Priority: 1}, calendarapi.Place{List: "work", After: 2}},
		"todo tax every year #paper":            {"tax · Mar 11 · FREQ=YEARLY · paper", calendarapi.Todo{Summary: "tax", Rule: "FREQ=YEARLY", Categories: []string{"paper"}}, calendarapi.Place{}},
	} {
		f := someTodos()
		a := NewTodoAnswer(f.deps(), f.offers.Offer, clockOf(todosNow))
		rows := a.Answer(query)
		if len(rows) != 1 {
			t.Errorf("%q: rows %q", query, answerTitles(rows))
			continue
		}
		if rows[0].Subtitle != want.said {
			t.Errorf("%q reads %q, want %q", query, rows[0].Subtitle, want.said)
		}
		closes(t, a.Actions(rows[0])[0].Run(t.Context()))
		if len(f.added) != 1 {
			t.Fatalf("%q added %+v", query, f.added)
		}
		if f.reminds[0] != calendarapi.RemindUsually {
			t.Errorf("%q reminds %v, want as usual", query, f.reminds[0])
		}
		got := f.added[0]
		if got.Summary != want.todo.Summary || got.Priority != want.todo.Priority || !slices.Equal(got.Categories, want.todo.Categories) || f.places[0] != want.place {
			t.Errorf("%q added %+v at %+v, want %+v at %+v", query, got, f.places[0], want.todo, want.place)
		}
		if want.todo.Rule == "" && got.Due != want.todo.Due {
			t.Errorf("%q is due %v, want %v", query, got.Due, want.todo.Due)
		}
	}
}

func TestWhatIsNoTodoAddsNothing(t *testing.T) {
	f := someTodos()
	a := NewTodoAnswer(f.deps(), f.offers.Offer, clockOf(todosNow))
	for _, q := range []string{"todo", "todo ", "todos milk", "to do milk", "todo tomorrow", "milk"} {
		if rows := a.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
	f.Lists = []calendarapi.Calendar{{ID: "shared", ReadOnly: true}}
	if rows := a.Answer("todo milk"); rows != nil {
		t.Errorf("with no list to add to it answers %q", answerTitles(rows))
	}
}

func TestATodoThatCannotBeAddedSaysSo(t *testing.T) {
	f := someTodos()
	f.err = errors.New("no calendar")
	a := NewTodoAnswer(f.deps(), f.offers.Offer, clockOf(todosNow))
	o, ok := a.Actions(a.Answer("todo milk")[0])[0].Run(t.Context()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-todo-not-added") || !errors.Is(o.Err, f.err) {
		t.Errorf("ended as %#v", o)
	}
}

func todoRowsOf(t *testing.T, f *fakeTodos) (*Todos, []Entry) {
	t.Helper()
	l := NewTodos(f.deps(), f.offers.Offer, clockOf(todosNow), unlisted(t))
	return l, loaded(t, l)
}

func TestTheOpenTodosAreListedByTheirDay(t *testing.T) {
	f := someTodos()
	f.Open[1].Todo.Location = "Main Station"
	_, rows := todoRowsOf(t, f)
	var got []string
	for _, r := range rows {
		got = append(got, i18n.Detail(r.Title, r.Alert, r.Subtitle))
	}
	late := shelllocale.T("dropdown-calendar-late")
	want := []string{shelllocale.T("launcher-todo-add"), "Pay the rent · " + late + " · Mar 9 · Home", "Buy milk · Mar 11 · Home", "Book the train · Mar 12 · Work", "Water the plants · Home"}
	if !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
	s := &sink{}
	e := start(t, s, nil, NewTodos(f.deps(), f.offers.Offer, clockOf(todosNow), unlisted(t)))
	e.SetQuery("main station", 1)
	until(t, s, "#"+SectionTodos.Title(), "Book the train")
}

func TestATodoSaysWhatItHas(t *testing.T) {
	f := someTodos()
	f.Lists[1].Look.Color = "#3584e4"
	train := &f.Open[1]
	train.UID, train.Parts, train.PartsDone = "train", 3, 1
	train.Todo.Location, train.Todo.Description, train.Todo.Priority, train.Todo.Categories = "Main Station", "Window seat", 1, []string{"trip", "berlin"}
	seat, elsewhere, late := dayTodo(5, "Choose a seat", "work", 0), dayTodo(6, "Not of the train", "home", 0), dayTodo(7, "Renew the pass", "work", 9)
	seat.Parent, elsewhere.Parent, late.Parent, late.Todo.Rule = "train", "train", "train", "FREQ=YEARLY"
	f.Open = append(f.Open, seat, elsewhere, late)
	_, rows := todoRowsOf(t, f)
	const blue render.Color = 0xff3584e4
	fact := func(label, value string) launcher.PreviewFact {
		return launcher.PreviewFact{Label: shelllocale.T(label), Value: value}
	}
	work := fact("launcher-todo-fact-list", "Work")
	work.Color = blue
	overdue := fact("launcher-calendar-fact-when", i18n.Detail(shelllocale.T("dropdown-calendar-late"), "Mar 9"))
	overdue.Alert = true
	parts := shelllocale.T("launcher-todo-parts", i18n.Int("done", 1), i18n.Int("all", 3)) + "\nRenew the pass\nChoose a seat"
	for title, want := range map[string]launcher.Preview{
		"Book the train": {Title: "Book the train", Note: "Window seat", Facts: []launcher.PreviewFact{
			fact("launcher-calendar-fact-when", "Mar 12"), work, fact("launcher-todo-fact-priority", "priority 1"),
			fact("launcher-todo-fact-tags", "trip, berlin"), fact("launcher-calendar-fact-location", "Main Station"), fact("launcher-todo-fact-parts", parts),
		}},
		"Renew the pass": {Title: "Renew the pass", Facts: []launcher.PreviewFact{overdue, work, fact("launcher-todo-fact-repeats", "FREQ=YEARLY")}},
		"Choose a seat":  {},
		"Pay the rent":   {},
	} {
		row := rows[slices.IndexFunc(rows, func(e Entry) bool { return e.Title == title })]
		if p := row.Preview; p.Title != want.Title || p.Note != want.Note || !slices.Equal(p.Facts, want.Facts) {
			t.Errorf("%s says %+v, want %+v", title, p, want)
		}
		if task := row.Data.(calendarapi.Task); (row.Tint == blue) != (task.List == "work") {
			t.Errorf("%s has the color %#08x", title, row.Tint)
		}
	}
}

// A todo is found by what it says, and its row shows where; letters it has here
// and there find none.
func TestATodoIsFoundByWhatItsRowSays(t *testing.T) {
	f := someTodos()
	f.Open[1].Todo.Location = "Main Station"
	late := shelllocale.T("dropdown-calendar-late")
	for query, want := range map[string]struct {
		title, beside string
		marks         []int
	}{
		"train":               {title: "Book the train", beside: "Mar 12 · Work"},
		"station":             {"Book the train", "Mar 12 · Work · Station", []int{16, 17, 18, 19, 20, 21, 22}},
		"book work":           {"Book the train", "Mar 12 · Work", []int{9, 10, 11, 12}},
		strings.ToLower(late): {title: "Pay the rent", beside: "Mar 9 · Home"},
	} {
		s := &sink{}
		e := start(t, s, nil, NewTodos(f.deps(), f.offers.Offer, clockOf(todosNow), unlisted(t)))
		e.SetQuery(query, 1)
		until(t, s, "#"+SectionTodos.Title(), want.title)
		q := launchermatch.NewFuzzyQuery(query)
		row := s.last().Rows[1]
		beside, _ := row.Beside(nil, q)
		if marks := row.AppendBeside(nil, beside, q); beside != want.beside || !slices.Equal(marks, want.marks) {
			t.Errorf("%q: the row says %q marked at %v, want %q at %v", query, beside, marks, want.beside, want.marks)
		}
	}
}

// Todos that match equally are in the order of the dropdown, whatever they are
// called.
func TestTodosThatMatchEquallyAreByTheirDay(t *testing.T) {
	f := someTodos()
	f.Open = nil
	for i, day := range []int{0, 12, 11, 9} {
		f.Open = append(f.Open, dayTodo(int64(i+1), "Call "+strings.Repeat("n", i+3), "home", day))
	}
	noon := f.Open[2]
	noon.Key.Entry, noon.Todo.Summary, noon.Todo.Due = 9, "Call me", calendarapi.At(todosNow.Add(2*time.Hour))
	f.Open = append(f.Open, noon)
	s := &sink{}
	e := start(t, s, nil, NewTodos(f.deps(), f.offers.Offer, clockOf(todosNow), unlisted(t)))
	e.SetQuery("call", 1)
	until(t, s, "#"+SectionTodos.Title(), "Call nnnnnn", "Call nnnnn", "Call me", "Call nnnn", "Call nnn")
}

func TestATodoIsCheckedOffShownAndDeleted(t *testing.T) {
	f := someTodos()
	l, rows := todoRowsOf(t, f)
	actions := l.Actions(rows[1])
	if got, want := actionTitles(actions), []string{shelllocale.T("launcher-action-check-off-todo"), shelllocale.T("launcher-action-show-in-calendar"), shelllocale.T("launcher-action-copy-link"), shelllocale.T("launcher-action-delete-todo")}; !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	if _, ok := actions[0].Run(t.Context()).(Reload); !ok {
		t.Error("the list stays as it was")
	}
	closes(t, actions[1].Run(t.Context()))
	if _, ok := actions[3].Run(t.Context()).(Reload); !ok {
		t.Error("the list stays as it was")
	}
	rent := []calendarapi.Key{{Entry: 3}}
	if !slices.Equal(f.done, rent) || !slices.Equal(f.shown, rent) || !slices.Equal(f.deleted, rent) {
		t.Errorf("checked off %v, shown %v, deleted %v", f.done, f.shown, f.deleted)
	}
	f.err = calendarapi.ErrNoSuchEntry
	name := i18n.Str("todo", "Pay the rent")
	for i, summary := range map[int]string{0: shelllocale.T("launcher-todo-not-checked", name), 3: shelllocale.T("launcher-todo-not-deleted", name)} {
		if o, ok := actions[i].Run(t.Context()).(Failed); !ok || o.Summary != summary || !errors.Is(o.Err, f.err) {
			t.Errorf("%s of a todo that is gone: %#v", actions[i].Title, o)
		}
	}
}

func TestWhatIsDoneToATodoCanBeUndone(t *testing.T) {
	f := someTodos()
	l, rows := todoRowsOf(t, f)
	add := NewTodoAnswer(f.deps(), f.offers.Offer, clockOf(todosNow))
	actions := []Action{
		add.Actions(add.Answer("todo milk")[0])[0],
		actionTitled(t, l.Actions(rows[1]), shelllocale.T("launcher-action-check-off-todo")),
		actionTitled(t, l.Actions(rows[1]), shelllocale.T("launcher-action-delete-todo")),
	}
	for _, a := range actions {
		a.Run(t.Context())
		if err := f.offers.Undo(t); err != nil {
			t.Fatal(err)
		}
	}
	milk, rent := i18n.Str("what", "milk"), i18n.Str("what", "Pay the rent")
	if got, want := f.offers.Said(), []string{shelllocale.T("undo-added", milk), shelllocale.T("undo-checked-off", rent), shelllocale.T("undo-deleted", rent)}; !slices.Equal(got, want) {
		t.Errorf("it says %q, want %q", got, want)
	}
	if want := []calendarapi.Token{"added", "done", "deleted"}; !slices.Equal(f.undone, want) {
		t.Errorf("undid %q, want %q", f.undone, want)
	}
	f.err = calendarapi.ErrNoSuchEntry
	for _, a := range actions {
		a.Run(t.Context())
	}
	if got := f.offers.Said(); len(got) != len(actions) {
		t.Errorf("what failed is offered to be undone: %q", got[len(actions):])
	}
}

func TestATodoOffersOnlyWhatItsListAllows(t *testing.T) {
	f := someTodos()
	f.Open = f.Open[:2]
	f.Open[0].Assigned.From, f.Open[1].ReadOnly = ical.OriginDocument, true
	l, rows := todoRowsOf(t, f)
	show, address := shelllocale.T("launcher-action-show-in-calendar"), shelllocale.T("launcher-action-copy-link")
	for title, want := range map[string][]string{"Water the plants": {shelllocale.T("launcher-action-check-off-todo"), show, address}, "Book the train": {show, address}} {
		i := slices.IndexFunc(rows, func(e Entry) bool { return e.Title == title })
		if got := actionTitles(l.Actions(rows[i])); !slices.Equal(got, want) {
			t.Errorf("%s offers %q, want %q", title, got, want)
		}
	}
}

func TestATodoIsWrittenInALevel(t *testing.T) {
	f := someTodos()
	l, rows := todoRowsOf(t, f)
	push, ok := l.Actions(rows[0])[0].Run(t.Context()).(Push)
	if !ok {
		t.Fatal("Add Todo entered no level")
	}
	s := &sink{}
	e := startLevel(t, s, push.Level, nil)
	e.SetQuery("milk friday", 1)
	until(t, s, shelllocale.T("launcher-todo-add"))
	if got := s.last().Rows[0].Entry.Subtitle; got != "milk · Mar 12" {
		t.Errorf("reads %q", got)
	}
}

func TestTodosThatCannotBeListedAreReported(t *testing.T) {
	f := someTodos()
	f.err = errors.New("no calendar")
	var failed error
	NewTodos(f.deps(), f.offers.Offer, clockOf(todosNow), func(err error) { failed = err }).Load(t.Context(), func([]Entry) { t.Error("rows were published") })
	if failed == nil {
		t.Error("nothing was reported")
	}
}

// A reminder is a todo, so it is listed once where both are.
func TestTheTodosHaveTheRemindersToCome(t *testing.T) {
	f := someTodos()
	todos := f.deps()
	d := Deps{Getenv: os.Getenv, Now: time.Now, Reminders: &fakeReminders{}, Todos: &todos}
	coming := func(d Deps, providers ...config.LauncherSearchProvider) bool {
		cfg := config.DefaultsLauncher().Search
		cfg.Providers = providers
		return slices.ContainsFunc(NewRoot(cfg, config.DefaultsPower(), d, t.TempDir()).Providers, func(p Provider) bool {
			_, ok := p.(*ComingReminders)
			return ok
		})
	}
	if coming(d, config.SearchTimers, config.SearchTodos) {
		t.Error("the reminders are listed beside the todos")
	}
	if !coming(d, config.SearchTimers) {
		t.Error("without the todos the reminders are not listed")
	}
	d.Todos = nil
	if !coming(d, config.SearchTimers, config.SearchTodos) {
		t.Error("without a calendar's todos the reminders are not listed")
	}
}
