package calendar

import (
	"context"
	"iter"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/desktop/identity"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wallclock"
	"github.com/stubbedev/lys/shell/service/calendaripc"
)

// agenda is what the operations need of the calendars.
type agenda interface {
	Now() time.Time
	Calendars(context.Context) ([]Calendar, error)
	// Between is every occurrence overlapping [from, until), by start.
	Between(ctx context.Context, from, until time.Time) ([]Event, error)
	// Follow is the event that starts next, now and whenever it is another,
	// until ctx ends.
	Follow(context.Context) iter.Seq2[Next, error]
	// Open opens a link.
	Open(link string) error
}

func onCalendar1(c *dial.Connections) op.Service[agenda] {
	return dial.Session(c, dial.Identity{Name: locale.Key("calendar-service"), Provider: identity.Name},
		func(conn *dbus.Conn) agenda { return service{calendaripc.NewClient(conn), c.SessionBus} })
}

// service is the calendars over Calendar1.
type service struct {
	calendars *calendaripc.Client
	session   func(context.Context) (*dbus.Conn, error)
}

func (service) Now() time.Time { return time.Now() }

func (s service) Calendars(ctx context.Context) ([]Calendar, error) {
	listed, err := s.calendars.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	calendars := make([]Calendar, len(listed))
	for i, c := range listed {
		calendars[i] = Calendar(c)
	}
	return calendars, nil
}

func (s service) Between(ctx context.Context, from, until time.Time) ([]Event, error) {
	listed, err := s.calendars.Between(ctx, from, until)
	if err != nil {
		return nil, err
	}
	events := make([]Event, len(listed))
	for i, e := range listed {
		attendees := make([]Person, len(e.Attendees))
		for j, a := range e.Attendees {
			attendees[j] = Person(a)
		}
		events[i] = Event{
			UID: e.UID, Summary: e.Summary, Start: e.Start, End: e.End, AllDay: e.AllDay,
			Location: e.Location, Description: e.Description, URL: e.URL, Call: e.MeetingURL,
			Attendees: attendees, Calendar: e.Calendar, Color: e.Color, Path: e.Path,
		}
	}
	return events, nil
}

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
		changes, stop, err := s.calendars.Changes(ctx)
		if err != nil {
			yield(Next{}, err)
			return
		}
		defer func() { _ = stop() }()
		for {
			now := clock.Now()
			events, err := upcoming(ctx, s)
			next := nextOf(events, now)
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
