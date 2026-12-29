package source

import (
	"context"
	"net/url"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/gtasks"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// GoogleTasks is the task lists of a Google account.
type GoogleTasks struct{ lists[*gtasks.Client] }

// NewGoogleTasks is the task lists below root, for the reader that client reads
// them as each time.
func NewGoogleTasks(root *url.URL, client func() (*gtasks.Client, error)) GoogleTasks {
	return GoogleTasks{lists[*gtasks.Client]{hosted[*gtasks.Client]{restsync.NewHome(root.JoinPath("lists"), client)}}}
}

// Collections are the account's task lists.
func (g GoogleTasks) Collections(ctx context.Context) ([]Collection, error) {
	client, err := g.home.Shelf()
	if err != nil {
		return nil, err
	}
	all, err := client.Lists(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Collection, len(all))
	for i, l := range all {
		out[i] = g.collection(l.ID, l.Name)
	}
	return out, nil
}

// Remote is the list at a place.
func (g GoogleTasks) Remote(place string) itemsync.Remote {
	return g.home.Remote(place, func(_ context.Context, client *gtasks.Client, id string) (itemsync.Remote, error) {
		return client.Remote(id), nil
	})
}

// Lacks are the details that Google has no place for: it has a title, notes, a
// day and whether a task is done.
func (g GoogleTasks) Lacks() []Detail {
	return []Detail{TimeOfDay, Reminders, Priority, Repeating, Planned, Categories, Location, Link, Parts}
}

// Make makes a list.
func (g GoogleTasks) Make(ctx context.Context, name, _ string, _ calendarapi.Holds) (Collection, error) {
	client, err := g.home.Shelf()
	if err != nil {
		return Collection{}, err
	}
	made, err := client.Make(ctx, name)
	if err != nil {
		return Collection{}, err
	}
	return g.collection(made.ID, made.Name), nil
}
