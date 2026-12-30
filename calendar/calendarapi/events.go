package calendarapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
)

// What is asked for at once at most.
const (
	// MaxRange is the longest time occurrences are listed for.
	MaxRange = 366 * 24 * time.Hour
	// MaxTimes is how many times of one series are listed.
	MaxTimes = 1000
	// MaxKeys is how many entries are asked about or changed.
	MaxKeys = 500
	// MaxFound is how many entries a search finds.
	MaxFound = 200
	// MaxFile is the largest file or message that is read, in bytes.
	MaxFile = 16 << 20
)

// CheckRange refuses a time that nothing is listed for.
func CheckRange(from, to time.Time) error {
	switch {
	case !to.After(from):
		return dbusx.ErrInvalidArgs.Errorf("the end is not after the start")
	case to.Sub(from) > MaxRange:
		return dbusx.ErrInvalidArgs.Errorf("the time is longer than %d days", MaxRange/(24*time.Hour))
	}
	return nil
}

// Key names one time of an event or a todo: which, and when its series has it.
// It is also the key of one that does not repeat.
type Key struct {
	Entry int64
	Time  Moment
}

// Call is a meeting that a link joins, "" for none, and the service it is of.
type Call struct{ URL, Service string }

// Occurrence is one time of an event, as a list or a view shows it.
type Occurrence struct {
	Key      Key
	Calendar CalendarID
	UID      string
	Summary  string
	Location string
	// Color is the event's own, or else its calendar's.
	Color      string
	Start, End Moment
	Status     ical.Status
	// Answer is what the user said to the invitation, "" for none.
	Answer  ical.Answer
	Guests  int64
	Free    bool
	Private bool
	Repeats bool
	Call    Call
}

// Tentative reports one that may not take place, or that the user may not go
// to.
func (o Occurrence) Tentative() bool {
	return o.Status == ical.StatusTentative || o.Answer == ical.Tentative || o.Answer == ical.AnswerNeeded
}

// Person is who organises an event or comes to it.
type Person struct{ Name, Address string }

// Guest is a person who is invited, and what they answered.
type Guest struct {
	Person Person
	Answer ical.Answer
	Role   ical.Role
	Type   ical.UserType
}

// Alarm is when to be reminded: at a time, or, for none, so many days and
// seconds after the start or, FromEnd, the end; before it where they are below
// 0.
type Alarm struct {
	At      Moment
	Days    int64
	Seconds int64
	FromEnd bool
}

// Event is what the user can say of an event.
type Event struct {
	Summary, Location, Description, URL string
	Color                               string
	Start, End                          Moment
	// Rule is how it repeats, as iCalendar has it (ical.ParseRule), "" for not.
	Rule       string
	Guests     []Guest
	Alarms     []Alarm
	Categories []string
	Status     ical.Status
	Privacy    ical.Privacy
	Free       bool
	// Travel is how many seconds it takes to get there. Reminders are so much
	// earlier.
	Travel int64
}

// Details is an event in full.
type Details struct {
	Key       Key
	Calendar  CalendarID
	UID       string
	Event     Event
	Organizer Person
	// Mine is an event the user organises, or that nobody does.
	Mine    bool
	Answer  ical.Answer
	Repeats bool
	Call    Call
	// ReadOnly is one that cannot be changed.
	ReadOnly bool
	// Told is one whose server tells its guests of a change, or, where it is
	// not Mine, its organizer that it was deleted, whatever is asked.
	Told bool
}

// Scope is which times of a series a change is of.
type Scope string

const (
	This  Scope = "this"
	Later Scope = "later"
	All   Scope = "all"
)

// Values are the scopes.
func (Scope) Values() []string { return []string{string(This), string(Later), string(All)} }

// Parse is the scope as lib/ical has it.
func (s Scope) Parse() (ical.Scope, error) {
	switch s {
	case This:
		return ical.This, nil
	case Later:
		return ical.ThisAndLater, nil
	case All:
		return ical.All, nil
	default:
		return 0, dbusx.ErrInvalidArgs.Errorf("the scope %q: want %s, %s or %s", s, This, Later, All)
	}
}

// Tell is whether the guests of an event are told of a change.
type Tell string

const (
	TellGuests Tell = "guests"
	TellNobody Tell = "nobody"
)

// Values are whom a change can be told to.
func (Tell) Values() []string { return []string{string(TellGuests), string(TellNobody)} }

// Parse reports whether the guests are told.
func (t Tell) Parse() (bool, error) {
	switch t {
	case TellGuests:
		return true, nil
	case TellNobody:
		return false, nil
	default:
		return false, dbusx.ErrInvalidArgs.Errorf("whom to tell %q: want %s or %s", t, TellGuests, TellNobody)
	}
}

// Changed is what was added or changed, as it is now, and what undoes it.
type Changed struct {
	Key  Key
	Undo Token
}

// Occurrences are the times of events that are, for some of their length, in
// the range, by when they start; of a series of more than MaxTimes, the first
// of those. Hidden calendars are left out.
func (c Client) Occurrences(ctx context.Context, from, to time.Time) ([]Occurrence, error) {
	if err := CheckRange(from, to); err != nil {
		return nil, err
	}
	return ask[[]Occurrence](ctx, c, "list the events", "Occurrences", from.Unix(), to.Unix())
}

