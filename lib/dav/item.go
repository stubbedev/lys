package dav

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// ETag is the version of an item.
type ETag string

// etagOf reads an entity tag. A weak one names a version as well as a
// strong one does, but a conditional request with it never holds, so its
// mark goes: servers behind a proxy that compresses answers have them.
func etagOf(s string) ETag { return ETag(strings.TrimPrefix(strings.TrimSpace(s), "W/")) }

// Item is one event, todo or card as the server holds it.
type Item struct {
	Href        Href
	ETag        ETag
	ContentType string
	Data        []byte
}

// Stamp is the version an item is at.
type Stamp struct {
	Href Href
	ETag ETag
}

// Delta is what changed in a collection.
type Delta struct {
	Changed []Stamp
	Removed []Href
	// Token is where the next look begins.
	Token string
	// More is a server that told a part of what changed; the rest follows
	// from Token.
	More bool
}

// errNoETag is an item whose version the server does not say, so that no
// change to it could be told or made safely.
var errNoETag = errors.New("the server gives it no ETag")

// stamp is the version r tells of.
func (r Response) stamp() (Stamp, error) {
	u, err := r.URL()
	if err != nil {
		return Stamp{}, err
	}
	etag := etagOf(r.text(PropETag))
	if etag == "" {
		return Stamp{}, fmt.Errorf("%s: %w", u.Redacted(), errNoETag)
	}
	return Stamp{Href: HrefOf(u), ETag: etag}, nil
}

// isItself reports that r, which is about the resource at, is the
// collection that was asked for its items, or another one below it.
func (r Response) isItself(at, collection *url.URL) bool {
	return r.is(ElemCollection) || strings.TrimSuffix(string(HrefOf(at)), "/") == strings.TrimSuffix(string(HrefOf(collection)), "/")
}

// Changes tells what changed in the collection at u since token, "" for
// everything it holds (RFC 6578). A token the server no longer knows is
// ErrSyncToken.
func (c *Client) Changes(ctx context.Context, u *url.URL, token string) (Delta, error) {
	ms, err := c.Report(ctx, u, 0, Node(ElemSyncCollection,
		Leaf(PropSyncToken, token), Leaf(ElemSyncLevel, "1"), Node(ElemProp, Named(PropETag, PropResourceType)...)))
	if status, ok := errors.AsType[*StatusError](err); ok && token != "" && status.Code == http.StatusGone {
		return Delta{}, fmt.Errorf("%w: %w", ErrSyncToken, err)
	}
	if err != nil {
		return Delta{}, err
	}
	if ms.SyncToken == "" {
		return Delta{}, fmt.Errorf("%s %s: the server gives no sync token", MethodReport, u.Redacted())
	}
	d := Delta{Token: ms.SyncToken}
	for _, r := range ms.Responses {
		at, err := r.URL()
		if err != nil {
			return Delta{}, err
		}
		href := HrefOf(at)
		switch {
		case r.Status == http.StatusInsufficientStorage:
			d.More = true
		case r.Status == http.StatusNotFound || r.Status == http.StatusGone:
			d.Removed = append(d.Removed, href)
		case r.Status != 0 && r.Status/100 != 2:
			return Delta{}, &StatusError{Method: MethodReport, URL: at, Code: r.Status, Condition: r.Condition}
		case r.isItself(at, ms.URL):
		default:
			s, err := r.stamp()
			if err != nil {
				return Delta{}, err
			}
			d.Changed = append(d.Changed, s)
		}
	}
	return d, nil
}

