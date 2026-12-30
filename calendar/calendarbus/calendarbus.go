// Package calendarbus serves the calendars on the session bus as
// dev.stubbe.lys.Calendar1.
package calendarbus

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Serve answers for s until release, or fails with dbusx.ErrNameTaken where
// another does.
func Serve(conn *dbus.Conn, s *service.Service) (release func(), err error) {
	at := calendarapi.ServiceAddress
	release, err = dbusx.Serve(conn, dbusx.Service{Name: at.Name, Path: at.Path, Interface: at.Interface, Methods: methods{s}, Signals: calendarapi.Signals()})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", at.Name, err)
	}
	return release, nil
}

// Signals tells the bus of what changes. One that could not be sent is told to
// Failed.
type Signals struct {
	Conn   *dbus.Conn
	Failed func(error)
}

func emit[E any](s Signals, signal dbusx.Signal[E], e E) {
	if err := signal.Emit(s.Conn, calendarapi.ServiceAddress.Path, e); err != nil {
		s.Failed(err)
	}
}

// Entries implements service.Signals.
func (s Signals) Entries(changed []calendarapi.CalendarID) {
	emit(s, calendarapi.EntriesChanged, calendarapi.EntriesEvent{Calendars: changed})
}

// Calendars implements service.Signals.
func (s Signals) Calendars(all []calendarapi.Calendar) {
	emit(s, calendarapi.CalendarsChanged, calendarapi.CalendarsEvent{Calendars: all})
}

// Reminders implements service.Signals.
func (s Signals) Reminders(e calendarapi.RemindersEvent) { emit(s, calendarapi.RemindersDue, e) }

// Settled implements service.Signals.
func (s Signals) Settled(ids []int64) {
	emit(s, calendarapi.RemindersSettled, calendarapi.SettledEvent{Reminders: ids})
}

// within answers what is asked of a range.
func within[T any](from, to int64, do func(ctx context.Context, from, to time.Time) (T, error)) (T, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (T, error) {
		return do(ctx, time.Unix(from, 0), time.Unix(to, 0))
	})
}

// among answers what is asked of keys.
func among[T any](keys []calendarapi.Key, do func(context.Context, []calendarapi.Key) (T, error)) (T, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (T, error) { return do(ctx, keys) })
}

// told answers a change of some times of a series whose guests may be told.
func told[T any](s calendarapi.Scope, t calendarapi.Tell, do func(context.Context, ical.Scope, bool) (T, error)) (T, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (T, error) {
		var none T
		scope, err := s.Parse()
		if err != nil {
			return none, err
		}
		tell, err := t.Parse()
		if err != nil {
			return none, err
		}
		return do(ctx, scope, tell)
	})
}

// scoped answers a change of some times of a series.
func scoped[T any](s calendarapi.Scope, do func(context.Context, ical.Scope) (T, error)) (T, *dbus.Error) {
	return told(s, calendarapi.TellNobody, func(ctx context.Context, scope ical.Scope, _ bool) (T, error) { return do(ctx, scope) })
}

type methods struct{ s *service.Service }

func (m methods) Undo(t calendarapi.Token) (calendarapi.Token, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Token, error) { return m.s.Undo(ctx, t) })
}

func (m methods) Calendars() ([]calendarapi.Calendar, *dbus.Error) {
	return dbusx.Answer(m.s.Calendars)
}

func (m methods) AddCalendar(n calendarapi.NewCalendar) (calendarapi.AddedCalendar, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.AddedCalendar, error) { return m.s.AddCalendar(ctx, n) })
}

func (m methods) SetLook(id calendarapi.CalendarID, from, to calendarapi.Look) (calendarapi.Token, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Token, error) { return m.s.SetLook(ctx, id, from, to) })
}

func (m methods) RemoveCalendar(id calendarapi.CalendarID, r calendarapi.Reach) (calendarapi.Token, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Token, error) { return m.s.RemoveCalendar(ctx, id, r) })
}

func (m methods) SetDefault(id calendarapi.CalendarID, of calendarapi.Holds) (calendarapi.Token, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Token, error) { return m.s.SetDefault(ctx, id, of) })
}

