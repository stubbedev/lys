// Package gtasks syncs the task lists of a Google account with itemsync,
// through the Google Tasks API.
package gtasks

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync/resttodo"
)

// Root is where the Google Tasks API is.
const Root = "https://tasks.googleapis.com/tasks/v1"

// Config is what a Client is made of.
type Config struct {
	// HTTP sends the requests and signs them in. It is a client of Root's
	// server.
	HTTP *dav.Client
	// Root is Root, or a server that stands in for it.
	Root *url.URL
	// Reader is the zone the user is in, where a task that is due at a
	// time is due on a day.
	Reader *time.Location
	Now    func() time.Time
}

// Client talks to the account it is signed in to.
type Client struct{ cfg Config }

// New makes a client.
func New(cfg Config) *Client { return &Client{cfg} }

// List is a task list of the account.
type List struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"title"`
}

// pageSize is how many values are asked for at a time, the most that Google
// answers with.
const pageSize = 100

// each reads the collection at u whole.
func (c *Client) each(ctx context.Context, u *url.URL, query url.Values, take func(json.RawMessage) error) error {
	at := *u
	query.Set("maxResults", strconv.Itoa(pageSize))
	for {
		at.RawQuery = query.Encode()
		var page struct {
			Items []json.RawMessage `json:"items"`
			Next  string            `json:"nextPageToken"`
		}
		if err := restsync.Send(ctx, c.cfg.HTTP, dav.Request{Method: http.MethodGet, URL: &at}, nil, &page); err != nil {
			return err
		}
		for _, value := range page.Items {
			if err := take(value); err != nil {
				return err
			}
		}
		if page.Next == "" {
			return nil
		}
		query.Set("pageToken", page.Next)
	}
}

// lists is where the task lists are, or one of them.
func (c *Client) lists(id ...string) *url.URL {
	u := c.cfg.Root.JoinPath("users", "@me", "lists")
	for _, one := range id {
		u = u.JoinPath(url.PathEscape(one))
	}
	return u
}

// Lists are the task lists of the account.
func (c *Client) Lists(ctx context.Context) ([]List, error) {
	var out []List
	err := c.each(ctx, c.lists(), url.Values{}, func(value json.RawMessage) error {
		var l List
		if err := json.Unmarshal(value, &l); err != nil {
			return err
		}
		out = append(out, l)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the task lists of a Google account: %w", err)
	}
	return out, nil
}

// Make makes a task list.
func (c *Client) Make(ctx context.Context, name string) (List, error) {
	var made List
	if err := restsync.Send(ctx, c.cfg.HTTP, dav.Request{Method: http.MethodPost, URL: c.lists()}, List{Name: name}, &made); err != nil {
		return List{}, fmt.Errorf("make the task list %q: %w", name, err)
	}
	return made, nil
}

// Rename gives a task list another name.
func (c *Client) Rename(ctx context.Context, id, name string) error {
	if err := restsync.Send(ctx, c.cfg.HTTP, dav.Request{Method: http.MethodPatch, URL: c.lists(id)}, List{Name: name}, nil); err != nil {
		return fmt.Errorf("rename the task list %s to %q: %w", id, name, err)
	}
	return nil
}

// Remove deletes a task list with all it has. Google keeps the account's first.
func (c *Client) Remove(ctx context.Context, id string) error {
	if err := restsync.Send(ctx, c.cfg.HTTP, dav.Request{Method: http.MethodDelete, URL: c.lists(id)}, nil, nil); err != nil {
		return fmt.Errorf("delete the task list %s: %w", id, err)
	}
	return nil
}

// task is a task as Google has it, as far as it is read here.
type task struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Notes     string     `json:"notes"`
	Status    string     `json:"status"`
	Due       *time.Time `json:"due"`
	Completed *time.Time `json:"completed"`
	Updated   time.Time  `json:"updated"`
	Deleted   bool       `json:"deleted"`
	// Assignment is of a task that a document or a chat gave the user.
	// Deleting that deletes the one there.
	Assignment *assignment `json:"assignmentInfo"`
}

type assignment struct {
	Surface surface `json:"surfaceType"`
	Link    string  `json:"linkToTask"`
}

// surface is what an assigned task is from.
type surface string

const (
	surfaceDocument surface = "DOCUMENT"
	surfaceSpace    surface = "SPACE"
	surfaceOther    surface = "CONTEXT_TYPE_UNSPECIFIED"
)

// The statuses of a task.
const (
	needsAction = "needsAction"
	completed   = "completed"
)

func parseTask(value json.RawMessage) (task, error) {
	var t task
	if err := json.Unmarshal(value, &t); err != nil {
		return task{}, fmt.Errorf("read a task: %w", err)
	}
	return t, nil
}

// product is who writes the calendars.
const product = "-//lys//gtasks//EN"

// fieldNotes is the property that a task's marker is in as well.
const fieldNotes = "notes"

// fieldAssignment is the property that says where a task was assigned.
const fieldAssignment = "assignmentInfo"

// fields are what both a todo of a calendar and a task of Google's say.
func (c *Client) fields() restsync.Fields[ical.Entry, task] {
	return restsync.Fields[ical.Entry, task]{
		restsync.Text("title", func(e *ical.Entry) *string { return &e.Summary }, func(t task) string { return t.Title }),
		restsync.Text(fieldNotes, func(e *ical.Entry) *string { return &e.Description }, func(t task) string {
			text, _ := parted(t.Notes)
			return text
		}),
		{Write: writeStatus, Read: readStatus},
		{Write: c.writeDue, Read: readDue},
		{ReadOnly: true, Write: writeAssignment, Read: readAssignment},
	}
}

func writeStatus(e ical.Entry) (restsync.Props, error) {
	switch {
	case e.Status != ical.StatusCompleted:
		return restsync.Props{"status": needsAction, "completed": nil}, nil
	case e.Completed.IsZero():
		return restsync.Props{"status": completed}, nil
	}
	return restsync.Props{"status": completed, "completed": e.Completed.UTC()}, nil
}

func readStatus(e *ical.Entry, t task) error {
	switch {
	case t.Status != completed:
		e.Status, e.Percent, e.Completed = ical.StatusNeedsAction, 0, time.Time{}
	case t.Completed == nil:
		e.Finish(time.Time{})
	default:
		e.Finish(*t.Completed)
	}
	return nil
}

// writeDue tells the day a todo is due on: Google keeps no time.
func (c *Client) writeDue(e ical.Entry) (restsync.Props, error) {
	if e.End.IsZero() {
		return restsync.Props{"due": nil}, nil
	}
	return restsync.Props{"due": e.End.On(c.cfg.Reader).Time}, nil
}

func readDue(e *ical.Entry, t task) error {
	e.End = ical.Moment{}
	if t.Due != nil {
		e.End = ical.DayOf(t.Due.UTC())
	}
	return nil
}

// writeAssignment is where a todo was assigned as Google says it, which it is
// never told.
func writeAssignment(e ical.Entry) (restsync.Props, error) {
	a := assignment{Surface: surfaceOther, Link: e.Assigned.URL}
	switch e.Assigned.From {
	case "":
		return restsync.Props{fieldAssignment: nil}, nil
	case ical.OriginDocument:
		a.Surface = surfaceDocument
	case ical.OriginChat:
		a.Surface = surfaceSpace
	}
	return restsync.Props{fieldAssignment: a}, nil
}

func readAssignment(e *ical.Entry, t task) error {
	e.Assigned = ical.Assignment{}
	if t.Assignment == nil {
		return nil
	}
	e.Assigned = ical.Assignment{From: ical.OriginOther, URL: t.Assignment.Link}
	switch t.Assignment.Surface {
	case surfaceDocument:
		e.Assigned.From = ical.OriginDocument
	case surfaceSpace:
		e.Assigned.From = ical.OriginChat
	}
	return nil
}

// Remote is a task list. It implements itemsync.Partial and itemsync.Marking.
type Remote struct {
	restsync.Items

	client *Client
}

// Remote is the task list of the ID list.
func (c *Client) Remote(list string) *Remote {
	return &Remote{
		client: c,
		Client: c.cfg.HTTP, URL: c.cfg.Root.JoinPath("lists", url.PathEscape(list), "tasks"), ETag: "etag",
		Gone: func(value json.RawMessage) bool {
			t, err := parseTask(value)
			return err == nil && t.Deleted
		},
		Marked: func(value json.RawMessage) bool {
			t, err := parseTask(value)
			if err != nil {
				return false
			}
			_, markers := parted(t.Notes)
			return len(markers) > 0
		},
		Shape: resttodo.New(product, c.cfg.Reader, func(t task) ical.Entry {
			return ical.Entry{UID: t.ID, Stamp: t.Updated, Modified: t.Updated}
		}, c.fields()),
	}
}

// all is a query for every task, those that are done and out of sight and
// those that a document assigns among them.
func all() url.Values {
	return url.Values{"showCompleted": {"true"}, "showHidden": {"true"}, "showAssigned": {"true"}}
}

// margin is how far a look goes back before the last change that was seen:
// Google does not say whether it tells of one at that very moment again.
const margin = time.Second

// Changes implements itemsync.Remote. Google tells what changed since a
// time, deleted tasks for a while of unknown length among it, so that
// everything is looked through now and then.
func (r *Remote) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	now, query := r.client.cfg.Now(), all()
	last, ok := restsync.ParseLook(since)
	switch {
	case since != "" && !ok:
		return itemsync.Changes{}, itemsync.ErrToken
	case since == "" || last.Stale(now):
		last = restsync.Look{Through: now}
	default:
		query.Set("showDeleted", "true")
		if last.From != "" {
			query.Set("updatedMin", last.From)
		}
	}
	out := itemsync.Changes{Complete: !query.Has("showDeleted")}
	err := r.client.each(ctx, r.URL, query, func(value json.RawMessage) error {
		t, err := parseTask(value)
		if err != nil {
			return err
		}
		if from := t.Updated.Add(-margin).UTC().Format(time.RFC3339); !t.Updated.IsZero() && from > last.From {
			last.From = from
		}
		if t.Deleted {
			out.Removed = append(out.Removed, itemsync.Ref(t.ID))
			return nil
		}
		held, err := r.Resource(value)
		if err != nil {
			return err
		}
		item, err := r.Item(held)
		out.Changed = append(out.Changed, itemsync.Change{Ref: item.Ref, ETag: item.ETag, Content: &item.Content, Marked: item.Marked})
		return err
	})
	out.Next = last.Token()
	return out, err
}

// Find implements itemsync.Remote. Google finds no task by what it says, so
// all are gone through.
func (r *Remote) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	var found *itemsync.Item
	err := r.client.each(ctx, r.URL, all(), func(value json.RawMessage) error {
		t, err := parseTask(value)
		if err != nil || !strings.Contains(t.Notes, marker(name)) {
			return err
		}
		held, err := r.Resource(value)
		if err != nil {
			return err
		}
		item, err := r.Item(held)
		found = &item
		return err
	})
	return found, err
}

// Create implements itemsync.Remote.
func (r *Remote) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	props, err := r.Shape.Write(c)
	if err != nil {
		return itemsync.Item{}, err
	}
	props[fieldNotes] = fmt.Sprint(props[fieldNotes], marker(name))
	made, err := r.Make(ctx, props)
	if err != nil {
		return itemsync.Item{}, err
	}
	return r.Kept(made, c)
}

// abandoned is how long after the last change of a task the marker of another
// client is taken to be left over. One that made the task without hearing of
// it looks for the marker until then.
const abandoned = 30 * 24 * time.Hour

// awaited are the markers of t that another client than the one that made it
// under name may still look for.
func (r *Remote) awaited(t task, name itemsync.Name) string {
	if r.client.cfg.Now().Sub(t.Updated) > abandoned {
		return ""
	}
	_, markers := parted(t.Notes)
	own := marker(name)
	return strings.Join(slices.DeleteFunc(markers, func(m string) bool { return m == own }), "")
}

// Unmark implements itemsync.Marking.
func (r *Remote) Unmark(ctx context.Context, at itemsync.Stamp) (itemsync.Item, error) {
	held, err := r.Held(ctx, at)
	if err != nil {
		return itemsync.Item{}, err
	}
	now, err := r.write(ctx, held, at.Name, restsync.Props{})
	if err != nil {
		return itemsync.Item{}, err
	}
	return r.Item(now)
}

// write gives the task held props, and takes off its markers but for those
// that are awaited.
func (r *Remote) write(ctx context.Context, held restsync.Resource, name itemsync.Name, props restsync.Props) (restsync.Resource, error) {
	t, err := parseTask(held.JSON)
	if err != nil {
		return restsync.Resource{}, err
	}
	text, _ := parted(t.Notes)
	if changed, ok := props[fieldNotes]; ok {
		text = fmt.Sprint(changed)
	}
	if notes := text + r.awaited(t, name); notes != t.Notes {
		props[fieldNotes] = notes
	}
	return r.Patch(ctx, held, props)
}

// Replace implements itemsync.Remote.
func (r *Remote) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	held, err := r.Held(ctx, at)
	if err != nil {
		return itemsync.Item{}, err
	}
	props, err := r.Shape.Change(held.JSON, c)
	if err != nil {
		return itemsync.Item{}, err
	}
	now, err := r.write(ctx, held, at.Name, props)
	if err != nil {
		return itemsync.Item{}, err
	}
	return r.Kept(now, c)
}
