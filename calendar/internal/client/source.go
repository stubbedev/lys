package client

import (
	"context"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/ical"
)

// Calendars is what the sidebar asks for.
type Calendars interface {
	Calendars(ctx context.Context) ([]calendarapi.Calendar, error)
	SetLook(ctx context.Context, id calendarapi.CalendarID, from, to calendarapi.Look) (calendarapi.Token, error)
	Sync(ctx context.Context) error
}

// Events is what the views show and change of events.
type Events interface {
	Occurrences(ctx context.Context, from, to time.Time) ([]calendarapi.Occurrence, error)
	Details(ctx context.Context, keys []calendarapi.Key) ([]calendarapi.Details, error)
	AddEvent(ctx context.Context, to calendarapi.CalendarID, e calendarapi.Event, tell calendarapi.Tell) (calendarapi.Changed, error)
	ChangeEvent(ctx context.Context, k calendarapi.Key, s calendarapi.Scope, from, to calendarapi.Event, tell calendarapi.Tell) (calendarapi.Changed, error)
	MoveEntry(ctx context.Context, k calendarapi.Key, to calendarapi.CalendarID) (calendarapi.Changed, error)
	DeleteEvent(ctx context.Context, k calendarapi.Key, s calendarapi.Scope, tell calendarapi.Tell) (calendarapi.Token, error)
}

// Todos is what the views show and change of todos.
type Todos interface {
	Todos(ctx context.Context, keys []calendarapi.Key) ([]calendarapi.Task, error)
	TodosWithin(ctx context.Context, from, to time.Time) ([]calendarapi.Task, error)
	OpenTodos(ctx context.Context, list calendarapi.CalendarID) ([]calendarapi.Task, error)
	DoneTodos(ctx context.Context, list calendarapi.CalendarID, before calendarapi.Task, limit uint32) ([]calendarapi.Task, error)
	PartsOf(ctx context.Context, k calendarapi.Key) ([]calendarapi.Task, error)
	AddTodo(ctx context.Context, at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error)
	ChangeTodo(ctx context.Context, k calendarapi.Key, s calendarapi.Scope, from, to calendarapi.Todo) (calendarapi.Changed, error)
	PlaceTodo(ctx context.Context, k calendarapi.Key, to calendarapi.Place, r calendarapi.Reach) (calendarapi.Changed, error)
	AssignedTodos(ctx context.Context, keys []calendarapi.Key) ([]calendarapi.Task, error)
	DeleteTodos(ctx context.Context, keys []calendarapi.Key, r calendarapi.Reach) (calendarapi.Token, error)
	SetDone(ctx context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error)
}

// Invitations is what the window asks and answers other people.
type Invitations interface {
	Answer(ctx context.Context, k calendarapi.Key, s calendarapi.Scope, a ical.Answer, comment string) (calendarapi.Changed, error)
	Busy(ctx context.Context, people []string, from, to time.Time) ([]calendarapi.Busy, error)
	Invitation(ctx context.Context, message []byte) (calendarapi.Invitation, error)
	Receive(ctx context.Context, message []byte) error
	AnswerMessage(ctx context.Context, message []byte, to calendarapi.CalendarID, a ical.Answer, comment string) (calendarapi.Changed, error)
}

// Exchange is what the window brings in, gives out and looks up.
type Exchange interface {
	ByUID(ctx context.Context, uid string) ([]calendarapi.Key, error)
	Import(ctx context.Context, to calendarapi.CalendarID, file []byte) (calendarapi.Imported, error)
	Export(ctx context.Context, id calendarapi.CalendarID) ([]byte, error)
	AddCalendar(ctx context.Context, n calendarapi.NewCalendar) (calendarapi.AddedCalendar, error)
	Search(ctx context.Context, words string, limit uint32) ([]calendarapi.Occurrence, error)
	SearchTodos(ctx context.Context, words string, limit uint32) ([]calendarapi.Task, error)
}

// Problems is what the window asks of changes that did not go through.
type Problems interface {
	Problems(ctx context.Context) ([]calendarapi.Problem, error)
	Settle(ctx context.Context, id int64) (calendarapi.Token, error)
	Retry(ctx context.Context, id int64) error
}

// History takes changes back.
type History interface {
	Undo(ctx context.Context, t calendarapi.Token) (calendarapi.Token, error)
}

// Service is lys-calendar as the window asks it.
type Service interface {
	Calendars
	Events
	Todos
	Invitations
	Exchange
	Problems
	History
}

// Accounts names the accounts calendars are of.
type Accounts interface {
	Accounts(ctx context.Context) ([]accountsapi.Account, error)
}

// one is the only one of what was looked up by one key.
func one[T any](found []T, err error) (T, error) {
	var none T
	switch {
	case err != nil:
		return none, err
	case len(found) == 0:
		return none, calendarapi.ErrNoSuchEntry
	default:
		return found[0], nil
	}
}
