package source

import (
	"context"
	"net/url"
	"sync"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
	"github.com/stubbedev/lys/lib/msgraph"
)

// graph is the collections of one kind of a Microsoft account, with the client
// that syncs them.
type graph struct {
	msgraph.Collections

	client *msgraph.Client
}

// graphs is what client reads of a kind below root.
func graphs(root *url.URL, client func() (*msgraph.Client, error), of func(*msgraph.Client) msgraph.Collections, path ...string) hosted[graph] {
	return hosted[graph]{restsync.NewHome(root.JoinPath(path...), func() (graph, error) {
		c, err := client()
		if err != nil {
			return graph{}, err
		}
		return graph{of(c), c}, nil
	})}
}

// MicrosoftTasks is the To Do lists of a Microsoft account.
type MicrosoftTasks struct{ lists[graph] }

// NewMicrosoftTasks is the lists below root, for the reader that client reads
// them as each time.
func NewMicrosoftTasks(root *url.URL, client func() (*msgraph.Client, error)) MicrosoftTasks {
	return MicrosoftTasks{lists[graph]{graphs(root, client, (*msgraph.Client).TaskLists, "me", "todo", "lists")}}
}

func (m MicrosoftTasks) is(c msgraph.Collection) Collection { return m.collection(c.ID, c.Name) }

// Collections are the account's lists.
func (m MicrosoftTasks) Collections(ctx context.Context) ([]Collection, error) {
	return listed(ctx, m.hosted, m.is)
}

// Make makes a list.
func (m MicrosoftTasks) Make(ctx context.Context, name, _ string, _ calendarapi.Holds) (Collection, error) {
	return made(ctx, m.hosted, name, m.is)
}

// Remote is the list at a place.
func (m MicrosoftTasks) Remote(place string) itemsync.Remote {
	return m.home.Remote(place, func(_ context.Context, g graph, id string) (itemsync.Remote, error) {
		return g.client.TaskList(msgraph.Collection{ID: id}), nil
	})
}

// Lacks are the details that Microsoft has no place for: a task is due on a day,
// and has one reminder and an importance.
func (m MicrosoftTasks) Lacks() []Detail {
	return []Detail{TimeOfDay, Repeating, Location, Link, Parts}
}

// MicrosoftCalendars is the calendars of a Microsoft account.
type MicrosoftCalendars struct {
	hosted[graph]

	known *seen
}

// seen are the calendars that were read, by their ID: how one is synced depends
// on whose it is.
type seen struct {
	mu   sync.Mutex
	byID map[string]msgraph.Collection
}

func (s *seen) note(c msgraph.Collection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[c.ID] = c
}

func (s *seen) at(id string) (msgraph.Collection, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.byID[id]
	return c, ok
}

// NewMicrosoftCalendars is the calendars below root, for the reader that client
// reads them as each time.
func NewMicrosoftCalendars(root *url.URL, client func() (*msgraph.Client, error)) MicrosoftCalendars {
	return MicrosoftCalendars{graphs(root, client, (*msgraph.Client).Calendars, "me", "calendars"), &seen{byID: map[string]msgraph.Collection{}}}
}

func (m MicrosoftCalendars) is(c msgraph.Collection) Collection {
	m.known.note(c)
	return Collection{Place: m.home.Place(c.ID), Name: c.Name, Tint: c.Color, Holds: m.Takes(), ReadOnly: c.ReadOnly}
}

// Collections are the account's calendars.
func (m MicrosoftCalendars) Collections(ctx context.Context) ([]Collection, error) {
	return listed(ctx, m.hosted, m.is)
}

// Takes is what a new calendar of the account may hold.
func (m MicrosoftCalendars) Takes() calendarapi.Holds { return calendarapi.Holds{Events: true} }

// Make makes a calendar.
func (m MicrosoftCalendars) Make(ctx context.Context, name, _ string, _ calendarapi.Holds) (Collection, error) {
	return made(ctx, m.hosted, name, m.is)
}

// Remote is the calendar at a place.
func (m MicrosoftCalendars) Remote(place string) itemsync.Remote {
	return m.home.Remote(place, func(ctx context.Context, g graph, id string) (itemsync.Remote, error) {
		c, ok := m.known.at(id)
		if !ok {
			var err error
			if c, err = g.Get(ctx, id); err != nil {
				return nil, err
			}
			m.known.note(c)
		}
		return g.client.Calendar(c), nil
	})
}

// Lacks are no details, which are those of todos.
func (m MicrosoftCalendars) Lacks() []Detail { return nil }

// Schedules reports that Microsoft tells the guests.
func (m MicrosoftCalendars) Schedules(context.Context) (bool, error) { return true, nil }

func listed(ctx context.Context, h hosted[graph], is func(msgraph.Collection) Collection) ([]Collection, error) {
	g, err := h.home.Shelf()
	if err != nil {
		return nil, err
	}
	all, err := g.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Collection, len(all))
	for i, c := range all {
		out[i] = is(c)
	}
	return out, nil
}

func made(ctx context.Context, h hosted[graph], name string, is func(msgraph.Collection) Collection) (Collection, error) {
	g, err := h.home.Shelf()
	if err != nil {
		return Collection{}, err
	}
	one, err := g.Make(ctx, name)
	if err != nil {
		return Collection{}, err
	}
	return is(one), nil
}
