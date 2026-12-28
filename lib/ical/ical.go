// Package ical reads iCalendar files (RFC 5545), .ics files, and the invitations
// mail carries: their events, each with when it is, a day or a moment.
package ical

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Is reports the head of an iCalendar file (RFC 5545), an .ics
// file: its first line begins its calendar.
func Is(b []byte) bool { return contentline.Begins(b, "VCALENDAR") }

// Person is who organises an event or attends it: their name, or their address
// where a calendar gives none, and the address mail reaches them at, "" for none.
type Person struct{ Name, Address string }

func personOf(l contentline.Line) Person {
	const scheme = urischeme.Mailto
	address := strings.TrimSpace(l.Value)
	mail := len(address) >= len(scheme) && strings.EqualFold(address[:len(scheme)], scheme)
	if mail {
		address = address[len(scheme):]
	}
	p := Person{Name: cmp.Or(strings.TrimSpace(l.Param("CN")), address)}
	if mail {
		p.Address = address
	}
	return p
}

// Event is what a calendar's event says: its summary, when it is, where, how it
// repeats, nil for once, who organises it, nil for nobody named, who attends,
// what it says, where it links, and whether it is called off.
type Event struct {
	Summary, Location, Description, URL string
	Start, End                          Moment
	Repeat                              *Recurrence
	Organizer                           *Person
	Attendees                           []Person
	Cancelled                           bool
}

func (c times) event(e *contentline.Component) Event {
	ev := Event{
		Summary: e.Text("SUMMARY"), Location: e.Text("LOCATION"), Description: e.Text("DESCRIPTION"), URL: e.Text("URL"),
		Cancelled: strings.EqualFold(e.Text("STATUS"), "CANCELLED"),
	}
	if l, ok := e.Prop("DTSTART"); ok {
		ev.Start, _ = c.moment(l)
	}
	if l, ok := e.Prop("DTEND"); ok {
		ev.End, _ = c.moment(l)
	} else if l, ok := e.Prop("DURATION"); ok && !ev.Start.Time.IsZero() {
		if d, ok := duration(l.Value); ok && d >= 0 {
			ev.End = Moment{Time: ev.Start.Time.Add(d), Day: ev.Start.Day && d%(24*time.Hour) == 0}
		}
	}
	if l, ok := e.Prop("RRULE"); ok {
		r := c.recurrence(l.Value)
		ev.Repeat = &r
	}
	if l, ok := e.Prop("ORGANIZER"); ok {
		p := personOf(l)
		ev.Organizer = &p
	}
	for _, l := range e.All("ATTENDEE") {
		ev.Attendees = append(ev.Attendees, personOf(l))
	}
	return ev
}

// Calendar is an iCalendar file: its name, "" for none, and its events by when
// they start.
type Calendar struct {
	Name   string
	Events []Event
}

// ErrNoCalendar is a file that holds none.
var ErrNoCalendar = errors.New("no calendar in an iCalendar file")

// Read reads an iCalendar file. Its floating times are in reader, which is also
// where a time of a zone neither it nor the tz database knows is taken to be.
func Read(b []byte, reader *time.Location) (Calendar, error) {
	root, _, err := contentline.Parse(b)
	if err != nil {
		return Calendar{}, fmt.Errorf("ical: %w", err)
	}
	at := slices.IndexFunc(root.Kids, func(c *contentline.Component) bool { return c.Name == "VCALENDAR" })
	if at < 0 {
		return Calendar{}, fmt.Errorf("ical: %w", ErrNoCalendar)
	}
	cal := root.Kids[at]
	c := times{zones: definedZones(cal), reader: reader}
	out := Calendar{Name: cal.Text("X-WR-CALNAME")}
	cancels := strings.EqualFold(cal.Text("METHOD"), "CANCEL")
	for _, k := range cal.Kids {
		if k.Name == "VEVENT" {
			ev := c.event(k)
			ev.Cancelled = ev.Cancelled || cancels
			out.Events = append(out.Events, ev)
		}
	}
	slices.SortStableFunc(out.Events, func(a, b Event) int { return a.Start.Time.Compare(b.Start.Time) })
	return out, nil
}

// Dates say days and moments in their reader's language.
type Dates interface {
	// DateTime is a moment, in the zone it is in, with its weekday.
	DateTime(t time.Time) string
	// Date is a day, with its weekday.
	Date(t time.Time) string
	// Time is a moment's hour and minute, in the zone it is in.
	Time(t time.Time) string
}

// When says when the event is in zone, "" for one that does not tell: a day, or
// the days from its first to its last; a moment, to the time it ends that day,
// or to the moment it ends another.
func (e Event) When(say Dates, zone *time.Location) string {
	if e.Start.Time.IsZero() {
		return ""
	}
	ends := !e.End.Time.IsZero()
	if e.Start.Day {
		last := e.End.Time.AddDate(0, 0, -1)
		if !ends || !e.End.Day || !last.After(e.Start.Time) {
			return say.Date(e.Start.Time)
		}
		return say.Date(e.Start.Time) + " – " + say.Date(last)
	}
	start := e.Start.Time.In(zone)
	if !ends || e.End.Day || !e.End.Time.After(e.Start.Time) {
		return say.DateTime(start)
	}
	end := e.End.Time.In(zone)
	if y, m, d := end.Date(); y == start.Year() && m == start.Month() && d == start.Day() {
		return say.DateTime(start) + " – " + say.Time(end)
	}
	return say.DateTime(start) + " – " + say.DateTime(end)
}
