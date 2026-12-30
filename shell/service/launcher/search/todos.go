package search

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/undoing"
)

// TodoStore keeps the todos (calendarapi.Client): one no longer there is
// calendarapi.ErrNoSuchEntry.
type TodoStore interface {
	Reminders
	SetDone(ctx context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error)
}

// TodoWindows shows a todo in Calendar.
type TodoWindows interface {
	ShowTodo(ctx context.Context, k calendarapi.Key) error
}

// TodoWords say what a todo has besides its name, as Calendar does.
type TodoWords interface {
	Moment(at calendarapi.Moment) string
	Rule(rule string) string
	Priority(priority int64) string
}

// TodoDeps are what the todos are listed, written and shown with.
type TodoDeps struct {
	Store   TodoStore
	Windows TodoWindows
	Words   TodoWords
	// Known are the todos and the lists that were read last (agenda.Agenda).
	Known  func() agenda.Todos
	Reader quickadd.Reader
}

// todoWord starts a todo: `todo call the bank tomorrow 9:00`.
const todoWord = "todo "

var (
	iconTodo    launcher.Icon = launcher.IconName(symbolic.Circle)
	iconAddTodo launcher.Icon = launcher.IconName(symbolic.Plus)
)

// todoSaid is what a todo has besides its name, in words, "" for what it has
// not.
type todoSaid struct{ when, rule, priority, list string }

func (d TodoDeps) says(t calendarapi.Todo, list calendarapi.CalendarID) todoSaid {
	said := todoSaid{list: d.Known().Name(list)}
	if at := t.Planned(); !at.IsZero() {
		said.when = d.Words.Moment(at)
	}
	if t.Rule != "" {
		said.rule = d.Words.Rule(t.Rule)
	}
	if t.Priority != 0 {
		said.priority = d.Words.Priority(t.Priority)
	}
	return said
}

// TodoAnswer answers words with adding the todo they say, as the field for
// todos reads them.
type TodoAnswer struct {
	todos TodoDeps
	undo  undoing.Offer
	now   func() time.Time
	// word is what starts a todo, "" where every text is one.
	word string
}

// NewTodoAnswer answers `todo …`, reading days by now.
func NewTodoAnswer(todos TodoDeps, undo undoing.Offer, now func() time.Time) *TodoAnswer {
	return &TodoAnswer{todos: todos, undo: undo, now: now, word: todoWord}
}

