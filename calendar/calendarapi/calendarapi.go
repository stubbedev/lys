// Package calendarapi is dev.stubbe.lys.Calendar1, the events, todos and
// reminders of the session as lys-calendar serves them, and the client every
// program that shows or changes one asks through.
package calendarapi

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync/standing"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	Program       = "lys-calendar"
	ClientProgram = "lys-calendar-client"

	Interface = "dev.stubbe.lys.Calendar1"
)

var ServiceAddress = dbusx.Address{Name: Interface, Path: shellbus.CalendarPath, Interface: Interface, Activatable: true}

const errorPrefix = Interface + ".Error."

var (
	ErrNoSuchCalendar = dbusx.NewNamedError(errorPrefix+"NoSuchCalendar", "no such calendar")
	ErrNoSuchEntry    = dbusx.NewNamedError(errorPrefix+"NoSuchEntry", "no such event or todo")
	// ErrReadOnly is a change of a calendar that only shows what another has.
	ErrReadOnly = dbusx.NewNamedError(errorPrefix+"ReadOnly", "the calendar cannot be changed")
	// ErrNotHeld is an event of a calendar that only has todos, or the other
	// way around.
	ErrNotHeld = dbusx.NewNamedError(errorPrefix+"NotHeld", "the calendar does not take one of these")
	// ErrScope is a change of how one time alone repeats.
	ErrScope = dbusx.NewNamedError(errorPrefix+"Scope", "one time of a series does not repeat by itself")
	// ErrChanged is an undoing of what has been changed again since.
	ErrChanged = dbusx.NewNamedError(errorPrefix+"Changed", "it has been changed since")
	// ErrNoUndo is a Token that undoes nothing any more.
	ErrNoUndo = dbusx.NewNamedError(errorPrefix+"NoUndo", "nothing to undo")
	// ErrNotInvited is an answer to what the user is not asked to.
	ErrNotInvited = dbusx.NewNamedError(errorPrefix+"NotInvited", "not invited")
	// ErrNoAddress is an invitation of a user who has no address to invite from.
	ErrNoAddress = dbusx.NewNamedError(errorPrefix+"NoAddress", "no account to invite from")
	// ErrAssigned is a delete of todos that were assigned to the user, which
	// deletes the originals, and was not told to.
	ErrAssigned = dbusx.NewNamedError(errorPrefix+"Assigned", "deleting an assigned todo deletes the original")
	// ErrTold is a change that nobody is to be told of, on a server that tells
	// them.
	ErrTold = dbusx.NewNamedError(errorPrefix+"Told", "the calendar's server tells the others by itself, and cannot be kept from it")
	// ErrOutdated is a message older than what the calendar has.
	ErrOutdated = dbusx.NewNamedError(errorPrefix+"Outdated", "older than what is known")
	// ErrNoCalendar is a file or a message that holds no calendar.
	ErrNoCalendar = dbusx.NewNamedError(errorPrefix+"NoCalendar", "no calendar in it")
)

// Token undoes one change, once.
type Token = standing.Token

// Client asks lys-calendar, which the first call starts.
type Client struct {
	conn   *dbus.Conn
	remote dbusx.Remote
}

func NewClient(conn *dbus.Conn) Client {
	return Client{conn: conn, remote: dbusx.NewRemote(conn, ServiceAddress)}
}

func ask[T any](ctx context.Context, c Client, what, method string, args ...any) (T, error) {
	out, err := dbusx.Ask[T](ctx, c.remote, method, args...)
	if err != nil {
		return out, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

func (c Client) tell(ctx context.Context, what, method string, args ...any) error {
	if err := c.remote.Call(ctx, method, nil, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// Undo undoes the change of t.
func (c Client) Undo(ctx context.Context, t Token) (Token, error) {
	return ask[Token](ctx, c, "undo a change", "Undo", t)
}

// EntriesEvent names the calendars whose events or todos changed.
type EntriesEvent struct {
	Calendars []CalendarID `dbus:"calendars"`
}

// CalendarsEvent is every calendar, once one is added, removed or stands
// otherwise.
type CalendarsEvent struct {
	Calendars []Calendar `dbus:"calendars"`
}

// RemindersEvent are the reminders that came due. Late are those of a time
// the machine slept or the service did not run, told at once, and once it
// starts those that nobody put away before.
type RemindersEvent struct {
	Reminders []Reminder `dbus:"reminders"`
	Late      bool       `dbus:"late"`
}

// SettledEvent names reminders that were put off or away.
type SettledEvent struct {
	Reminders []int64 `dbus:"reminders"`
}

var (
	EntriesChanged   = dbusx.NewSignal[EntriesEvent](Interface, "EntriesChanged")
	CalendarsChanged = dbusx.NewSignal[CalendarsEvent](Interface, "CalendarsChanged")
	RemindersDue     = dbusx.NewSignal[RemindersEvent](Interface, "RemindersDue")
	RemindersSettled = dbusx.NewSignal[SettledEvent](Interface, "RemindersSettled")
)

// Signals are what lys-calendar emits.
func Signals() []dbusx.SignalDecl {
	return []dbusx.SignalDecl{EntriesChanged, CalendarsChanged, RemindersDue, RemindersSettled}
}

// Changes ticks after every change of an entry or a calendar, and once
// lys-calendar was started again, until ctx or stop ends it.
func (c Client) Changes(ctx context.Context) (<-chan struct{}, func() error, error) {
	return dbusx.Ticks(ctx, c.conn, dbusx.FromOwner(ServiceAddress.Name), "the calendars", func(tick func()) []dbusx.Route {
		return []dbusx.Route{
			dbusx.On(EntriesChanged, ServiceAddress.Path, func(EntriesEvent, dbus.Sequence) error { tick(); return nil }),
			dbusx.On(CalendarsChanged, ServiceAddress.Path, func(CalendarsEvent, dbus.Sequence) error { tick(); return nil }),
			dbusx.OnOwnerChange(ServiceAddress.Name, func(_, owner string, _ dbus.Sequence) error {
				if owner != "" {
					tick()
				}
				return nil
			}),
		}
	})
}