func (m methods) Sync() *dbus.Error { return dbusx.Obey(m.s.Sync) }

func (m methods) Problems() ([]calendarapi.Problem, *dbus.Error) { return dbusx.Answer(m.s.Problems) }

func (m methods) Settle(id int64) (calendarapi.Token, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Token, error) { return m.s.Settle(ctx, id) })
}

func (m methods) Retry(id int64) *dbus.Error {
	return dbusx.Obey(func(ctx context.Context) error { return m.s.Retry(ctx, id) })
}

func (m methods) Occurrences(from, to int64) ([]calendarapi.Occurrence, *dbus.Error) {
	return within(from, to, m.s.Occurrences)
}

func (m methods) Next(after int64) ([]calendarapi.Occurrence, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) ([]calendarapi.Occurrence, error) { return m.s.Next(ctx, time.Unix(after, 0)) })
}

func (m methods) Details(keys []calendarapi.Key) ([]calendarapi.Details, *dbus.Error) {
	return among(keys, m.s.Details)
}

func (m methods) ByUID(uid string) ([]calendarapi.Key, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) ([]calendarapi.Key, error) { return m.s.ByUID(ctx, uid) })
}

func (m methods) Search(words string, limit uint32) ([]calendarapi.Occurrence, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) ([]calendarapi.Occurrence, error) { return m.s.Search(ctx, words, limit) })
}

func (m methods) Find(words string, limit uint32) (calendarapi.Found, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Found, error) { return m.s.Find(ctx, words, limit) })
}

func (m methods) AddEvent(to calendarapi.CalendarID, e calendarapi.Event, t calendarapi.Tell) (calendarapi.Changed, *dbus.Error) {
	return told(calendarapi.All, t, func(ctx context.Context, _ ical.Scope, tell bool) (calendarapi.Changed, error) {
		return m.s.AddEvent(ctx, to, e, tell)
	})
}

func (m methods) QuickEvent(to calendarapi.CalendarID, words, locale string) (calendarapi.Changed, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Changed, error) { return m.s.QuickEvent(ctx, to, words, locale) })
}

func (m methods) ChangeEvent(k calendarapi.Key, s calendarapi.Scope, from, to calendarapi.Event, t calendarapi.Tell) (calendarapi.Changed, *dbus.Error) {
	return told(s, t, func(ctx context.Context, scope ical.Scope, tell bool) (calendarapi.Changed, error) {
		return m.s.ChangeEvent(ctx, k, scope, from, to, tell)
	})
}

func (m methods) MoveEntry(k calendarapi.Key, to calendarapi.CalendarID) (calendarapi.Changed, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Changed, error) { return m.s.MoveEntry(ctx, k, to) })
}

func (m methods) DeleteEvent(k calendarapi.Key, s calendarapi.Scope, t calendarapi.Tell) (calendarapi.Token, *dbus.Error) {
	return told(s, t, func(ctx context.Context, scope ical.Scope, tell bool) (calendarapi.Token, error) {
		return m.s.DeleteEvent(ctx, k, scope, tell)
	})
}

func (m methods) Busy(people []string, from, to int64) ([]calendarapi.Busy, *dbus.Error) {
	return within(from, to, func(ctx context.Context, first, last time.Time) ([]calendarapi.Busy, error) {
		return m.s.Busy(ctx, people, first, last)
	})
}

func (m methods) Import(to calendarapi.CalendarID, file []byte) (calendarapi.Imported, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Imported, error) { return m.s.Import(ctx, to, file) })
}

func (m methods) Export(id calendarapi.CalendarID) ([]byte, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) ([]byte, error) { return m.s.Export(ctx, id) })
}

func (m methods) ExportEntries(keys []calendarapi.Key) ([]byte, *dbus.Error) {
	return among(keys, m.s.ExportEntries)
}

func (m methods) Invitation(message []byte) (calendarapi.Invitation, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Invitation, error) { return m.s.Invitation(ctx, message) })
}

func (m methods) Receive(message []byte) *dbus.Error {
	return dbusx.Obey(func(ctx context.Context) error { return m.s.Receive(ctx, message) })
}

