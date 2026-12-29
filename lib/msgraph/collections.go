package msgraph

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// Collection is a calendar, a task list or a folder of contacts.
type Collection struct {
	// ID is "" for the folder every contact is in that is in no other.
	ID   string
	Name string
	// Color is that of a calendar, as #rrggbb, "" for none of its own.
	// Microsoft gives a calendar one of a few and takes no other.
	Color    string
	ReadOnly bool
	// Default is the user's own calendar, the one Microsoft tells the
	// changes of.
	Default bool
	// Owner is the address of who a calendar is of.
	Owner string
}

// The resources of the user.
const (
	pathMe        = "me"
	pathCalendars = "calendars"
	pathEvents    = "events"
	pathToDo      = "todo"
	pathLists     = "lists"
	pathTasks     = "tasks"
	pathFolders   = "contactFolders"
	pathContacts  = "contacts"
	pathDelta     = "delta"
)

// Collections are those of one kind that an account has.
type Collections struct {
	client *Client
	path   []string
	// what one is called, for errors, and name the property its name is in.
	what, name string
}

// Calendars are the account's calendars.
func (c *Client) Calendars() Collections {
	return Collections{c, []string{pathMe, pathCalendars}, "calendar", "name"}
}

// TaskLists are the account's To Do lists.
func (c *Client) TaskLists() Collections {
	return Collections{c, []string{pathMe, pathToDo, pathLists}, "task list", fieldDisplayName}
}

// ContactFolders are the account's folders of contacts, but for the one that
// every contact is in that is in no other.
func (c *Client) ContactFolders() Collections {
	return Collections{c, []string{pathMe, pathFolders}, "folder of contacts", fieldDisplayName}
}

func (c Collections) at(id ...string) *url.URL {
	return c.client.at(nil, append(slices.Clone(c.path), id...)...)
}

func collectionOf(value json.RawMessage) (Collection, error) {
	var r struct {
		ID          string       `json:"id"`
		Name        string       `json:"name"`
		DisplayName string       `json:"displayName"`
		Color       string       `json:"hexColor"`
		CanEdit     *bool        `json:"canEdit"`
		Default     bool         `json:"isDefaultCalendar"`
		Owner       emailAddress `json:"owner"`
	}
	err := json.Unmarshal(value, &r)
	return Collection{
		ID: r.ID, Name: r.Name + r.DisplayName, Color: r.Color, ReadOnly: r.CanEdit != nil && !*r.CanEdit, Default: r.Default, Owner: r.Owner.Address,
	}, err
}

// List lists them.
func (c Collections) List(ctx context.Context) ([]Collection, error) {
	var out []Collection
	_, err := c.client.each(ctx, c.at(), func(value json.RawMessage) error {
		one, err := collectionOf(value)
		out = append(out, one)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("look for each %s of a Microsoft account: %w", c.what, err)
	}
	return out, nil
}

// Get is the one with an ID.
func (c Collections) Get(ctx context.Context, id string) (Collection, error) {
	got, err := c.ask(ctx, http.MethodGet, c.at(id), nil)
	if err != nil {
		return Collection{}, fmt.Errorf("look for the %s %s: %w", c.what, id, err)
	}
	return got, nil
}

// Make makes one.
func (c Collections) Make(ctx context.Context, name string) (Collection, error) {
	made, err := c.ask(ctx, http.MethodPost, c.at(), restsync.Props{c.name: name})
	if err != nil {
		return Collection{}, fmt.Errorf("make the %s %q: %w", c.what, name, err)
	}
	return made, nil
}

// Rename gives one another name.
func (c Collections) Rename(ctx context.Context, id, name string) error {
	if _, err := c.ask(ctx, http.MethodPatch, c.at(id), restsync.Props{c.name: name}); err != nil {
		return fmt.Errorf("rename the %s %s to %q: %w", c.what, id, name, err)
	}
	return nil
}

// Remove deletes one with all it has. Microsoft keeps the user's own calendar
// and list.
func (c Collections) Remove(ctx context.Context, id string) error {
	if err := restsync.Send(ctx, c.client.http, dav.Request{Method: http.MethodDelete, URL: c.at(id)}, nil, nil); err != nil {
		return fmt.Errorf("delete the %s %s: %w", c.what, id, err)
	}
	return nil
}

func (c Collections) ask(ctx context.Context, method string, u *url.URL, props any) (Collection, error) {
	var value json.RawMessage
	if err := restsync.Send(ctx, c.client.http, dav.Request{Method: method, URL: u}, props, &value); err != nil {
		return Collection{}, err
	}
	return collectionOf(value)
}
