// Package todo is the operations on the todos of the calendars.
package todo

import (
	"context"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/lib/ical"
)

// Noun is `lysctl todo`.
func Noun(c *dial.Connections) op.Noun { return noun(onCalendar1(c), time.Now) }

func noun(on op.Service[keeper], now func() time.Time) op.Noun {
	on = op.Within(on, func(k keeper, limits op.Limits) keeper { return limited{keeper: k, limits: limits} })
	return op.Noun{
		Name:    "todo",
		Area:    op.Apps,
		Summary: locale.Key("todo-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{list(on), search(on), create(on), edit(on, now), check(on, true), check(on, false), remove(on), watch(on)}
		},
	}
}

// Todo is a todo as its list has it.
type Todo struct {
	UID         string `json:"uid"`
	Summary     string `json:"summary"`
	Description string `json:"description,omitempty"`
	List        string `json:"list"`
	// Due is when it is to be done by, on that whole day for AllDay.
	Due    *time.Time `json:"due"`
	AllDay bool       `json:"all_day"`
	// Priority is 1 for the most urgent to 9, 0 for none.
	Priority int64 `json:"priority"`
	Percent  int64 `json:"percent"`
	Repeats  bool  `json:"repeats"`
	// Parent is the uid of the todo it is a part of.
	Parent string `json:"parent,omitempty"`
	// Assigned is where it was assigned to you: "document", "chat" or "elsewhere".
	Assigned ical.Origin `json:"assigned,omitempty"`
	// Original is the address of the todo there.
	Original string `json:"original,omitempty"`
	// Done is when it was done.
	Done *time.Time `json:"done"`

	key calendarapi.Key
}

func describe(t calendarapi.Task, lists map[calendarapi.CalendarID]string) Todo {
	out := Todo{
		UID: t.UID, Summary: t.Todo.Summary, Description: t.Todo.Description, List: lists[t.List], AllDay: t.Todo.Due.Kind == calendarapi.Day,
		Priority: t.Todo.Priority, Percent: t.Todo.Percent, Repeats: t.Todo.Rule != "", Parent: t.Parent, key: t.Key,
		Assigned: t.Assigned.From, Original: t.Assigned.URL,
	}
	if due := t.Todo.Due.In(time.Local); !due.IsZero() {
		out.Due = &due
	}
	if t.Done != 0 {
		done := time.Unix(t.Done, 0)
		out.Done = &done
	}
	return out
}

func (t Todo) due() string {
	if t.Due == nil {
		return ""
	}
	return calendars.When(t.Due.Local(), t.AllDay)
}

func (t Todo) called(name string) bool { return strings.EqualFold(t.Summary, name) || t.UID == name }

// Changed is a todo that is new, another than before or gone.
type Changed struct {
	Todo
	calendars.Change
}

func (t Todo) line() op.Line {
	return op.Line{op.Text(t.Summary), op.Text(t.due()), op.Text(t.List).In(op.Muted)}
}

func (c Changed) line() op.Document {
	return op.Answer(append(c.Todo.line(), calendars.TakenBack(c.Change)...)...)
}

func fields() op.Fields[Todo] {
	return op.Fields[Todo]{
		{Label: "todo-label-todo", Value: func(t Todo) op.Value { return op.Text(t.Summary) }},
		{Label: "todo-label-due", Value: func(t Todo) op.Value { return op.Text(t.due()) }},
		{Label: "todo-label-list", Value: func(t Todo) op.Value { return op.Text(t.List).In(op.Muted) }},
		{Label: "todo-label-done", Value: func(t Todo) op.Value {
			if t.Done == nil {
				return op.Value{}
			}
			return op.Time(t.Done.Local()).In(op.Muted)
		}},
	}
}

func table(empty locale.Key) func([]Todo) op.Document { return fields().Table(empty, nil) }

func describeAll(ctx context.Context, k keeper, tasks []calendarapi.Task, err error) ([]Todo, error) {
	if err != nil {
		return nil, err
	}
	lists, err := k.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	names := calendars.Names(lists)
	out := make([]Todo, len(tasks))
	for i, t := range tasks {
		out[i] = describe(t, names)
	}
	return out, nil
}

// most is how many todos that are done, or found, are listed.
const most = 100

func open(ctx context.Context, k keeper) ([]Todo, error) {
	tasks, err := k.OpenTodos(ctx, "")
	return describeAll(ctx, k, tasks, err)
}

func done(ctx context.Context, k keeper) ([]Todo, error) {
	tasks, err := k.DoneTodos(ctx, "", calendarapi.Task{}, most)
	return describeAll(ctx, k, tasks, err)
}

func listParam(on op.Service[keeper], into *string, help locale.Key) op.Param {
	return op.Flag("list", into, help).Completing(named.Completing(on, func(ctx context.Context, k keeper) ([]calendarapi.Calendar, error) {
		all, err := k.Calendars(ctx)
		return slices.DeleteFunc(all, func(c calendarapi.Calendar) bool { return !c.Holds.Todos }), err
	}, calendars.Candidate))
}

type listParams struct {
	List string
	Done bool
}

func list(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, listParams, []Todo]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("todo-list"),
		Params: func(p *listParams) []op.Param {
			return []op.Param{
				listParam(on, &p.List, "todo-list-list"),
				op.Flag("done", &p.Done, locale.Key("todo-list-done")),
			}
		},
		Run: func(ctx context.Context, k keeper, p listParams) ([]Todo, error) {
			var only calendarapi.CalendarID
			if p.List != "" {
				all, err := k.Calendars(ctx)
				if err != nil {
					return nil, err
				}
				c, err := calendars.Called(all, p.List)
				if err != nil {
					return nil, err
				}
				only = c.ID
			}
			var tasks []calendarapi.Task
			var err error
			if p.Done {
				tasks, err = k.DoneTodos(ctx, only, calendarapi.Task{}, most)
			} else {
				tasks, err = k.OpenTodos(ctx, only)
			}
			return describeAll(ctx, k, tasks, err)
		},
		View: table("todo-empty"),
	})
}

