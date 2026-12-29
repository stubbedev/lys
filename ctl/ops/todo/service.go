package todo

import (
	"context"
	"iter"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// keeper is what the operations need of the todos.
type keeper interface {
	Calendars(ctx context.Context) ([]calendarapi.Calendar, error)
	OpenTodos(ctx context.Context, list calendarapi.CalendarID) ([]calendarapi.Task, error)
	DoneTodos(ctx context.Context, list calendarapi.CalendarID, before calendarapi.Task, limit uint32) ([]calendarapi.Task, error)
	SearchTodos(ctx context.Context, words string, limit uint32) ([]calendarapi.Task, error)
	Todos(ctx context.Context, keys []calendarapi.Key) ([]calendarapi.Task, error)
	QuickTodo(ctx context.Context, to calendarapi.Place, words, language string) (calendarapi.Changed, error)
	SetDone(ctx context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error)
	DeleteTodos(ctx context.Context, keys []calendarapi.Key, r calendarapi.Reach) (calendarapi.Token, error)
	Changes(ctx context.Context) (<-chan struct{}, func() error, error)
}

func onCalendar1(c *dial.Connections) op.Service[keeper] {
	return dial.Session(c, calendars.Service(), func(conn *dbus.Conn) keeper { return calendarapi.NewClient(conn) })
}

// follow is the todos that are not done, now and whenever they are others,
// until ctx ends.
func follow(ctx context.Context, k keeper) iter.Seq2[[]Todo, error] {
	return distinct.Of(lists(ctx, k), func(todos []Todo) []Todo { return todos })
}

func lists(ctx context.Context, k keeper) iter.Seq2[[]Todo, error] {
	return func(yield func([]Todo, error) bool) {
		changes, stop, err := k.Changes(ctx)
		if err != nil {
			yield(nil, err)
			return
		}
		defer func() { _ = stop() }()
		for {
			todos, err := open(ctx, k)
			if ctx.Err() != nil || !yield(todos, err) || err != nil {
				return
			}
			if _, more := <-changes; !more {
				return
			}
		}
	}
}

// limited is the todos of the lists that are within the limits. What changes a
// todo is only given what was listed here.
type limited struct {
	keeper

	limits op.Limits
}

func (l limited) Calendars(ctx context.Context) ([]calendarapi.Calendar, error) {
	all, err := l.keeper.Calendars(ctx)
	return calendars.Within(all, l.limits), err
}

func (l limited) within(ctx context.Context, tasks []calendarapi.Task, err error) ([]calendarapi.Task, error) {
	if err != nil {
		return nil, err
	}
	left, err := l.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	names := calendars.Names(left)
	return slices.DeleteFunc(tasks, func(t calendarapi.Task) bool { _, ok := names[t.List]; return !ok }), nil
}

func (l limited) OpenTodos(ctx context.Context, list calendarapi.CalendarID) ([]calendarapi.Task, error) {
	tasks, err := l.keeper.OpenTodos(ctx, list)
	return l.within(ctx, tasks, err)
}

func (l limited) DoneTodos(ctx context.Context, list calendarapi.CalendarID, before calendarapi.Task, limit uint32) ([]calendarapi.Task, error) {
	tasks, err := l.keeper.DoneTodos(ctx, list, before, limit)
	return l.within(ctx, tasks, err)
}

func (l limited) SearchTodos(ctx context.Context, words string, limit uint32) ([]calendarapi.Task, error) {
	tasks, err := l.keeper.SearchTodos(ctx, words, limit)
	return l.within(ctx, tasks, err)
}