// Spec implements Provider.
func (*TodoAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (a *TodoAnswer) prefixes() []string { return []string{strings.TrimSpace(a.word)} }

// newTodo is an answer's data.
type newTodo struct {
	todo calendarapi.Todo
	list calendarapi.CalendarID
}

// Answer implements Answerer.
func (a *TodoAnswer) Answer(query string) []Entry {
	text, ok := typedArg(query, a.word)
	if !ok || text == "" {
		return nil
	}
	lists := a.todos.Known().Writable()
	if len(lists) == 0 {
		return nil
	}
	read := a.todos.Reader.Among(lists).Read(text, a.now())
	todo := newTodo{todo: read.Todo(), list: read.List}
	if todo.todo.Summary == "" {
		return nil
	}
	said := a.todos.says(todo.todo, todo.list)
	parts := append([]string{todo.todo.Summary, said.when, said.rule, todo.todo.Location, said.priority, said.list}, todo.todo.Categories...)
	return []Entry{{ID: "todo-add", Title: shelllocale.T("launcher-todo-add"), Subtitle: i18n.Detail(parts...), Icon: iconAddTodo, Data: todo}}
}

// Actions implements Provider: the todo is added when chosen.
func (a *TodoAnswer) Actions(e Entry) []Action {
	n, ok := e.Data.(newTodo)
	if !ok {
		return nil
	}
	return []Action{{Title: e.Title, Icon: symbolic.Plus, Run: func(ctx context.Context) Outcome {
		added, err := a.todos.Store.AddTodo(ctx, calendarapi.EndOf(n.list, a.todos.Known().Open), n.todo, calendarapi.RemindUsually)
		if err != nil {
			return Failed{Summary: shelllocale.T("launcher-todo-not-added"), Err: err}
		}
		a.undo(shelllocale.T("undo-added", i18n.Str("what", n.todo.Summary)), undoing.By(added.Undo, a.todos.Store.Undo))
		return Close{}
	}}}
}

// Todos lists the open todos from two typed letters, the late ones first, with
// Check Off, Show in Calendar, Copy Link and Delete, and Add Todo to write one.
type Todos struct {
	todos  TodoDeps
	undo   undoing.Offer
	now    func() time.Time
	failed func(error)
}

// NewTodos lists the todos as of now; what cannot be listed goes to failed.
func NewTodos(todos TodoDeps, undo undoing.Offer, now func() time.Time, failed func(error)) *Todos {
	return &Todos{todos: todos, undo: undo, now: now, failed: failed}
}

// Spec implements Provider.
func (*Todos) Spec() Spec { return Spec{Section: SectionTodos, MinQuery: 2} }

// todoCommand is the Add Todo row's data.
type todoCommand struct{}

// Load implements Loader: Add Todo, then each open todo.
func (l *Todos) Load(ctx context.Context, publish func([]Entry)) {
	open, err := l.todos.Store.OpenTodos(ctx, "")
	if err != nil {
		if ctx.Err() == nil {
			l.failed(err)
		}
		return
	}
	now := l.now()
	todos := agenda.PlanOf(open, now).All()
	parts := openParts(todos)
	entries := make([]Entry, 0, len(open)+1)
	if len(l.todos.Known().Writable()) > 0 {
		entries = append(entries, Entry{
			ID: "todo-new", Learn: "todo-new", Title: shelllocale.T("launcher-todo-add"), Keywords: shelllocale.T("launcher-todo-keywords"),
			Icon: iconAddTodo, Data: todoCommand{},
		})
	}
	for i, t := range todos {
		e := l.entry(t, now, parts[partOf{t.List, t.UID}])
		e.Order = i + 1
		entries = append(entries, e)
	}
	publish(entries)
}

// partOf is the todo that a part is of: its list and its UID.
type partOf struct {
	list calendarapi.CalendarID
	uid  string
}

// openParts are the names of the parts among open that are still to do.
func openParts(open []calendarapi.Task) map[partOf][]string {
	parts := map[partOf][]string{}
	for _, t := range open {
		if t.Parent != "" {
			whole := partOf{t.List, t.Parent}
			parts[whole] = append(parts[whole], t.Todo.Summary)
		}
	}
	return parts
}

// entry is t as of now, with the names of its parts that are to do.
func (l *Todos) entry(t calendarapi.Task, now time.Time, parts []string) Entry {
	said := l.todos.says(t.Todo, t.List)
	color := l.todos.Known().Color(t.List)
	late := ""
	if agenda.Late(t, now) {
		late = shelllocale.T("dropdown-calendar-late")
	}
	keywords := append([]string{shelllocale.T("launcher-todo-keywords"), t.Todo.Location}, t.Todo.Categories...)
	if len(t.Todo.Alarms) > 0 {
		keywords = append(keywords, shelllocale.T("launcher-timer-kind-reminder"))
	}
	e := Entry{
		ID: "todo:" + strconv.FormatInt(t.Key.Entry, 10), Title: t.Todo.Summary, Alert: late, Subtitle: i18n.Detail(said.when, said.list),
		Keywords: strings.Join(keywords, " "), Icon: iconTodo, Tint: color, Data: t,
	}
	var more previewFacts
	more.add("launcher-todo-fact-repeats", said.rule)
	more.add("launcher-todo-fact-priority", said.priority)
	more.add("launcher-todo-fact-tags", strings.Join(t.Todo.Categories, ", "))
	more.add("launcher-calendar-fact-location", t.Todo.Location)
	if t.Parts > 0 {
		done := shelllocale.T("launcher-todo-parts", i18n.Int("done", int64(t.PartsDone)), i18n.Int("all", int64(t.Parts)))
		more.add("launcher-todo-fact-parts", strings.Join(append([]string{done}, parts...), "\n"))
	}
	if len(more) == 0 && t.Todo.Description == "" {
		return e
	}
	var facts previewFacts
	facts.add("launcher-calendar-fact-when", i18n.Detail(late, said.when))
	if len(facts) > 0 {
		facts[0].Alert = late != ""
	}
	if said.list != "" {
		facts = append(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-todo-fact-list"), Value: said.list, Color: color})
	}
	e.Preview = launcher.Preview{Title: t.Todo.Summary, Note: t.Todo.Description, Facts: append(facts, more...)}
	return e
}

// Actions implements Provider.
func (l *Todos) Actions(e Entry) []Action {
	switch t := e.Data.(type) {
	case todoCommand:
		return []Action{{Title: shelllocale.T("launcher-todo-add"), Icon: symbolic.Plus, Run: func(context.Context) Outcome { return Push{Level: l.writing()} }}}
	case calendarapi.Task:
		return l.taskActions(t)
	}
	return nil
}

// writing takes a todo's words, answered with what they say.
func (l *Todos) writing() *Level {
	return &Level{
		Title: shelllocale.T("launcher-todo-add"), Placeholder: shelllocale.T("launcher-todo-placeholder"),
		Providers: []Provider{&TodoAnswer{todos: l.todos, undo: l.undo, now: l.now}},
	}
}

func (l *Todos) taskActions(t calendarapi.Task) []Action {
	show := showInCalendar(t.Todo.Summary, func(ctx context.Context) error { return l.todos.Windows.ShowTodo(ctx, t.Key) })
	address := linkAction(link.Address{Kind: link.Todo, ID: t.UID})
	if t.ReadOnly {
		return []Action{show, address}
	}
	changed := func(failed, done string, change func(ctx context.Context) (calendarapi.Token, error)) func(ctx context.Context) Outcome {
		return func(ctx context.Context) Outcome {
			token, err := change(ctx)
			if err != nil {
				return Failed{Summary: shelllocale.T(failed, i18n.Str("todo", t.Todo.Summary)), Err: err}
			}
			l.undo(shelllocale.T(done, i18n.Str("what", t.Todo.Summary)), undoing.By(token, l.todos.Store.Undo))
			return Reload{}
		}
	}
	actions := []Action{{Title: shelllocale.T("launcher-action-check-off-todo"), Icon: symbolic.Check, Run: changed("launcher-todo-not-checked", "undo-checked-off", func(ctx context.Context) (calendarapi.Token, error) {
		return l.todos.Store.SetDone(ctx, []calendarapi.Key{t.Key}, true)
	})}, show, address}
	if t.Assigned.From == "" {
		actions = append(actions, Action{Title: shelllocale.T("launcher-action-delete-todo"), Icon: symbolic.Delete, Key: ActionKeyDelete, Run: changed("launcher-todo-not-deleted", "undo-deleted", func(ctx context.Context) (calendarapi.Token, error) {
			return l.todos.Store.DeleteTodos(ctx, []calendarapi.Key{t.Key}, calendarapi.Own)
		})})
	}
	return actions
}