func search(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, []string, []Todo]{
		Verb: "search", Effect: op.Read,
		Summary: locale.Key("todo-search"),
		Params: func(words *[]string) []op.Param {
			return []op.Param{op.Arg("words", words, locale.Key("todo-search-words"))}
		},
		Run: func(ctx context.Context, k keeper, words []string) ([]Todo, error) {
			tasks, err := k.SearchTodos(ctx, strings.Join(words, " "), most)
			return describeAll(ctx, k, tasks, err)
		},
		View: table("todo-search-empty"),
	})
}

type createParams struct {
	Words []string
	List  string
}

func create(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, createParams, Changed]{
		Verb: "create", Effect: op.Write,
		Summary:  locale.Key("todo-create"),
		Help:     locale.Key("todo-create-help"),
		Examples: []op.Example{{Args: "buy milk monday", Does: locale.Key("todo-create-example")}},
		Params: func(p *createParams) []op.Param {
			return []op.Param{
				op.Arg("words", &p.Words, locale.Key("todo-create-words")),
				listParam(on, &p.List, "todo-create-list"),
			}
		},
		Run: func(ctx context.Context, k keeper, p createParams) (Changed, error) {
			all, err := k.Calendars(ctx)
			if err != nil {
				return Changed{}, err
			}
			to, err := calendars.Target(all, p.List, func(c calendarapi.Calendar) bool { return c.ForTodos })
			if err != nil {
				return Changed{}, err
			}
			added, err := k.QuickTodo(ctx, calendarapi.Place{List: to.ID}, strings.Join(p.Words, " "), calendars.Language())
			if err != nil {
				return Changed{}, err
			}
			made, err := task(ctx, k, added.Key)
			return Changed{describe(made, calendars.Names(all)), calendars.Change{Undo: added.Undo}}, err
		},
		View: Changed.line,
	})
}

// task is the todo of a key.
func task(ctx context.Context, k keeper, key calendarapi.Key) (calendarapi.Task, error) {
	tasks, err := k.Todos(ctx, []calendarapi.Key{key})
	if err != nil {
		return calendarapi.Task{}, err
	}
	if len(tasks) == 0 {
		return calendarapi.Task{}, calendarapi.ErrNoSuchEntry
	}
	return tasks[0], nil
}

func one(todos []Todo, name string) (Todo, error) {
	return named.One(named.Kind{NoneCalled: "todo-error-none-called", SeveralCalled: "todo-error-several-called"}, todos, name, Todo.called)
}

func todoParam(on op.Service[keeper], name *string, from func(context.Context, keeper) ([]Todo, error)) op.Param {
	return op.Arg("todo", name, locale.Key("todo-param-todo")).Completing(named.Completing(on, from, func(t Todo) op.Candidate {
		return op.Candidate{Value: t.Summary, Help: locale.Verbatim(t.due())}
	}))
}

func check(on op.Service[keeper], to bool) op.Operation {
	verb, summary, from := "done", locale.Key("todo-done"), open
	if !to {
		verb, summary, from = "reopen", "todo-reopen", done
	}
	return op.New(on, op.Spec[keeper, string, Changed]{
		Verb: verb, Effect: op.Write,
		Summary: summary,
		Params:  func(name *string) []op.Param { return []op.Param{todoParam(on, name, from)} },
		Run: func(ctx context.Context, k keeper, name string) (Changed, error) {
			all, err := from(ctx, k)
			if err != nil {
				return Changed{}, err
			}
			t, err := one(all, name)
			if err != nil {
				return Changed{}, err
			}
			back, err := k.SetDone(ctx, []calendarapi.Key{t.key}, to)
			return Changed{t, calendars.Change{Undo: back}}, err
		},
		View: Changed.line,
	})
}

type deleteParams struct {
	Todo      string
	Originals bool
}

func remove(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, deleteParams, Changed]{
		Verb: "delete", Effect: op.Destructive,
		Summary: locale.Key("todo-delete"),
		Help:    locale.Key("todo-delete-help"),
		Params: func(p *deleteParams) []op.Param {
			return []op.Param{todoParam(on, &p.Todo, open), op.Flag("originals", &p.Originals, locale.Key("todo-delete-originals"))}
		},
		Confirm: func(p deleteParams) locale.Text {
			if p.Originals {
				return locale.Say("todo-delete-originals-confirm", named.Quoted(p.Todo))
			}
			return locale.Say("todo-delete-confirm", named.Quoted(p.Todo))
		},
		Run: func(ctx context.Context, k keeper, p deleteParams) (Changed, error) {
			all, err := open(ctx, k)
			if err != nil {
				return Changed{}, err
			}
			t, err := one(all, p.Todo)
			if err != nil {
				return Changed{}, err
			}
			back, err := k.DeleteTodos(ctx, []calendarapi.Key{t.key}, calendarapi.ReachOf(p.Originals))
			return Changed{t, calendars.Change{Undo: back}}, err
		},
		View: Changed.line,
	})
}

func watch(on op.Service[keeper]) op.Operation {
	return op.Watch(on, op.WatchSpec[keeper, op.None, []Todo]{
		Verb:    "watch",
		Summary: locale.Key("todo-watch"),
		Run:     func(ctx context.Context, k keeper, _ op.None) iter.Seq2[[]Todo, error] { return follow(ctx, k) },
		View:    table("todo-empty"),
	})
}
