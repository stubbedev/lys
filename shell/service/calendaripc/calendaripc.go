// Package calendaripc is dev.stubbe.lys.Calendar1: the events of the
// configured calendars, which the running shell has read, for another
// process (`lysctl calendar`).
package calendaripc

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the calendar service's interface.
const Interface = calendarapi.Interface

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.CalendarPath, Interface: Interface}

// MaxRange is the longest time events are listed for at once.
const MaxRange = 366 * 24 * time.Hour

// Changed is emitted when an event or a calendar changed.
var Changed = dbusx.NewSignal[struct{}](Interface, "Changed")

// Calendar is a configured calendar.
type Calendar struct {
	Name   string
	Color  string
	Folder string
}

// Attendee is somebody an event names, with their address.
type Attendee struct {
	Name, Address string
}

// Event is one occurrence of an event.
type Event struct {
	UID         string
	Summary     string
	Start, End  time.Time
	AllDay      bool
	Location    string
	Description string
	URL         string
	// MeetingURL joins the call of the event, "" without one.
	MeetingURL string
	Attendees  []Attendee
	Calendar   string
	Color      string
	// Path is the file the event is in.
	Path string
}

// sent is an Event on the bus, its times in seconds since 1970.
type sent struct {
	UID, Summary          string
	Start, End            int64
	AllDay                bool
	Location, Description string
	URL, MeetingURL       string
	Attendees             []Attendee
	Calendar, Color, Path string
}

func sentEvents(events []Event) []sent {
	out := make([]sent, len(events))
	for i, e := range events {
		out[i] = sent{
			UID: e.UID, Summary: e.Summary, Start: e.Start.Unix(), End: e.End.Unix(), AllDay: e.AllDay,
			Location: e.Location, Description: e.Description, URL: e.URL, MeetingURL: e.MeetingURL,
			Attendees: e.Attendees, Calendar: e.Calendar, Color: e.Color, Path: e.Path,
		}
	}
	return out
}

func received(events []sent) []Event {
	out := make([]Event, len(events))
	for i, e := range events {
		out[i] = Event{
			UID: e.UID, Summary: e.Summary, Start: time.Unix(e.Start, 0), End: time.Unix(e.End, 0), AllDay: e.AllDay,
			Location: e.Location, Description: e.Description, URL: e.URL, MeetingURL: e.MeetingURL,
			Attendees: e.Attendees, Calendar: e.Calendar, Color: e.Color, Path: e.Path,
		}
	}
	return out
}

// CheckRange refuses a time that events are not listed for.
func CheckRange(from, until time.Time) error {
	switch {
	case !until.After(from):
		return errors.New("the end is not after the start")
	case until.Sub(from) > MaxRange:
		return fmt.Errorf("the time is longer than %d days", MaxRange/(24*time.Hour))
	}
	return nil
}

// Events is the calendars that are served.
type Events interface {
	Calendars() []Calendar
	// Between is every occurrence overlapping [from, until), by start.
	Between(from, until time.Time) []Event
	// Changes ticks after every change; stop ends the feed.
	Changes() (ticks <-chan struct{}, stop func())
}

// Daemon is the dev.stubbe.lys.Calendar1 object.
type Daemon struct{ events Events }

// NewDaemon serves events.
func NewDaemon(events Events) *Daemon { return &Daemon{events} }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name: Address.Interface, Methods: d, Signals: []dbusx.SignalDecl{Changed},
	})
	if err != nil {
		return nil, err
	}
	changes, stop := d.events.Changes()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range changes {
			if err := Changed.Emit(conn, Address.Path, struct{}{}); err != nil {
				log.Printf("calendar: %v", err)
			}
		}
	}()
	return func() {
		stop()
		<-done
		unexport()
	}, nil
}

// ListCalendars is the configured calendars, in their order.
func (d *Daemon) ListCalendars() ([]Calendar, *dbus.Error) { return d.events.Calendars(), nil }

// ListEvents is the events between two times in seconds since 1970.
func (d *Daemon) ListEvents(from, until int64) ([]sent, *dbus.Error) {
	start, end := time.Unix(from, 0), time.Unix(until, 0)
	if err := CheckRange(start, end); err != nil {
		return nil, dbusx.InvalidArgs(err.Error())
	}
	return sentEvents(d.events.Between(start, end)), nil
}

// Client asks the running shell.
type Client struct {
	conn   *dbus.Conn
	remote dbusx.Remote
}

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{conn: conn, remote: dbusx.NewRemote(conn, Address)}
}

// Calendars is the configured calendars.
func (c *Client) Calendars(ctx context.Context) ([]Calendar, error) {
	calendars, err := dbusx.Ask[[]Calendar](ctx, c.remote, "ListCalendars")
	if err != nil {
		return nil, fmt.Errorf("list the calendars: %w", err)
	}
	return calendars, nil
}

// Between is every occurrence overlapping [from, until), by start.
func (c *Client) Between(ctx context.Context, from, until time.Time) ([]Event, error) {
	if err := CheckRange(from, until); err != nil {
		return nil, err
	}
	events, err := dbusx.Ask[[]sent](ctx, c.remote, "ListEvents", from.Unix(), until.Unix())
	if err != nil {
		return nil, fmt.Errorf("list the events: %w", err)
	}
	return received(events), nil
}

// Changes ticks after every change until ctx or stop ends it.
func (c *Client) Changes(ctx context.Context) (<-chan struct{}, func() error, error) {
	return dbusx.Ticks(ctx, c.conn, dbusx.FromOwner(Address.Name), "calendar", func(tick func()) []dbusx.Route {
		return []dbusx.Route{
			dbusx.On(Changed, Address.Path, func(struct{}, dbus.Sequence) error {
				tick()
				return nil
			}),
			dbusx.OnOwnerChange(Address.Name, func(_, _ string, _ dbus.Sequence) error {
				tick()
				return nil
			}),
		}
	})
}
