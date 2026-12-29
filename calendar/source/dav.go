// Package source is where the calendars that are kept elsewhere are, each an
// itemsync.Remote: on the server of an account, or at an address on the web.
package source

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davsync"
	"github.com/stubbedev/lys/lib/hexcolor"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Collection is a calendar as a server has it. Place is where, and names it
// among the server's; Color is "" for none. Tint is the colour it begins with
// here, of a server that has one and takes no other.
type Collection struct {
	Place    string
	Name     string
	Color    string
	Tint     string
	Holds    calendarapi.Holds
	ReadOnly bool
	Teller   calendarapi.Teller
}

// DAV is the calendars of an account on a CalDAV server.
type DAV struct {
	home *davsync.Home
	// heedless is a server that is not known to heed SCHEDULE-AGENT, whatever
	// it says of itself.
	heedless bool
}

// NewDAV is the calendars of the account that find finds. newID names those
// that are made.
func NewDAV(find func(context.Context) (*dav.Account, error), newID func() string) *DAV {
	return &DAV{home: davsync.NewHome(dav.Calendars, find, newID)}
}

// NewGoogleCalendars is NewDAV for Google, which tells what it supports of
// RFC 6638, and does not name the ways to keep an event from its guests.
func NewGoogleCalendars(find func(context.Context) (*dav.Account, error), newID func() string) *DAV {
	d := NewDAV(find, newID)
	d.heedless = true
	return d
}

// Collections are the account's calendars that hold events or todos.
func (d *DAV) Collections(ctx context.Context) ([]Collection, error) {
	cols, err := d.home.Collections(ctx)
	if err != nil {
		return nil, err
	}
	teller, err := d.teller(ctx)
	if err != nil {
		return nil, err
	}
	var out []Collection
	for _, col := range cols {
		takes := func(t ical.Type) bool {
			return len(col.Components) == 0 || slices.ContainsFunc(col.Components, func(c string) bool { return strings.EqualFold(c, t.Component()) })
		}
		one := Collection{Place: col.URL.String(), Name: col.Name, Holds: calendarapi.Holds{Events: takes(ical.Event), Todos: takes(ical.Todo)}, ReadOnly: col.ReadOnly, Teller: teller}
		if one.Holds == (calendarapi.Holds{}) {
			continue
		}
		if col.Color != nil {
			one.Color = col.Color.String()
		}
		out = append(out, one)
	}
	return out, nil
}

// Has reports any place: an account's other servers know theirs.
func (d *DAV) Has(string) bool { return true }

// Takes is what a new calendar may hold.
func (d *DAV) Takes() calendarapi.Holds { return calendarapi.Holds{Events: true, Todos: true} }

// Lacks are no details: a server keeps an item as it is sent.
func (d *DAV) Lacks() []Detail { return nil }

// Remote is the calendar at a place, which it finds once it is asked.
func (d *DAV) Remote(place string) itemsync.Remote { return d.home.Remote(place) }

// look is how a collection looks. A colour that is none is not told.
func look(name, color string) dav.Look {
	l := dav.Look{Name: &name}
	if c, ok := hexcolor.Parse(color); ok {
		l.Color = &c
	}
	return l
}

// Make makes a calendar.
func (d *DAV) Make(ctx context.Context, name, color string, holds calendarapi.Holds) (Collection, error) {
	var components []string
	if holds.Events {
		components = append(components, ical.Event.Component())
	}
	if holds.Todos {
		components = append(components, ical.Todo.Component())
	}
	teller, err := d.teller(ctx)
	if err != nil {
		return Collection{}, err
	}
	place, err := d.home.Make(ctx, func(c *dav.Client, at *url.URL) error {
		return c.MakeCalendar(ctx, at, look(name, color), components...)
	})
	if err != nil {
		return Collection{}, err
	}
	return Collection{Place: place, Name: name, Color: color, Holds: holds, Teller: teller}, nil
}

// Restyle has the calendar at a place be called name and be of color.
func (d *DAV) Restyle(ctx context.Context, place, name, color string) error {
	return d.home.Restyle(ctx, place, look(name, color))
}

// Remove deletes the calendar at a place with all it has. One that is gone is
// no error.
func (d *DAV) Remove(ctx context.Context, place string) error { return d.home.Remove(ctx, place) }

// teller is who tells the guests of an event that is put on the server.
func (d *DAV) teller(ctx context.Context) (calendarapi.Teller, error) {
	account, err := d.home.Account(ctx)
	switch {
	case err != nil:
		return "", err
	case account.Outbox == nil:
		return calendarapi.Asked, nil
	case account.Heeds && !d.heedless:
		return calendarapi.ServerUnlessKept, nil
	}
	return calendarapi.Server, nil
}

// ErrNoAnswer is a server that does not tell when somebody is busy.
var ErrNoAnswer = errors.New("the server does not tell")

// Busy asks the server when people are busy: question is a message that asks
// for it. The answers are the messages of those it knows.
func (d *DAV) Busy(ctx context.Context, question *ical.Calendar) ([]ical.FreeBusy, error) {
	account, err := d.home.Account(ctx)
	if err != nil {
		return nil, err
	}
	if account.Outbox == nil {
		return nil, ErrNoAnswer
	}
	told, err := account.Client.Schedule(ctx, account.Outbox, question.Encode())
	if err != nil {
		return nil, err
	}
	var out []ical.FreeBusy
	for _, one := range told {
		if len(one.Data) == 0 {
			continue
		}
		answer, err := ical.Read(one.Data, time.UTC)
		if err != nil {
			return nil, fmt.Errorf("when %s is busy: %w", one.Recipient, err)
		}
		busy, err := answer.FreeBusy()
		if err != nil {
			return nil, fmt.Errorf("when %s is busy: %w", one.Recipient, err)
		}
		for _, b := range busy {
			address, ok := urischeme.Cut(one.Recipient, urischeme.Mailto)
			if ok {
				b.Attendees = []ical.Attendee{{Address: address}}
			}
			out = append(out, b)
		}
	}
	return out, nil
}
