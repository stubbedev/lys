package calendarapi

import (
	"context"
	"time"

	"github.com/stubbedev/lys/lib/itemsync/standing"
)

// CalendarID names a calendar for as long as there is one.
type CalendarID string

// Kind is where a calendar is kept.
type Kind = standing.Kind

const (
	// Local is kept by lys-calendar alone.
	Local = standing.Local
	// Folder is a folder of .ics files.
	Folder Kind = "ics-folder"
	// Subscription is a file on the web, read now and then.
	Subscription Kind = "subscription"
	// Contacts has the birthdays and anniversaries of the user's contacts.
	Contacts Kind = "contacts"
	// Online is on the server of an account.
	Online = standing.Online
)

// State is how a calendar stands with where it is kept.
type State = standing.State

const (
	Ready   = standing.Ready
	Syncing = standing.Syncing
	Offline = standing.Offline
	SignIn  = standing.SignIn
)

// Look is what the user chose of a calendar: its name, its colour as CSS has
// one, whether it is shown, and where it is among the others.
type Look struct {
	Name  string
	Color string
	Shown bool
	Order int32
}

// Holds is what a calendar takes.
type Holds struct{ Events, Todos bool }

// Teller is who tells the guests of the events of a calendar what changes.
type Teller string

const (
	// Asked is lys-calendar, which tells them or nobody, as a change says.
	Asked Teller = "asked"
	// Server is the server, which tells them of every change.
	Server Teller = "by-server"
	// ServerUnlessKept is the server too, but nobody is told of an event for
	// as long as each of its changes says so from the first.
	ServerUnlessKept Teller = "by-server-unless-kept"
)

// Calendar is one calendar, or, of todos, a list.
type Calendar struct {
	ID   CalendarID
	Kind Kind
	Look Look
	// Account is the id of the account it is of, "" for none.
	Account string
	// Place is the folder or the address it is read from, "" for others.
	Place    string
	Holds    Holds
	ReadOnly bool
	Teller   Teller
	// ForEvents and ForTodos are the calendars that new ones go to.
	ForEvents, ForTodos bool
	State               State
	// Error is why it is Offline, in words.
	Error string
	// Waiting is how many changes were not sent yet.
	Waiting int32
}

// ForNewEvents is the one of calendars that a new event goes to, false where
// none can take it.
func ForNewEvents(calendars []Calendar) (Calendar, bool) {
	return usual(calendars, func(c Calendar) (is, can bool) { return c.ForEvents, c.Holds.Events })
}

// ForNewTodos is the one of calendars that a new todo goes to, false where none
// can take it.
func ForNewTodos(calendars []Calendar) (Calendar, bool) {
	return usual(calendars, func(c Calendar) (is, can bool) { return c.ForTodos, c.Holds.Todos })
}

// usual is the calendar that is the usual one, or else the first that can be.
func usual(calendars []Calendar, check func(Calendar) (is, can bool)) (Calendar, bool) {
	first := -1
	for i, c := range calendars {
		is, can := check(c)
		if is {
			return c, true
		}
		if first < 0 && can && !c.ReadOnly {
			first = i
		}
	}
	if first < 0 {
		return Calendar{}, false
	}
	return calendars[first], true
}

// NewCalendar is a calendar to add. Place is the folder of a Folder and the
// address of a Subscription; Account the account of an Online one.
type NewCalendar struct {
	Kind    Kind
	Name    string
	Color   string
	Place   string
	Account string
	Holds   Holds
}

// AddedCalendar is a calendar that was added, and what takes it away again.
type AddedCalendar struct {
	ID   CalendarID
	Undo Token
}

// Calendars are all calendars, by account and in the user's order.
func (c Client) Calendars(ctx context.Context) ([]Calendar, error) {
	return ask[[]Calendar](ctx, c, "list the calendars", "Calendars")
}

func (c Client) AddCalendar(ctx context.Context, n NewCalendar) (AddedCalendar, error) {
	return ask[AddedCalendar](ctx, c, "add the calendar "+n.Name, "AddCalendar", n)
}

// SetLook makes the calendar look as to in what that has other than from.
func (c Client) SetLook(ctx context.Context, id CalendarID, from, to Look) (Token, error) {
	return ask[Token](ctx, c, "change the calendar "+from.Name, "SetLook", id, from, to)
}

// RemoveCalendar takes the calendar away: a Local one with all it has, an
// Online one from its server too, and of the others only the showing.
func (c Client) RemoveCalendar(ctx context.Context, id CalendarID, r Reach) (Token, error) {
	return ask[Token](ctx, c, "remove the calendar "+string(id), "RemoveCalendar", id, r)
}

// SetDefault has new events, todos or both go to the calendar.
func (c Client) SetDefault(ctx context.Context, id CalendarID, of Holds) (Token, error) {
	return ask[Token](ctx, c, "make the calendar "+string(id)+" the usual one", "SetDefault", id, of)
}

// Sync has every calendar looked at now, and what waits sent.
func (c Client) Sync(ctx context.Context) error {
	return c.tell(ctx, "sync the calendars", "Sync")
}

// ProblemKind is what became of a change that did not go as it was made. Entry
// is what the kinds call the item.
type ProblemKind = standing.ProblemKind

const (
	Refused  = standing.Refused
	Copied   = standing.Copied
	Revived  = standing.Revived
	Restored = standing.Restored
	// Unsent is a message to guests or an organizer that could not be sent yet.
	Unsent ProblemKind = "unsent"
)

// Problem is a change that did not go as it was made. Entry is what it is of, a
// Todo or else an event, and zero for what is not there any more. Text is what
// the server said, in its words, and At when it was, or when an Unsent one is
// sent again.
type Problem struct {
	ID       int64
	Kind     ProblemKind
	Calendar CalendarID
	Entry    Key
	Todo     bool
	Summary  string
	Text     string
	At       int64
}

func (p Problem) When() time.Time { return time.Unix(p.At, 0) }

// Problems are those nobody settled yet, the newest first.
func (c Client) Problems(ctx context.Context) ([]Problem, error) {
	return ask[[]Problem](ctx, c, "list the changes that did not go through", "Problems")
}

// CanRetry reports whether there is something to send again.
func (p Problem) CanRetry() bool { return p.Kind == Refused || p.Kind == Unsent }

// Settle is done with a problem: a Refused change or an Unsent message is given
// up, and any other was only to be known. The token brings a Refused change
// back; there is none for others.
func (c Client) Settle(ctx context.Context, id int64) (Token, error) {
	return ask[Token](ctx, c, "settle a change that did not go through", "Settle", id)
}

// Retry sends a Refused change or an Unsent message again.
func (c Client) Retry(ctx context.Context, id int64) error {
	return c.tell(ctx, "send a change again", "Retry", id)
}