// Next is the first event to start after a time within MaxRange that is not
// of whole days, nor called off or declined; false for none.
func (c Client) Next(ctx context.Context, after time.Time) (Occurrence, bool, error) {
	found, err := ask[[]Occurrence](ctx, c, "find the next event", "Next", after.Unix())
	if err != nil || len(found) == 0 {
		return Occurrence{}, false, err
	}
	return found[0], true, nil
}

// Details are the events of keys, without those that are gone.
func (c Client) Details(ctx context.Context, keys []Key) ([]Details, error) {
	return ask[[]Details](ctx, c, "read events", "Details", keys)
}

// ByUID are the keys of the events and todos that a UID names, a link's to
// one of them.
func (c Client) ByUID(ctx context.Context, uid string) ([]Key, error) {
	return ask[[]Key](ctx, c, "find "+uid, "ByUID", uid)
}

// Search finds events by the beginnings of the words in what they say, the
// next time of each, those to come first.
func (c Client) Search(ctx context.Context, words string, limit uint32) ([]Occurrence, error) {
	return ask[[]Occurrence](ctx, c, fmt.Sprintf("search the events for %q", words), "Search", words, limit)
}

// Found is what Find found.
type Found struct {
	Events []Occurrence
	Todos  []Task
	// Instead is what was searched for instead of what was typed, "" for
	// nothing else.
	Instead string
}

// Find is Search and SearchTodos for what a person types: where they find too
// little it takes a word that no entry has for a mistyped one, and then for a
// part of others. Limit is how many of each there are at most.
func (c Client) Find(ctx context.Context, words string, limit uint32) (Found, error) {
	return ask[Found](ctx, c, fmt.Sprintf("find events and todos by %q", words), "Find", words, limit)
}

// AddEvent adds an event to a calendar, "" for the usual one.
func (c Client) AddEvent(ctx context.Context, to CalendarID, e Event, tell Tell) (Changed, error) {
	return ask[Changed](ctx, c, "add the event "+e.Summary, "AddEvent", to, e, tell)
}

// ChangeEvent changes what to has other than from, which is what the event
// was when the user began.
func (c Client) ChangeEvent(ctx context.Context, k Key, s Scope, from, to Event, tell Tell) (Changed, error) {
	return ask[Changed](ctx, c, "change the event "+from.Summary, "ChangeEvent", k, s, from, to, tell)
}

// MoveEntry moves an event or a todo, all of it, to another calendar.
func (c Client) MoveEntry(ctx context.Context, k Key, to CalendarID) (Changed, error) {
	return ask[Changed](ctx, c, "move to the calendar "+string(to), "MoveEntry", k, to)
}

// DeleteEvent deletes an event, or some times of it; one that others are
// invited to is called off for those told. Like AddEvent and ChangeEvent it is
// ErrTold for nobody to be told where the server tells them all the same.
func (c Client) DeleteEvent(ctx context.Context, k Key, s Scope, tell Tell) (Token, error) {
	return ask[Token](ctx, c, "delete an event", "DeleteEvent", k, s, tell)
}

// Taken is a time that somebody is busy.
type Taken struct {
	Start, End int64
	How        ical.Busyness
}

// Busy is when somebody is busy. Error is why it is not known, "" where it is.
type Busy struct {
	Address string
	Taken   []Taken
	Error   string
}

// Busy is when people are busy in the range, by their address, "" for the
// user.
func (c Client) Busy(ctx context.Context, people []string, from, to time.Time) ([]Busy, error) {
	if err := CheckRange(from, to); err != nil {
		return nil, err
	}
	return ask[[]Busy](ctx, c, "ask who is busy", "Busy", people, from.Unix(), to.Unix())
}

// Imported is what a file brought: how many entries, and what takes them out
// again.
type Imported struct {
	Entries int64
	Undo    Token
}

func checkFile(b []byte) error {
	if len(b) > MaxFile {
		return dbusx.ErrInvalidArgs.Errorf("the file is larger than %d MiB", MaxFile>>20)
	}
	return nil
}

// Import adds what an .ics file has to a calendar, "" for the usual one. What
// the calendar has already is changed to be as in the file.
func (c Client) Import(ctx context.Context, to CalendarID, file []byte) (Imported, error) {
	if err := checkFile(file); err != nil {
		return Imported{}, err
	}
	return ask[Imported](ctx, c, "import a calendar", "Import", to, file)
}

// Export is a calendar as an .ics file.
func (c Client) Export(ctx context.Context, id CalendarID) ([]byte, error) {
	return ask[[]byte](ctx, c, "export the calendar "+string(id), "Export", id)
}

// ExportEntries are events and todos, whole, as an .ics file.
func (c Client) ExportEntries(ctx context.Context, keys []Key) ([]byte, error) {
	if len(keys) == 0 {
		return nil, errors.New("export: no entries were given")
	}
	return ask[[]byte](ctx, c, "export events", "ExportEntries", keys)
}
