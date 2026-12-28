package source

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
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
// among the server's; Color is "" for none.
type Collection struct {
	Place    string
	Name     string
	Color    string
	Holds    calendarapi.Holds
	ReadOnly bool
}

// ErrNoCollection is a calendar that the server does not have any more.
var ErrNoCollection = errors.New("the server has no such calendar")

// DAV is the calendars of an account on a CalDAV server. It is found once it
// is first asked for, and again after it could not be.
type DAV struct {
	find  func(context.Context) (*dav.Account, error)
	newID func() string

	mu      sync.Mutex
	account *dav.Account
	known   map[string]dav.Collection
}

// NewDAV is the account that find finds. newID makes a name no other has, for
// the address of a new calendar.
func NewDAV(find func(context.Context) (*dav.Account, error), newID func() string) *DAV {
	return &DAV{find: find, newID: newID}
}

// found is the account, whose looking for others wait for.
func (d *DAV) found(ctx context.Context) (*dav.Account, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.account == nil {
		account, err := d.find(ctx)
		if err != nil {
			return nil, err
		}
		d.account = account
	}
	return d.account, nil
}

// Collections are the account's calendars that hold events or todos.
func (d *DAV) Collections(ctx context.Context) ([]Collection, error) {
	account, err := d.found(ctx)
	if err != nil {
		return nil, err
	}
	cols, err := account.Collections(ctx)
	if err != nil {
		return nil, err
	}
	known := make(map[string]dav.Collection, len(cols))
	var out []Collection
	for _, col := range cols {
		takes := func(t ical.Type) bool {
			return len(col.Components) == 0 || slices.ContainsFunc(col.Components, func(c string) bool { return strings.EqualFold(c, t.Component()) })
		}
		one := Collection{Place: col.URL.String(), Name: col.Name, Holds: calendarapi.Holds{Events: takes(ical.Event), Todos: takes(ical.Todo)}, ReadOnly: col.ReadOnly}
		if one.Holds == (calendarapi.Holds{}) {
			continue
		}
		if col.Color != nil {
			one.Color = col.Color.String()
		}
		known[one.Place] = col
		out = append(out, one)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.known = known
	return out, nil
}

// at is the collection at a place.
func (d *DAV) at(ctx context.Context, place string) (*davsync.Remote, error) {
	look := func() (dav.Collection, *dav.Account) {
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.known[place], d.account
	}
	col, account := look()
	if col.URL == nil {
		if _, err := d.Collections(ctx); err != nil {
			return nil, err
		}
		if col, account = look(); col.URL == nil {
			return nil, fmt.Errorf("%w: %s", ErrNoCollection, place)
		}
	}
	return davsync.New(account.Client, dav.Calendars, col), nil
}

// Remote is the calendar at a place, which it finds once it is asked.
func (d *DAV) Remote(place string) itemsync.Remote { return onDAV{d, place} }

type onDAV struct {
	server *DAV
	place  string
}

func with[T any](ctx context.Context, o onDAV, do func(*davsync.Remote) (T, error)) (T, error) {
	r, err := o.server.at(ctx, o.place)
	if err != nil {
		var none T
		return none, err
	}
	return do(r)
}

// Changes implements itemsync.Remote.
func (o onDAV) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	return with(ctx, o, func(r *davsync.Remote) (itemsync.Changes, error) { return r.Changes(ctx, since) })
}

// Fetch implements itemsync.Remote.
func (o onDAV) Fetch(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	return with(ctx, o, func(r *davsync.Remote) ([]itemsync.Item, error) { return r.Fetch(ctx, refs) })
}

// Find implements itemsync.Remote.
func (o onDAV) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	return with(ctx, o, func(r *davsync.Remote) (*itemsync.Item, error) { return r.Find(ctx, name) })
}

// Create implements itemsync.Remote.
func (o onDAV) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	return with(ctx, o, func(r *davsync.Remote) (itemsync.Item, error) { return r.Create(ctx, name, c) })
}

// Replace implements itemsync.Remote.
func (o onDAV) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	return with(ctx, o, func(r *davsync.Remote) (itemsync.Item, error) { return r.Replace(ctx, at, c) })
}

// Delete implements itemsync.Remote.
func (o onDAV) Delete(ctx context.Context, at itemsync.Stamp) error {
	_, err := with(ctx, o, func(r *davsync.Remote) (struct{}, error) { return struct{}{}, r.Delete(ctx, at) })
	return err
}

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
	account, err := d.found(ctx)
	if err != nil {
		return Collection{}, err
	}
	if len(account.Homes) == 0 {
		return Collection{}, fmt.Errorf("%w: it is of one calendar alone", dav.ErrForbidden)
	}
	var components []string
	if holds.Events {
		components = append(components, ical.Event.Component())
	}
	if holds.Todos {
		components = append(components, ical.Todo.Component())
	}
	at := account.Homes[0].JoinPath(d.newID() + "/")
	if err := account.Client.MakeCalendar(ctx, at, look(name, color), components...); err != nil {
		return Collection{}, err
	}
	d.forget()
	return Collection{Place: at.String(), Name: name, Color: color, Holds: holds}, nil
}

// forget has the calendars be listed again before one is used.
func (d *DAV) forget() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.known = nil
}

// on does something with the calendar at a place.
func (d *DAV) on(ctx context.Context, place string, do func(*dav.Client, *url.URL) error) error {
	account, err := d.found(ctx)
	if err != nil {
		return err
	}
	u, err := url.Parse(place)
	if err != nil {
		return err
	}
	return do(account.Client, u)
}

// Restyle has the calendar at a place be called name and be of color.
func (d *DAV) Restyle(ctx context.Context, place, name, color string) error {
	return d.on(ctx, place, func(c *dav.Client, u *url.URL) error { return c.Restyle(ctx, dav.Calendars, u, look(name, color)) })
}

// Remove deletes the calendar at a place with all it has. One that is gone is
// no error.
func (d *DAV) Remove(ctx context.Context, place string) error {
	return d.on(ctx, place, func(c *dav.Client, u *url.URL) error {
		if err := c.Remove(ctx, u); err != nil && !errors.Is(err, dav.ErrNotFound) {
			return err
		}
		return nil
	})
}

// Schedules reports a server that itself tells the guests of an event that is
// put there.
func (d *DAV) Schedules(ctx context.Context) (bool, error) {
	account, err := d.found(ctx)
	if err != nil {
		return false, err
	}
	return account.Outbox != nil, nil
}

// ErrNoAnswer is a server that does not tell when somebody is busy.
var ErrNoAnswer = errors.New("the server does not tell")

// Busy asks the server when people are busy: question is a message that asks
// for it. The answers are the messages of those it knows.
func (d *DAV) Busy(ctx context.Context, question *ical.Calendar) ([]ical.FreeBusy, error) {
	account, err := d.found(ctx)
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

// SignIn reports a failure that signing in again may mend.
func SignIn(err error) bool { return errors.Is(err, dav.ErrUnauthorized) }
