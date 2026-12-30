package client

import (
	"context"
	"errors"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/reminding"
)

// list are the todos of id, or of every list that is shown.
func (f *fakeCalendar) list(id calendarapi.CalendarID, done bool) []calendarapi.Task {
	var out []calendarapi.Task
	for _, t := range f.todos {
		if (t.Done != 0) == done && (t.List == id || id == "" && f.calendar(t.List).Look.Shown) {
			for _, part := range f.todos {
				if part.List == t.List && part.Parent == t.UID {
					t.Parts++
					if part.Done != 0 {
						t.PartsDone++
					}
				}
			}
			out = append(out, t)
		}
	}
	return out
}

func (f *fakeCalendar) OpenTodos(_ context.Context, id calendarapi.CalendarID) ([]calendarapi.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.list(id, false), f.call("OpenTodos", id)
}

func (f *fakeCalendar) DoneTodos(_ context.Context, id calendarapi.CalendarID, _ calendarapi.Task, _ uint32) ([]calendarapi.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.list(id, true), f.call("DoneTodos", id)
}

func (f *fakeCalendar) Todos(_ context.Context, keys []calendarapi.Key) ([]calendarapi.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Todos"); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(f.todos), func(t calendarapi.Task) bool { return !slices.Contains(keys, t.Key) }), nil
}

func (f *fakeCalendar) PartsOf(_ context.Context, k calendarapi.Key) ([]calendarapi.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("PartsOf"); err != nil {
		return nil, err
	}
	at, err := f.task(k)
	if err != nil {
		return nil, err
	}
	whole := f.todos[at]
	return slices.DeleteFunc(slices.Clone(f.todos), func(t calendarapi.Task) bool { return t.List != whole.List || t.Parent != whole.UID }), nil
}

func (f *fakeCalendar) task(k calendarapi.Key) (int, error) {
	at := slices.IndexFunc(f.todos, func(t calendarapi.Task) bool { return t.Key == k })
	if at < 0 {
		return 0, calendarapi.ErrNoSuchEntry
	}
	return at, nil
}

func (f *fakeCalendar) put(t calendarapi.Task, to calendarapi.Place) {
	t.List, t.Parent = to.List, to.Parent
	at := slices.IndexFunc(f.todos, func(o calendarapi.Task) bool { return o.Key.Entry == to.After }) + 1
	f.todos = slices.Insert(f.todos, at, t)
}

func (f *fakeCalendar) AddTodo(_ context.Context, to calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("AddTodo", to.List, t.Summary); err != nil {
		return calendarapi.Changed{}, err
	}
	if r == calendarapi.RemindUsually {
		t.Alarms = reminding.For(f.usual, t.Planned())
	}
	undo := f.before()
	f.todo(to.List, t.Summary, func(added *calendarapi.Task) { added.Todo = t })
	last := len(f.todos) - 1
	added := f.todos[last]
	f.todos = f.todos[:last]
	f.put(added, to)
	return calendarapi.Changed{Key: added.Key, Undo: undo}, nil
}

func (f *fakeCalendar) ChangeTodo(_ context.Context, k calendarapi.Key, s calendarapi.Scope, _, to calendarapi.Todo) (calendarapi.Changed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("ChangeTodo", s, to.Summary); err != nil {
		return calendarapi.Changed{}, err
	}
	at, err := f.task(k)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	undo := f.before()
	f.todos[at].Todo = to
	return calendarapi.Changed{Key: k, Undo: undo}, nil
}

// assigned are the todos of keys and their parts that were assigned.
func (f *fakeCalendar) assigned(keys []calendarapi.Key) []calendarapi.Task {
	uids := map[string]bool{}
	for _, t := range f.todos {
		if slices.Contains(keys, t.Key) {
			uids[t.UID] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(f.todos), func(t calendarapi.Task) bool {
		return t.Assigned.From == "" || !uids[t.UID] && !uids[t.Parent]
	})
}

func (f *fakeCalendar) reaching(keys []calendarapi.Key, r calendarapi.Reach) error {
	if r == calendarapi.Own && len(f.assigned(keys)) > 0 {
		return calendarapi.ErrAssigned
	}
	return nil
}

func (f *fakeCalendar) AssignedTodos(_ context.Context, keys []calendarapi.Key) ([]calendarapi.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.assigned(keys), f.call("AssignedTodos", len(keys))
}

func (f *fakeCalendar) PlaceTodo(_ context.Context, k calendarapi.Key, to calendarapi.Place, r calendarapi.Reach) (calendarapi.Changed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("PlaceTodo", to.List); err != nil {
		return calendarapi.Changed{}, err
	}
	at, err := f.task(k)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	if to.List != f.todos[at].List {
		if err := f.reaching([]calendarapi.Key{k}, r); err != nil {
			return calendarapi.Changed{}, err
		}
	}
	undo, t := f.before(), f.todos[at]
	f.todos = slices.Delete(f.todos, at, at+1)
	f.put(t, to)
	return calendarapi.Changed{Key: k, Undo: undo}, nil
}

func (f *fakeCalendar) DeleteTodos(_ context.Context, keys []calendarapi.Key, r calendarapi.Reach) (calendarapi.Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := errors.Join(f.call("DeleteTodos", len(keys)), f.reaching(keys, r)); err != nil {
		return "", err
	}
	undo := f.before()
	f.todos = slices.DeleteFunc(f.todos, func(t calendarapi.Task) bool { return slices.Contains(keys, t.Key) })
	return undo, nil
}
