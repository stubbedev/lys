package calendar

import (
	"cmp"
	"context"
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/lib/ical"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wallclock"
)

// agenda is what the operations need of the calendars.
type agenda interface {
	Now() time.Time
	Calendars(ctx context.Context) ([]calendarapi.Calendar, error)
	AddCalendar(ctx context.Context, n calendarapi.NewCalendar) (calendarapi.AddedCalendar, error)
	RemoveCalendar(ctx context.Context, id calendarapi.CalendarID, r calendarapi.Reach) (calendarapi.Token, error)
	Sync(ctx context.Context) error
	// Between is every occurrence overlapping [from, until), by start, without
	// its description, link and attendees.
	Between(ctx context.Context, from, until time.Time) ([]Event, error)
	Search(ctx context.Context, words string) ([]Event, error)
	// Full is events with all they have, without those that are gone.
	Full(ctx context.Context, events []Event) ([]Event, error)
	New(ctx context.Context, to calendarapi.Calendar, words string) (Changed, error)
	// Kept is an event as its calendar has it.
	Kept(ctx context.Context, e Event) (calendarapi.Event, error)
	// Change changes what to has other than from, which is what the event was.
	Change(ctx context.Context, e Event, times calendarapi.Scope, from, to calendarapi.Event, tell calendarapi.Tell) (calendarapi.Changed, error)
	Move(ctx context.Context, k calendarapi.Key, to calendarapi.CalendarID) (calendarapi.Changed, error)
	// Of is the event of a key.
	Of(ctx context.Context, k calendarapi.Key) (Event, error)
	Answer(ctx context.Context, e Event, times calendarapi.Scope, a ical.Answer, comment string) (Changed, error)
	Delete(ctx context.Context, e Event, times calendarapi.Scope, tell calendarapi.Tell) (calendarapi.Token, error)
	// Problems are the changes that did not go through.
	Problems(ctx context.Context) ([]calendarapi.Problem, error)
	Settle(ctx context.Context, id int64) (calendarapi.Token, error)
	Retry(ctx context.Context, id int64) error
	Undo(ctx context.Context, change calendarapi.Token) (calendarapi.Token, error)
	// Follow is the event that starts next, now and whenever it is another,
	// until ctx ends.
	Follow(ctx context.Context) iter.Seq2[Next, error]
	// Open opens a link.
	Open(link string) error
}

func onCalendar1(c *dial.Connections) op.Service[agenda] {
	return dial.Session(c, calendars.Service(), func(conn *dbus.Conn) agenda { return service{calendarapi.NewClient(conn), c.SessionBus} })
}

// service is the calendars over Calendar1.
type service struct {
	client  calendarapi.Client
	session func(context.Context) (*dbus.Conn, error)
}

func (service) Now() time.Time { return time.Now() }

func (s service) Calendars(ctx context.Context) ([]calendarapi.Calendar, error) {
	return s.client.Calendars(ctx)
}

func (s service) AddCalendar(ctx context.Context, n calendarapi.NewCalendar) (calendarapi.AddedCalendar, error) {
	return s.client.AddCalendar(ctx, n)
}

func (s service) RemoveCalendar(ctx context.Context, id calendarapi.CalendarID, r calendarapi.Reach) (calendarapi.Token, error) {
	return s.client.RemoveCalendar(ctx, id, r)
}

func (s service) Sync(ctx context.Context) error { return s.client.Sync(ctx) }

func (s service) Between(ctx context.Context, from, until time.Time) ([]Event, error) {
	found, err := s.client.Occurrences(ctx, from, until)
	if err != nil {
		return nil, err
	}
	return s.events(ctx, found)
}

func (s service) Search(ctx context.Context, words string) ([]Event, error) {
	found, err := s.client.Search(ctx, words, searched)
	if err != nil {
		return nil, err
	}
	return s.events(ctx, found)
}

func (s service) events(ctx context.Context, found []calendarapi.Occurrence) ([]Event, error) {
	all, err := s.client.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	names := calendars.Names(all)
	events := make([]Event, len(found))
	for i, o := range found {
		events[i] = Event{
			UID: o.UID, Summary: o.Summary, Start: o.Start.In(time.Local), End: o.End.In(time.Local), AllDay: o.Start.Kind == calendarapi.Day,
			Location: o.Location, Call: o.Call.URL, Calendar: names[o.Calendar], Color: o.Color, Answer: o.Answer,
			key: o.Key, in: o.Calendar, goes: o.Status != ical.StatusCancelled && o.Answer != ical.Declined,
		}
	}
	return events, nil
}

func (s service) Full(ctx context.Context, events []Event) ([]Event, error) {
	full := make([]Event, 0, len(events))
	for some := range slices.Chunk(events, calendarapi.MaxKeys) {
		keys := make([]calendarapi.Key, len(some))
		for i, e := range some {
			keys[i] = e.key
		}
		read, err := s.client.Details(ctx, keys)
		if err != nil {
			return nil, err
		}
		details := make(map[calendarapi.Key]calendarapi.Details, len(read))
		for _, d := range read {
			details[d.Key] = d
		}
		for _, e := range some {
			if d, ok := details[e.key]; ok {
				full = append(full, e.with(d))
			}
		}
	}
	return full, nil
}

func (e Event) with(d calendarapi.Details) Event {
	e.Description, e.URL, e.Answer = d.Event.Description, d.Event.URL, d.Answer
	for _, g := range d.Event.Guests {
		e.Attendees = append(e.Attendees, Person(g.Person))
	}
	return e
}