func (m methods) AnswerMessage(message []byte, to calendarapi.CalendarID, a ical.Answer, comment string) (calendarapi.Changed, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Changed, error) {
		return m.s.AnswerMessage(ctx, message, to, a, comment)
	})
}

func (m methods) Answer(k calendarapi.Key, s calendarapi.Scope, a ical.Answer, comment string) (calendarapi.Changed, *dbus.Error) {
	return scoped(s, func(ctx context.Context, scope ical.Scope) (calendarapi.Changed, error) {
		return m.s.Answer(ctx, k, scope, a, comment)
	})
}

func (m methods) Unanswered() ([]calendarapi.Occurrence, *dbus.Error) {
	return dbusx.Answer(m.s.Unanswered)
}

func (m methods) Due() ([]calendarapi.Reminder, *dbus.Error) { return dbusx.Answer(m.s.Due) }

func (m methods) Snooze(ids []int64, until int64) *dbus.Error {
	return dbusx.Obey(func(ctx context.Context) error { return m.s.Snooze(ctx, ids, time.Unix(until, 0)) })
}

func (m methods) Dismiss(ids []int64) *dbus.Error {
	return dbusx.Obey(func(ctx context.Context) error { return m.s.Dismiss(ctx, ids) })
}

func (m methods) OpenTodos(list calendarapi.CalendarID) ([]calendarapi.Task, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) ([]calendarapi.Task, error) { return m.s.OpenTodos(ctx, list) })
}

func (m methods) DoneTodos(list calendarapi.CalendarID, before, entry int64, limit uint32) ([]calendarapi.Task, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) ([]calendarapi.Task, error) {
		return m.s.DoneTodos(ctx, list, time.Unix(before, 0), entry, limit)
	})
}

func (m methods) TodosWithin(from, to int64) ([]calendarapi.Task, *dbus.Error) {
	return within(from, to, m.s.TodosWithin)
}

func (m methods) Todos(keys []calendarapi.Key) ([]calendarapi.Task, *dbus.Error) {
	return among(keys, m.s.Todos)
}

func (m methods) PartsOf(k calendarapi.Key) ([]calendarapi.Task, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) ([]calendarapi.Task, error) { return m.s.PartsOf(ctx, k) })
}

func (m methods) SearchTodos(words string, limit uint32) ([]calendarapi.Task, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) ([]calendarapi.Task, error) { return m.s.SearchTodos(ctx, words, limit) })
}

func (m methods) AddTodo(at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Changed, error) { return m.s.AddTodo(ctx, at, t, r) })
}

func (m methods) QuickTodo(at calendarapi.Place, words, locale string) (calendarapi.Changed, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Changed, error) { return m.s.QuickTodo(ctx, at, words, locale) })
}

func (m methods) ChangeTodo(k calendarapi.Key, s calendarapi.Scope, from, to calendarapi.Todo) (calendarapi.Changed, *dbus.Error) {
	return scoped(s, func(ctx context.Context, scope ical.Scope) (calendarapi.Changed, error) {
		return m.s.ChangeTodo(ctx, k, scope, from, to)
	})
}

func (m methods) SetDone(keys []calendarapi.Key, done bool) (calendarapi.Token, *dbus.Error) {
	return among(keys, func(ctx context.Context, keys []calendarapi.Key) (calendarapi.Token, error) {
		return m.s.SetDone(ctx, keys, done)
	})
}

func (m methods) PlaceTodo(k calendarapi.Key, to calendarapi.Place, r calendarapi.Reach) (calendarapi.Changed, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (calendarapi.Changed, error) { return m.s.PlaceTodo(ctx, k, to, r) })
}

func (m methods) AssignedTodos(keys []calendarapi.Key) ([]calendarapi.Task, *dbus.Error) {
	return among(keys, m.s.AssignedTodos)
}

func (m methods) DeleteTodos(keys []calendarapi.Key, r calendarapi.Reach) (calendarapi.Token, *dbus.Error) {
	return among(keys, func(ctx context.Context, keys []calendarapi.Key) (calendarapi.Token, error) {
		return m.s.DeleteTodos(ctx, keys, r)
	})
}
