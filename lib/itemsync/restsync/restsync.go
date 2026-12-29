// Package restsync is what the itemsync.Remotes of the servers that are
// spoken to in HTTP have in common: what a status means to a sync, and, for
// servers that keep an item as a JSON resource with properties of their own,
// how one is read, changed and turned into content and back.
package restsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
)

// Meaning is err as itemsync knows it. A status that sending the same
// again would not change is a refusal, unless the server says when to try
// again, or that it was asked too much, which Google answers with a 403 too.
// Others, a sign-in that ended among them, are not the item's fault.
func Meaning(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, dav.ErrChanged):
		return fmt.Errorf("%w: %w", itemsync.ErrConflict, err)
	case errors.Is(err, dav.ErrNotFound):
		return fmt.Errorf("%w: %w", itemsync.ErrGone, err)
	}
	refused, ok := errors.AsType[*dav.StatusError](err)
	if !ok || refused.Wait > 0 || overused(refused.Body) {
		return err
	}
	switch refused.Code {
	case http.StatusBadRequest, http.StatusForbidden, http.StatusMethodNotAllowed, http.StatusConflict, http.StatusRequestEntityTooLarge,
		http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity, http.StatusInsufficientStorage:
		return fmt.Errorf("%w: %w", itemsync.ErrRefused, err)
	}
	return err
}

// overused reports the answer of a Google service that was asked too much.
func overused(body []byte) bool {
	var says struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &says) != nil {
		return false
	}
	for _, e := range says.Error.Errors {
		switch e.Reason {
		case "rateLimitExceeded", "userRateLimitExceeded", "quotaExceeded", "dailyLimitExceeded":
			return true
		}
	}
	return false
}

// Created is Meaning for an item that was to be made: where there is
// nothing, it is the collection that is gone.
func Created(err error) error {
	if errors.Is(err, dav.ErrNotFound) {
		return fmt.Errorf("%w: the collection is gone: %w", itemsync.ErrRefused, err)
	}
	return Meaning(err)
}

// Send sends r with body as JSON, nil for none, and reads the JSON it is
// answered with into answer, nil for one that does not matter.
func Send(ctx context.Context, c *dav.Client, r dav.Request, body, answer any) error {
	r.Accept = []int{http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent}
	if body != nil {
		text, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%s %s: %w", r.Method, r.URL.Redacted(), err)
		}
		r.Header = maps.Clone(r.Header)
		if r.Header == nil {
			r.Header = http.Header{}
		}
		r.Header.Set("Content-Type", mediatype.JSON)
		r.Body = bytes.NewReader(text)
	}
	return c.Exchange(ctx, r, func(resp *http.Response) error {
		if answer == nil {
			return nil
		}
		return json.NewDecoder(resp.Body).Decode(answer)
	})
}

// Resource is an item as the server has it.
type Resource struct {
	itemsync.Stamp
	JSON json.RawMessage
}

// Shape is how content becomes properties of a resource, and a resource
// content.
type Shape interface {
	// Read is what a resource says.
	Read(resource json.RawMessage) (itemsync.Content, error)
	// Write are the properties of a new resource that says c.
	Write(c itemsync.Content) (Props, error)
	// Change are the properties that a resource has to be given to say c.
	Change(resource json.RawMessage, c itemsync.Content) (Props, error)
	// Whole is itemsync.Partial's.
	Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool)
}

// Items are the items of a collection whose server keeps each as a JSON
// resource below the collection's own address.
type Items struct {
	Client *dav.Client
	URL    *url.URL
	// Header goes with every request, and Query with those that read one
	// item.
	Header http.Header
	Query  string
	// ETag is the property that holds the version of a resource.
	ETag  string
	Shape Shape
	// Gone reports a resource that the server still answers with though it
	// is deleted; nil for a server that has none.
	Gone func(resource json.RawMessage) bool
	// Marked reports a resource that has the mark of one that was made here;
	// nil for a server whose resources need none.
	Marked func(resource json.RawMessage) bool
}

// Request is a request for u with the header of the items.
func (i Items) Request(method string, u *url.URL) dav.Request {
	return dav.Request{Method: method, URL: u, Header: i.Header}
}

// At is the address of the item at ref.
func (i Items) At(ref itemsync.Ref) *url.URL { return i.URL.JoinPath(url.PathEscape(string(ref))) }

// Whence is the address that the item at ref is read from.
func (i Items) Whence(ref itemsync.Ref) *url.URL {
	u := i.At(ref)
	u.RawQuery = i.Query
	return u
}

// Resource reads the stamp of a resource.
func (i Items) Resource(resource json.RawMessage) (Resource, error) {
	var props map[string]json.RawMessage
	if err := json.Unmarshal(resource, &props); err != nil {
		return Resource{}, fmt.Errorf("read an item: %w", err)
	}
	r := Resource{JSON: resource}
	for name, to := range map[string]any{"id": &r.Ref, i.ETag: &r.ETag} {
		if value, ok := props[name]; ok {
			if err := json.Unmarshal(value, to); err != nil {
				return Resource{}, fmt.Errorf("read the %s of an item: %w", name, err)
			}
		}
	}
	if r.Ref == "" {
		return Resource{}, errors.New("read an item: it has no id")
	}
	return r, nil
}