func (s service) New(ctx context.Context, to calendarapi.Calendar, words string) (Changed, error) {
	added, err := s.client.QuickEvent(ctx, to.ID, words, calendars.Language())
	if err != nil {
		return Changed{}, err
	}
	d, err := s.details(ctx, added.Key)
	return Changed{described(d, to.Look), calendars.Change{Undo: added.Undo}}, err
}

func (s service) Kept(ctx context.Context, e Event) (calendarapi.Event, error) {
	d, err := s.details(ctx, e.key)
	return d.Event, err
}

func (s service) Change(ctx context.Context, e Event, times calendarapi.Scope, from, to calendarapi.Event, tell calendarapi.Tell) (calendarapi.Changed, error) {
	return s.client.ChangeEvent(ctx, e.key, times, from, to, tell)
}

func (s service) Move(ctx context.Context, k calendarapi.Key, to calendarapi.CalendarID) (calendarapi.Changed, error) {
	return s.client.MoveEntry(ctx, k, to)
}

func (s service) Of(ctx context.Context, k calendarapi.Key) (Event, error) {
	d, err := s.details(ctx, k)
	if err != nil {
		return Event{}, err
	}
	all, err := s.client.Calendars(ctx)
	if err != nil {
		return Event{}, err
	}
	at := slices.IndexFunc(all, func(c calendarapi.Calendar) bool { return c.ID == d.Calendar })
	if at < 0 {
		return Event{}, calendarapi.ErrNoSuchCalendar
	}
	return described(d, all[at].Look), nil
}

func (s service) details(ctx context.Context, k calendarapi.Key) (calendarapi.Details, error) {
	read, err := s.client.Details(ctx, []calendarapi.Key{k})
	if err != nil {
		return calendarapi.Details{}, err
	}
	if len(read) == 0 {
		return calendarapi.Details{}, calendarapi.ErrNoSuchEntry
	}
	return read[0], nil
}

// described is an event in the calendar of a look.
func described(d calendarapi.Details, look calendarapi.Look) Event {
	return Event{
		UID: d.UID, Summary: d.Event.Summary, Start: d.Event.Start.In(time.Local), End: d.Event.End.In(time.Local),
		AllDay: d.Event.Start.Kind == calendarapi.Day, Location: d.Event.Location, Call: d.Call.URL,
		Calendar: look.Name, Color: cmp.Or(d.Event.Color, look.Color), key: d.Key, in: d.Calendar,
	}.with(d)
}

func (s service) Answer(ctx context.Context, e Event, times calendarapi.Scope, a ical.Answer, comment string) (Changed, error) {
	changed, err := s.client.Answer(ctx, e.key, times, a, comment)
	e.key, e.Answer = changed.Key, a
	return Changed{e, calendars.Change{Undo: changed.Undo}}, err
}

func (s service) Delete(ctx context.Context, e Event, times calendarapi.Scope, tell calendarapi.Tell) (calendarapi.Token, error) {
	return s.client.DeleteEvent(ctx, e.key, times, tell)
}

func (s service) Problems(ctx context.Context) ([]calendarapi.Problem, error) {
	return s.client.Problems(ctx)
}

func (s service) Settle(ctx context.Context, id int64) (calendarapi.Token, error) {
	return s.client.Settle(ctx, id)
}

func (s service) Undo(ctx context.Context, change calendarapi.Token) (calendarapi.Token, error) {
	return s.client.Undo(ctx, change)
}

func (s service) Retry(ctx context.Context, id int64) error { return s.client.Retry(ctx, id) }

func (s service) Open(link string) error {
	apps, target := launch.On(s.session), launch.Target(link)
	browser, err := apps.Opener(target)
	if err != nil {
		return err
	}
	return apps.Launch(browser, []launch.Target{target})
}

func (s service) Follow(ctx context.Context) iter.Seq2[Next, error] {
	return distinct.Of(s.nexts(ctx), func(n Next) Next { return n })
}

// nexts is the next event after each change of the calendars, and once the
// one before has started.
func (s service) nexts(ctx context.Context) iter.Seq2[Next, error] {
	return func(yield func(Next, error) bool) {
		ctx, cancel := context.WithCancel(ctx)
		fired := make(chan func())
		clock, err := wallclock.NewSystemClock(func(fire func()) {
			select {
			case fired <- fire:
			case <-ctx.Done():
			}
		}, wallclock.LocaltimePath)
		if err != nil {
			cancel()
			yield(Next{}, err)
			return
		}
		defer func() { _ = clock.Close() }()
		defer cancel()
		changes, stop, err := s.client.Changes(ctx)
		if err != nil {
			yield(Next{}, err)
			return
		}
		defer func() { _ = stop() }()
		for {
			now := clock.Now()
			events, err := upcoming(ctx, s)
			next := nextOf(events, now)
			if err == nil {
				next, err = nextFull(ctx, s, next)
			}
			if ctx.Err() != nil || !yield(next, err) || err != nil {
				return
			}
			again := now.AddDate(0, 0, 1)
			if next.Event != nil && next.Event.Start.Before(again) {
				again = next.Event.Start
			}
			clock.Arm(again, func() {})
			select {
			case fire := <-fired:
				fire()
			case _, more := <-changes:
				if !more {
					return
				}
			}
		}
	}
}
