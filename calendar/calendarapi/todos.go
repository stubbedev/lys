package calendarapi

import (
	"context"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
)

// MaxTodos is how many todos are listed at once.
const MaxTodos = 5000

// Todo is what the user can say of a todo.
type Todo struct {
	Summary, Description, Location, URL string
	// Start is when it is planned, and Due when it is to be done by.
	Start, Due Moment
	Rule       string
	Alarms     []Alarm
	Categories []string
	// Priority is 1 for the most urgent to 9, 0 for none.
	Priority int64
	// Percent is how much of it is done.
	Percent int64
}

// Planned is when t is on the calendar: when it is planned, or else due.
func (t Todo) Planned() Moment {
	if !t.Start.IsZero() {
		return t.Start
	}
	return t.Due
}

// PlannedAt is t planned for at, or for no time where that is none: a todo of one
// date is due on it, and one with a start keeps its end from coming before.
func (t Todo) PlannedAt(at Moment) Todo {
	switch {
	case at.IsZero():
		t.Start, t.Due = at, at
	case t.Start.IsZero():
		t.Due = at
	default:
		t.Start = at
		if !t.Due.IsZero() && t.Due.Seconds < at.Seconds {
			t.Due = at
		}
	}
	return t
}

// Task is a todo as its list has it. One that repeats is its first time that
// is not done.
type Task struct {
	Key  Key
	List CalendarID
	UID  string
	Todo Todo
	// Parent is the UID of the todo it is a part of, "" for none.
	Parent string
	// Assigned is where it was assigned to the user, zero for one of their own.
	Assigned ical.Assignment
	// Done is when it was done, 0 for not yet.
	Done     int64
	ReadOnly bool
	// Parts is how many todos are parts of it, and PartsDone how many of those
	// are done.
	Parts, PartsDone uint32
}

// Place is where a todo is: in a list, a part of the todo of a UID or of none,
// and after the one with the entry After among its like, 0 for first.
type Place struct {
	List   CalendarID
	Parent string
	After  int64
}

// EndOf is the place after every todo of list among tasks.
func EndOf(list CalendarID, tasks []Task) Place {
	at := Place{List: list}
	for _, t := range tasks {
		if t.List == list && t.Parent == "" {
			at.After = t.Key.Entry
		}
	}
	return at
}

// Reach is how far a delete goes. Deleting a todo that was assigned to the user
// deletes the original, in the document or the chat it is from, and no undo
// brings that back.
type Reach string

const (
	// Own is a delete of the user's own todos alone: ErrAssigned where any was
	// assigned.
	Own Reach = "own"
	// Originals is one that the user agreed to with the originals.
	Originals Reach = "originals"
)

// ReachOf is Originals for a delete that is to have them too.
func ReachOf(originals bool) Reach {
	if originals {
		return Originals
	}
	return Own
}

// Parse reports whether the originals go too.
func (r Reach) Parse() (originals bool, err error) {
	switch r {
	case Own:
		return false, nil
	case Originals:
		return true, nil
	default:
		return false, dbusx.ErrInvalidArgs.Errorf("the reach %q: want %s or %s", r, Own, Originals)
	}
}

// Remind is where the reminders of a new todo are from.
type Remind string

const (
	// RemindUsually is for a todo that nobody was asked the reminders of: it has
	// those that the user chose for every new one, and brings none.
	RemindUsually Remind = "usually"
	// RemindAsGiven is for one that has those it brings, or none at all.
	RemindAsGiven Remind = "as-given"
)

// Parse reports whether the usual reminders are to be added.
func (r Remind) Parse() (usually bool, err error) {
	switch r {
	case RemindUsually:
		return true, nil
	case RemindAsGiven:
		return false, nil
	default:
		return false, dbusx.ErrInvalidArgs.Errorf("the reminders %q: want %s or %s", r, RemindUsually, RemindAsGiven)
	}
}

// OpenTodos are the todos of a list that are not done, in its order; of every
// list that is shown for "".
func (c Client) OpenTodos(ctx context.Context, list CalendarID) ([]Task, error) {
	return ask[[]Task](ctx, c, "list the todos", "OpenTodos", list)
}

// DoneTodos are those that are, the last done first: those done before a
// Task, or the last for none.
func (c Client) DoneTodos(ctx context.Context, list CalendarID, before Task, limit uint32) ([]Task, error) {
	return ask[[]Task](ctx, c, "list the todos that are done", "DoneTodos", list, before.Done, before.Key.Entry, limit)
}

// TodosWithin are the todos planned or due in the range, done or not.
func (c Client) TodosWithin(ctx context.Context, from, to time.Time) ([]Task, error) {
	if err := CheckRange(from, to); err != nil {
		return nil, err
	}
	return ask[[]Task](ctx, c, "list the todos of some days", "TodosWithin", from.Unix(), to.Unix())
}

// Todos are the todos of keys, without those that are gone.
func (c Client) Todos(ctx context.Context, keys []Key) ([]Task, error) {
	return ask[[]Task](ctx, c, "read todos", "Todos", keys)
}

// PartsOf are the todos that are parts of one, done or not.
func (c Client) PartsOf(ctx context.Context, k Key) ([]Task, error) {
	return ask[[]Task](ctx, c, "list the parts of a todo", "PartsOf", k)
}

// SearchTodos finds todos by the beginnings of the words in what they say,
// those that are not done first.
func (c Client) SearchTodos(ctx context.Context, words string, limit uint32) ([]Task, error) {
	return ask[[]Task](ctx, c, "search the todos", "SearchTodos", words, limit)
}

// AddTodo adds a todo, to the usual list for a Place of none.
func (c Client) AddTodo(ctx context.Context, at Place, t Todo, r Remind) (Changed, error) {
	return ask[Changed](ctx, c, "add the todo "+t.Summary, "AddTodo", at, t, r)
}

// ChangeTodo changes what to has other than from, which is what the todo was
// when the user began.
func (c Client) ChangeTodo(ctx context.Context, k Key, s Scope, from, to Todo) (Changed, error) {
	return ask[Changed](ctx, c, "change the todo "+from.Summary, "ChangeTodo", k, s, from, to)
}

// SetDone checks todos off, or not any more. The parts of one are checked off
// with it, and one that repeats goes on to its next time.
func (c Client) SetDone(ctx context.Context, keys []Key, done bool) (Token, error) {
	return ask[Token](ctx, c, "check todos off", "SetDone", keys, done)
}

// PlaceTodo moves a todo, with its parts. To another list is a delete from the
// one it was in.
func (c Client) PlaceTodo(ctx context.Context, k Key, to Place, r Reach) (Changed, error) {
	return ask[Changed](ctx, c, "move a todo", "PlaceTodo", k, to, r)
}

// AssignedTodos are those of keys and of their parts that were assigned to the
// user.
func (c Client) AssignedTodos(ctx context.Context, keys []Key) ([]Task, error) {
	return ask[[]Task](ctx, c, "look which todos were assigned", "AssignedTodos", keys)
}

// DeleteTodos deletes todos, with all their times and their parts.
func (c Client) DeleteTodos(ctx context.Context, keys []Key, r Reach) (Token, error) {
	return ask[Token](ctx, c, "delete todos", "DeleteTodos", keys, r)
}