// List is every item of the collection at u with its version, for a
// server that does not tell what changed.
func (c *Client) List(ctx context.Context, u *url.URL) ([]Stamp, error) {
	ms, err := c.Propfind(ctx, u, 1, PropETag, PropResourceType)
	if err != nil {
		return nil, err
	}
	out := make([]Stamp, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		at, err := r.URL()
		if err != nil {
			return nil, err
		}
		if r.isItself(at, ms.URL) {
			continue
		}
		s, err := r.stamp()
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// CTag is a value that changes with every item of the collection at u,
// "" from a server that has none.
func (c *Client) CTag(ctx context.Context, u *url.URL) (string, error) {
	r, err := c.propfindOne(ctx, u, PropCTag)
	if err != nil {
		return "", err
	}
	return r.text(PropCTag), nil
}

// multigetBatch is how many items one multiget asks for: servers refuse
// requests for too many.
const multigetBatch = 50

// Fetch reads the items at hrefs of the collection of kind at u. One
// that is no longer there is left out.
func (c *Client) Fetch(ctx context.Context, kind Kind, u *url.URL, hrefs []Href) ([]Item, error) {
	out := make([]Item, 0, len(hrefs))
	for batch := range slices.Chunk(hrefs, multigetBatch) {
		body := Node(kind.Multiget(), Node(ElemProp, Named(PropETag, PropContentType, kind.Data())...))
		wanted := make(map[Href]bool, len(batch))
		for _, h := range batch {
			body.Children = append(body.Children, Leaf(ElemHref, string(h)))
			wanted[h] = true
		}
		ms, err := c.Report(ctx, u, 1, body)
		if err != nil {
			return nil, err
		}
		for _, r := range ms.Responses {
			item, there, err := r.item(kind)
			if err != nil {
				return nil, err
			}
			if there && wanted[item.Href] {
				delete(wanted, item.Href)
				out = append(out, item)
			}
		}
	}
	return out, nil
}

// item is the item r tells of; there is false for one that is gone.
func (r Response) item(kind Kind) (item Item, there bool, err error) {
	u, err := r.URL()
	if err != nil {
		return Item{}, false, err
	}
	if r.Status == http.StatusNotFound || r.Status == http.StatusGone {
		return Item{}, false, nil
	}
	data, ok := r.Prop(kind.Data())
	if !ok {
		code := r.Status
		if len(r.Refused) > 0 {
			code = r.Refused[0]
		}
		if code == http.StatusNotFound {
			return Item{}, false, nil
		}
		return Item{}, false, &StatusError{Method: MethodReport, URL: u, Code: code, Condition: r.Condition}
	}
	s, err := r.stamp()
	if err != nil {
		return Item{}, false, err
	}
	contentType := r.text(PropContentType)
	if contentType == "" {
		contentType = kind.ContentType()
	}
	return Item{Href: s.Href, ETag: s.ETag, ContentType: contentType, Data: []byte(data.Text)}, true, nil
}

// Get reads the item at href on the server of u.
func (c *Client) Get(ctx context.Context, u *url.URL, href Href) (Item, error) {
	at, err := href.resolve(u)
	if err != nil {
		return Item{}, err
	}
	item := Item{Href: href}
	err = c.Exchange(ctx, Request{Method: http.MethodGet, URL: at, Accept: []int{http.StatusOK}}, func(resp *http.Response) error {
		item.ETag, item.ContentType = etagOf(resp.Header.Get(HeaderETag)), resp.Header.Get("Content-Type")
		if item.ETag == "" {
			return errNoETag
		}
		item.Data, err = io.ReadAll(resp.Body)
		return err
	})
	if err != nil {
		return Item{}, err
	}
	return item, nil
}

// Create writes a new item at item.Href on the server of u, and returns
// its version. One that exists there already stays as it is, and the
// error is ErrChanged. The version is "" when the server does not vouch
// that it holds the bytes as they were sent; Get tells what it holds.
func (c *Client) Create(ctx context.Context, u *url.URL, item Item) (ETag, error) {
	return c.put(ctx, u, item, http.Header{HeaderIfNoneMatch: {"*"}})
}

// Replace writes item over the one at item.Href whose version is
// item.ETag, and returns its new version as Create does. One at another
// version stays as it is, and the error is ErrChanged.
func (c *Client) Replace(ctx context.Context, u *url.URL, item Item) (ETag, error) {
	return c.put(ctx, u, item, http.Header{HeaderIfMatch: {string(item.ETag)}})
}

func (c *Client) put(ctx context.Context, u *url.URL, item Item, header http.Header) (ETag, error) {
	at, err := item.Href.resolve(u)
	if err != nil {
		return "", err
	}
	header.Set("Content-Type", item.ContentType)
	h, err := c.send(ctx, Request{
		Method: http.MethodPut, URL: at, Header: header, Body: bytes.NewReader(item.Data),
		Accept: []int{http.StatusOK, http.StatusCreated, http.StatusNoContent},
	})
	if err != nil {
		return "", err
	}
	etag := h.Get(HeaderETag)
	if strings.HasPrefix(etag, "W/") {
		return "", nil
	}
	return ETag(etag), nil
}

// Delete removes the item at s.Href on the server of u whose version is
// s.ETag. One at another version stays, and the error is ErrChanged.
func (c *Client) Delete(ctx context.Context, u *url.URL, s Stamp) error {
	at, err := s.Href.resolve(u)
	if err != nil {
		return err
	}
	_, err = c.send(ctx, Request{
		Method: http.MethodDelete, URL: at, Header: http.Header{HeaderIfMatch: {string(s.ETag)}},
		Accept: []int{http.StatusOK, http.StatusNoContent},
	})
	return err
}
