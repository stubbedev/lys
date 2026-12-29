package source

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/gtasks"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/remote"
)

// GoogleTasks is the task lists of a Google account.
type GoogleTasks struct {
	client func() (*gtasks.Client, error)
	// lists is the beginning of the place of each.
	lists string
}

// NewGoogleTasks is the task lists below root, for the reader that client reads
// them as each time.
func NewGoogleTasks(root *url.URL, client func() (*gtasks.Client, error)) *GoogleTasks {
	return &GoogleTasks{client: client, lists: root.JoinPath("lists").String() + "/"}
}

func (g *GoogleTasks) collection(l gtasks.List) Collection {
	return Collection{Place: g.lists + url.PathEscape(l.ID), Name: l.Name, Holds: calendarapi.Holds{Todos: true}}
}

// at is the client, and the ID of the list at a place.
func (g *GoogleTasks) at(place string) (*gtasks.Client, string, error) {
	id, err := url.PathUnescape(strings.TrimPrefix(place, g.lists))
	if err != nil {
		return nil, "", fmt.Errorf("the task list at %q: %w", place, err)
	}
	client, err := g.client()
	return client, id, err
}

// Has reports a place of a task list.
func (g *GoogleTasks) Has(place string) bool { return strings.HasPrefix(place, g.lists) }

// Collections are the account's task lists.
func (g *GoogleTasks) Collections(ctx context.Context) ([]Collection, error) {
	client, err := g.client()
	if err != nil {
		return nil, err
	}
	lists, err := client.Lists(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Collection, len(lists))
	for i, l := range lists {
		out[i] = g.collection(l)
	}
	return out, nil
}

// Remote is the list at a place.
func (g *GoogleTasks) Remote(place string) itemsync.Remote {
	return remote.NewLate(func(context.Context) (itemsync.Remote, error) {
		client, id, err := g.at(place)
		if err != nil {
			return nil, err
		}
		return client.Remote(id), nil
	})
}

// Lacks are the details that Google has no place for: it has a title, notes, a
// day and whether a task is done.
func (g *GoogleTasks) Lacks() []Detail {
	return []Detail{TimeOfDay, Reminders, Priority, Repeating, Planned, Categories, Location, Link, Parts}
}

// Takes is what a new calendar of the account may hold.
func (g *GoogleTasks) Takes() calendarapi.Holds { return calendarapi.Holds{Todos: true} }

// Make makes a list. Google has no colours.
func (g *GoogleTasks) Make(ctx context.Context, name, _ string, _ calendarapi.Holds) (Collection, error) {
	client, err := g.client()
	if err != nil {
		return Collection{}, err
	}
	made, err := client.Make(ctx, name)
	if err != nil {
		return Collection{}, err
	}
	return g.collection(made), nil
}

// Restyle has the list at a place be called name.
func (g *GoogleTasks) Restyle(ctx context.Context, place, name, _ string) error {
	client, id, err := g.at(place)
	if err != nil {
		return err
	}
	return client.Rename(ctx, id, name)
}

// Remove deletes the list at a place with all it has. One that is gone is no
// error.
func (g *GoogleTasks) Remove(ctx context.Context, place string) error {
	client, id, err := g.at(place)
	if err != nil {
		return err
	}
	if err := client.Remove(ctx, id); err != nil && !errors.Is(err, dav.ErrNotFound) {
		return err
	}
	return nil
}

// Schedules reports that nobody is told: todos have no guests.
func (g *GoogleTasks) Schedules(context.Context) (bool, error) { return false, nil }

// Busy is not known to a server of todos.
func (g *GoogleTasks) Busy(context.Context, *ical.Calendar) ([]ical.FreeBusy, error) {
	return nil, ErrNoAnswer
}
