package todo

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
	"github.com/stubbedev/lys/ctl/ops/internal/editing"
)

// part is a part of a todo that can be cleared.
type part string

const (
	due        part = "due"
	repeat     part = calendars.Repeat
	priority   part = "priority"
	location   part = calendars.Location
	categories part = calendars.Categories
)

// Values are the parts.
func (part) Values() []string {
	return op.Strings([]part{due, repeat, priority, location, categories})
}

// Meaning implements calendars.Part.
func (p part) Meaning() quickadd.Meaning {
	switch p {
	case due:
		return quickadd.OfWhen
	case repeat:
		return quickadd.OfRepeat
	case priority:
		return quickadd.OfPriority
	case location:
		return quickadd.OfPlace
	default:
		return quickadd.OfCategory
	}
}

// Clear implements calendars.Part. A todo that is due no more repeats no more
// either.
func (p part) Clear(of *calendarapi.Todo) {
	switch p {
	case due:
		*of = of.PlannedAt(calendarapi.Moment{})
		of.Rule = ""
	case repeat:
		of.Rule = ""
	case priority:
		of.Priority = 0
	case location:
		of.Location = ""
	case categories:
		of.Categories = nil
	}
}

type editParams struct {
	Todo  string
	Edit  calendars.Edit[calendarapi.Todo, part]
	List  string
	Times calendarapi.Scope
}

// Edited is a todo that is another than before.
type Edited struct {
	Todo
	calendars.Changes
}

func (e Edited) line() op.Document {
	return calendars.AllTakenBack(op.Document{e.Todo.line()}, e.Changes)
}

func edit(on op.Service[keeper], now func() time.Time) op.Operation {
	return op.New(on, op.Spec[keeper, editParams, Edited]{
		Verb: "edit", Effect: op.Write,
		Summary: locale.Key("todo-edit"),
		Help:    locale.Key("todo-edit-help"),
		Examples: []op.Example{
			{Args: `"buy milk" tuesday !!`, Does: locale.Key("todo-edit-example-1")},
			{Args: `"buy milk" --clear due --list Home`, Does: locale.Key("todo-edit-example-2")},
		},
		Params: func(p *editParams) []op.Param {
			p.Times = calendarapi.This
			return slices.Concat([]op.Param{todoParam(on, &p.Todo, open)}, p.Edit.Params("todo-edit-words"), []op.Param{
				listParam(on, &p.List, "todo-edit-list"),
				calendars.Times(&p.Times, "todo-edit-times"),
			})
		},
		Run: func(ctx context.Context, k keeper, p editParams) (Edited, error) {
			if p.Edit.Nothing() && p.List == "" {
				return Edited{}, editing.Nothing()
			}
			todos, err := open(ctx, k)
			if err != nil {
				return Edited{}, err
			}
			t, err := one(todos, p.Todo)
			if err != nil {
				return Edited{}, err
			}
			was, err := task(ctx, k, t.key)
			if err != nil {
				return Edited{}, err
			}
			return p.apply(ctx, k, was, now())
		},
		View: Edited.line,
	})
}

func (p editParams) apply(ctx context.Context, k keeper, was calendarapi.Task, now time.Time) (Edited, error) {
	lists, err := k.Calendars(ctx)
	if err != nil {
		return Edited{}, err
	}
	var steps []calendars.Step
	if !p.Edit.Nothing() {
		to, err := p.Edit.Of(was.Todo, func(r quickadd.Reader, words string) (calendarapi.Todo, []quickadd.Said, error) {
			return r.ChangeTodo(words, now, was.Todo)
		})
		if err != nil {
			return Edited{}, err
		}
		if err := calendars.CheckTimes(p.Times, was.Todo.Rule, to.Rule); err != nil {
			return Edited{}, err
		}
		if !reflect.DeepEqual(was.Todo, to) {
			steps = append(steps, func(ctx context.Context, key calendarapi.Key) (calendarapi.Changed, error) {
				return k.ChangeTodo(ctx, key, p.Times, was.Todo, to)
			})
		}
	}
	if p.List != "" {
		in, err := calendars.Called(lists, p.List)
		if err != nil {
			return Edited{}, err
		}
		if in.ID != was.List {
			steps = append(steps, func(ctx context.Context, key calendarapi.Key) (calendarapi.Changed, error) {
				return k.PlaceTodo(ctx, key, calendarapi.Place{List: in.ID}, calendarapi.Own)
			})
		}
	}
	key, changes, err := calendars.Make(ctx, was.Key, k.Undo, steps...)
	if err != nil {
		return Edited{}, err
	}
	is, err := task(ctx, k, key)
	return Edited{describe(is, calendars.Names(lists)), changes}, err
}
