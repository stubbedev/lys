package msgraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// fieldETag is the property that holds the version of a resource.
const fieldETag = "@odata.etag"

// folder is a collection of resources that stand alone: tasks or contacts.
// It implements itemsync.Partial.
type folder struct {
	restsync.Items

	client *Client
	// delta is where the server tells what changes, nil where it does not.
	delta *url.URL
	// find looks for the resource made under a name, nil for none.
	find func(context.Context, itemsync.Name) (json.RawMessage, error)
}

// A token is a link with what it leads to: more of all there is, or what
// changed. A collection that tells no changes has one token.
const (
	allToken    = "all "
	newToken    = "new "
	listedToken = "listed"
)

// change is an entity of a delta: whether it was removed, and else which it
// is.
type change struct {
	identity

	Type           string    `json:"type"`
	SeriesMasterID string    `json:"seriesMasterId"`
	Removed        *struct{} `json:"@removed"`
}

// Changes implements itemsync.Remote. What the server tells of all there is,
// is whole; of what changed it may tell the changed properties alone, so that
// is read again.
func (f *folder) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	if f.delta == nil {
		return f.list(ctx)
	}
	link, all := strings.CutPrefix(string(since), allToken)
	if !all {
		var ok bool
		if link, ok = strings.CutPrefix(string(since), newToken); !ok && since != "" {
			return itemsync.Changes{}, itemsync.ErrToken
		}
	}
	var p page
	var err error
	if since == "" {
		all = true
		p, err = f.client.page(ctx, f.delta)
	} else {
		p, err = f.client.follow(ctx, link)
	}
	if err != nil {
		return itemsync.Changes{}, err
	}
	var out itemsync.Changes
	for _, value := range p.Value {
		if err := f.told(value, all, &out); err != nil {
			return itemsync.Changes{}, err
		}
	}
	switch {
	case p.Next != "" && all:
		out.Next, out.More = itemsync.Token(allToken+p.Next), true
	case p.Next != "":
		out.Next, out.More = itemsync.Token(newToken+p.Next), true
	case p.Delta != "":
		out.Next = itemsync.Token(newToken + p.Delta)
	default:
		return itemsync.Changes{}, errNoLink
	}
	return out, nil
}

var errNoLink = errors.New("the server does not say where its changes go on")

// told adds an entity of a delta to out, with its content where it is whole.
func (f *folder) told(value json.RawMessage, whole bool, out *itemsync.Changes) error {
	var c change
	if err := json.Unmarshal(value, &c); err != nil {
		return fmt.Errorf("read what changed: %w", err)
	}
	if c.Removed != nil {
		out.Removed = append(out.Removed, itemsync.Ref(c.ID))
		return nil
	}
	if !whole {
		out.Changed = append(out.Changed, itemsync.Change{Ref: itemsync.Ref(c.ID), ETag: itemsync.ETag(c.ETag)})
		return nil
	}
	item, err := f.item(value)
	if err != nil {
		return err
	}
	out.Changed = append(out.Changed, listed(item))
	return nil
}

// listed is an item as a change that has its content.
func listed(i itemsync.Item) itemsync.Change {
	return itemsync.Change{Ref: i.Ref, ETag: i.ETag, Content: &i.Content}
}

func (f *folder) item(value json.RawMessage) (itemsync.Item, error) {
	r, err := f.Resource(value)
	if err != nil {
		return itemsync.Item{}, err
	}
	return f.Item(r)
}

// list tells everything there is.
func (f *folder) list(ctx context.Context) (itemsync.Changes, error) {
	out := itemsync.Changes{Complete: true, Next: listedToken}
	u := *f.URL
	u.RawQuery = url.Values{paramTop: {strconv.Itoa(pageSize)}}.Encode()
	_, err := f.client.each(ctx, &u, func(value json.RawMessage) error { return f.told(value, true, &out) })
	return out, err
}

// Fetch implements itemsync.Remote.
func (f *folder) Fetch(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	us := make([]*url.URL, len(refs))
	for i, ref := range refs {
		us[i] = f.Whence(ref)
	}
	values, err := f.client.read(ctx, us)
	if err != nil {
		return nil, err
	}
	out := make([]itemsync.Item, 0, len(values))
	for _, value := range values {
		if value == nil {
			continue
		}
		item, err := f.item(value)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// Find implements itemsync.Remote.
func (f *folder) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	value, err := f.find(ctx, name)
	if err != nil || value == nil {
		return nil, err
	}
	item, err := f.item(value)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// Create implements itemsync.Remote.
func (f *folder) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	props, err := f.Shape.Write(c)
	if err != nil {
		return itemsync.Item{}, err
	}
	named(props, string(name))
	made, err := f.Make(ctx, props)
	if err != nil {
		return itemsync.Item{}, err
	}
	return f.Kept(made, c)
}

// search asks the collection at u for the resources whose name begins with
// name.
func (c *Client) search(ctx context.Context, u *url.URL, name itemsync.Name, take func(json.RawMessage) error) error {
	query := url.Values{paramFilter: {
		FieldProperties + "/Any(ep: ep/id eq " + quoted(propertyName) + " and startswith(ep/value, " + quoted(string(name)) + "))",
	}}
	withName(query)
	at := *u
	at.RawQuery = query.Encode()
	_, err := c.each(ctx, &at, take)
	return err
}
