// Package davsync syncs a calendar or an address book on a DAV server
// with itemsync.
package davsync

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// Remote is a collection on a DAV server. It implements itemsync.Remote.
type Remote struct {
	client *dav.Client
	kind   dav.Kind
	col    dav.Collection
}

// New is the collection col of kind, as client lists it.
func New(client *dav.Client, kind dav.Kind, col dav.Collection) *Remote {
	return &Remote{client: client, kind: kind, col: col}
}

// A token says what it is: a server can learn or forget to tell what
// changed, and its other kind of token then means nothing.
const (
	syncToken = "sync:"
	ctagToken = "ctag:"
)

// Changes implements itemsync.Remote.
func (r *Remote) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	if !r.col.Syncs {
		return r.compare(ctx, since)
	}
	token, ok := strings.CutPrefix(string(since), syncToken)
	if !ok && since != "" {
		return itemsync.Changes{}, itemsync.ErrToken
	}
	d, err := r.client.Changes(ctx, r.col.URL, token)
	if errors.Is(err, dav.ErrSyncToken) {
		return itemsync.Changes{}, fmt.Errorf("%w: %w", itemsync.ErrToken, err)
	}
	if err != nil {
		return itemsync.Changes{}, err
	}
	out := itemsync.Changes{Changed: changes(d.Changed), Next: itemsync.Token(syncToken + d.Token), More: d.More}
	for _, h := range d.Removed {
		out.Removed = append(out.Removed, itemsync.Ref(h))
	}
	return out, nil
}

// compare lists every item, unless the ctag is still the one of since. It
// is read before the items are, so a change meanwhile is seen next time.
func (r *Remote) compare(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	ctag, err := r.client.CTag(ctx, r.col.URL)
	if err != nil {
		return itemsync.Changes{}, err
	}
	next := itemsync.Token(ctagToken + ctag)
	if ctag != "" && next == since {
		return itemsync.Changes{Next: next}, nil
	}
	all, err := r.client.List(ctx, r.col.URL)
	if err != nil {
		return itemsync.Changes{}, err
	}
	return itemsync.Changes{Changed: changes(all), Next: next, Complete: true}, nil
}

func changes(stamps []dav.Stamp) []itemsync.Change {
	out := make([]itemsync.Change, len(stamps))
	for i, s := range stamps {
		out[i].Stamp = itemsync.Stamp{Ref: itemsync.Ref(s.Href), ETag: itemsync.ETag(s.ETag)}
	}
	return out
}

// Fetch implements itemsync.Remote.
func (r *Remote) Fetch(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	hrefs := make([]dav.Href, len(refs))
	for i, ref := range refs {
		hrefs[i] = dav.Href(ref)
	}
	items, err := r.client.Fetch(ctx, r.kind, r.col.URL, hrefs)
	if err != nil {
		return nil, err
	}
	out := make([]itemsync.Item, len(items))
	for i, item := range items {
		out[i] = r.item(item.Href, item.ETag, string(item.Data))
	}
	return out, nil
}

func (r *Remote) item(href dav.Href, etag dav.ETag, data string) itemsync.Item {
	return itemsync.Item{
		Ref:  itemsync.Ref(href),
		ETag: itemsync.ETag(etag), Type: r.kind.ContentType(), Data: data,
	}
}

// href is where the item called name is made.
func (r *Remote) href(name itemsync.Name) dav.Href {
	return dav.HrefOf(r.col.URL.JoinPath(string(name) + r.kind.Extension()))
}

// Find implements itemsync.Remote.
func (r *Remote) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	return r.one(ctx, r.href(name))
}

// one is the item at href, nil when there is none.
func (r *Remote) one(ctx context.Context, href dav.Href) (*itemsync.Item, error) {
	found, err := r.Fetch(ctx, []itemsync.Ref{itemsync.Ref(href)})
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// Create implements itemsync.Remote.
func (r *Remote) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	item := dav.Item{Href: r.href(name), ContentType: r.kind.UploadType(), Data: contentline.Sent(c.Data)}
	etag, err := r.client.Create(ctx, r.col.URL, item)
	return r.written(ctx, item, etag, restsync.Created(err))
}

// Replace implements itemsync.Remote.
func (r *Remote) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	item := dav.Item{Href: dav.Href(at.Ref), ETag: dav.ETag(at.ETag), ContentType: r.kind.UploadType(), Data: contentline.Sent(c.Data)}
	etag, err := r.client.Replace(ctx, r.col.URL, item)
	return r.written(ctx, item, etag, restsync.Meaning(err))
}

// written is what the server holds once item was sent and it answered
// with etag, or failed with err.
func (r *Remote) written(ctx context.Context, item dav.Item, etag dav.ETag, err error) (itemsync.Item, error) {
	if err != nil {
		return itemsync.Item{}, err
	}
	if etag != "" {
		return r.item(item.Href, etag, string(item.Data)), nil
	}
	held, err := r.one(ctx, item.Href)
	if err != nil {
		return itemsync.Item{}, fmt.Errorf("read back what the server made of an item: %w", err)
	}
	if held == nil {
		return itemsync.Item{}, fmt.Errorf("read back what the server made of an item: %w", itemsync.ErrGone)
	}
	return *held, nil
}

// Delete implements itemsync.Remote.
func (r *Remote) Delete(ctx context.Context, at itemsync.Stamp) error {
	return restsync.Meaning(r.client.Delete(ctx, r.col.URL, dav.Stamp{Href: dav.Href(at.Ref), ETag: dav.ETag(at.ETag)}))
}