// Item is the resource r as an item.
func (i Items) Item(r Resource) (itemsync.Item, error) {
	c, err := i.Shape.Read(r.JSON)
	if err != nil {
		return itemsync.Item{}, fmt.Errorf("read the item %s: %w", r.Ref, err)
	}
	return itemsync.Item{Ref: r.Ref, ETag: r.ETag, Content: c, Marked: i.Marked != nil && i.Marked(r.JSON)}, nil
}

// send sends a request that is answered with a resource.
func (i Items) send(ctx context.Context, r dav.Request, props Props) (Resource, error) {
	var body any
	if props != nil {
		body = props
	}
	var answer json.RawMessage
	if err := Send(ctx, i.Client, r, body, &answer); err != nil {
		return Resource{}, err
	}
	return i.Resource(answer)
}

// Get reads the item at ref.
func (i Items) Get(ctx context.Context, ref itemsync.Ref) (Resource, error) {
	r, err := i.send(ctx, i.Request(http.MethodGet, i.Whence(ref)), nil)
	if err == nil && i.Gone != nil && i.Gone(r.JSON) {
		return Resource{}, fmt.Errorf("%w: %s is marked as deleted", itemsync.ErrGone, ref)
	}
	return r, Meaning(err)
}

// Make makes an item of props.
func (i Items) Make(ctx context.Context, props Props) (Resource, error) {
	r, err := i.send(ctx, i.Request(http.MethodPost, i.URL), props)
	return r, Created(err)
}

// matching is a request that is for one version of an item alone.
func (i Items) matching(method string, at itemsync.Stamp) dav.Request {
	r := i.Request(method, i.At(at.Ref))
	r.Header = r.Header.Clone()
	if r.Header == nil {
		r.Header = http.Header{}
	}
	if at.ETag != "" {
		r.Header.Set(dav.HeaderIfMatch, string(at.ETag))
	}
	return r
}

// Patch gives the item at its version props. Without any it is left alone,
// and what held is.
func (i Items) Patch(ctx context.Context, held Resource, props Props) (Resource, error) {
	if len(props) == 0 {
		return held, nil
	}
	r, err := i.send(ctx, i.matching(http.MethodPatch, held.Stamp), props)
	return r, Meaning(err)
}

// Drop deletes the item at its version.
func (i Items) Drop(ctx context.Context, at itemsync.Stamp) error {
	return Meaning(Send(ctx, i.Client, i.matching(http.MethodDelete, at), nil, nil))
}

// Held is the item at a version: ErrConflict for one at another. Neither
// Microsoft nor Google documents that it heeds If-Match for these
// resources, so it is compared here before anything is changed.
func (i Items) Held(ctx context.Context, at itemsync.Stamp) (Resource, error) {
	held, err := i.Get(ctx, at.Ref)
	if err != nil {
		return Resource{}, err
	}
	return held, At(held.Stamp, at)
}

// At is ErrConflict for an item that is not at the version wanted.
func At(held, wanted itemsync.Stamp) error {
	if held.ETag != wanted.ETag {
		return fmt.Errorf("%w: the item %s is at %s, not at %s", itemsync.ErrConflict, wanted.Ref, held.ETag, wanted.ETag)
	}
	return nil
}

// Fetch implements itemsync.Remote.
func (i Items) Fetch(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	out := make([]itemsync.Item, 0, len(refs))
	for _, ref := range refs {
		r, err := i.Get(ctx, ref)
		if errors.Is(err, itemsync.ErrGone) {
			continue
		}
		if err != nil {
			return nil, err
		}
		item, err := i.Item(r)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// Replace implements itemsync.Remote. It sends the properties alone that
// what is said now differs in, so that the rest stays as it is.
func (i Items) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	held, err := i.Held(ctx, at)
	if err != nil {
		return itemsync.Item{}, err
	}
	props, err := i.Shape.Change(held.JSON, c)
	if err != nil {
		return itemsync.Item{}, err
	}
	if held, err = i.Patch(ctx, held, props); err != nil {
		return itemsync.Item{}, err
	}
	return i.Kept(held, c)
}

// Kept is the item r, which c was made to be, with what of c the server has
// no place for.
func (i Items) Kept(r Resource, c itemsync.Content) (itemsync.Item, error) {
	item, err := i.Item(r)
	if err != nil {
		return itemsync.Item{}, err
	}
	item.Content, _ = i.Shape.Whole(c, item.Content)
	return item, nil
}

// Delete implements itemsync.Remote.
func (i Items) Delete(ctx context.Context, at itemsync.Stamp) error {
	if _, err := i.Held(ctx, at); err != nil {
		return err
	}
	return i.Drop(ctx, at)
}

// Whole implements itemsync.Partial.
func (i Items) Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool) {
	return i.Shape.Whole(kept, got)
}
