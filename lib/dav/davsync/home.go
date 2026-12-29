package davsync

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/remote"
)

// ErrNoCollection is a place at which a server has none.
var ErrNoCollection = errors.New("the server has no such collection")

// Home is the calendars or the address books of an account on a server, each
// by its place, which is its address. The account is looked for once something
// is asked of it.
type Home struct {
	kind  dav.Kind
	find  func(context.Context) (*dav.Account, error)
	newID func() string

	mu      sync.Mutex
	account *dav.Account
	known   map[string]dav.Collection
}

// NewHome is what find finds of kind. newID names what is made there.
func NewHome(kind dav.Kind, find func(context.Context) (*dav.Account, error), newID func() string) *Home {
	return &Home{kind: kind, find: find, newID: newID}
}

// Account is the account, which is kept once it is found.
func (h *Home) Account(ctx context.Context) (*dav.Account, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.account == nil {
		account, err := h.find(ctx)
		if err != nil {
			return nil, err
		}
		h.account = account
	}
	return h.account, nil
}

// Collections are those the server lists.
func (h *Home) Collections(ctx context.Context) ([]dav.Collection, error) {
	account, err := h.Account(ctx)
	if err != nil {
		return nil, err
	}
	cols, err := account.Collections(ctx)
	if err != nil {
		return nil, err
	}
	known := make(map[string]dav.Collection, len(cols))
	for _, col := range cols {
		known[col.URL.String()] = col
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.known = known
	return cols, nil
}

func (h *Home) look(place string) (dav.Collection, *dav.Account) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.known[place], h.account
}

// at is the collection at a place.
func (h *Home) at(ctx context.Context, place string) (itemsync.Remote, error) {
	col, account := h.look(place)
	if col.URL == nil {
		if _, err := h.Collections(ctx); err != nil {
			return nil, err
		}
		if col, account = h.look(place); col.URL == nil {
			return nil, fmt.Errorf("%w: %s", ErrNoCollection, place)
		}
	}
	return New(account.Client, h.kind, col), nil
}

// Remote is the collection at a place, which it finds once it is asked.
func (h *Home) Remote(place string) itemsync.Remote {
	return remote.NewLate(func(ctx context.Context) (itemsync.Remote, error) { return h.at(ctx, place) })
}

// Make has made make a collection at an address, and gives its place.
func (h *Home) Make(ctx context.Context, made func(c *dav.Client, at *url.URL) error) (place string, err error) {
	account, err := h.Account(ctx)
	if err != nil {
		return "", err
	}
	if len(account.Homes) == 0 {
		return "", fmt.Errorf("%w: it is of one collection alone", dav.ErrForbidden)
	}
	at := account.Homes[0].JoinPath(h.newID() + "/")
	if err := made(account.Client, at); err != nil {
		return "", err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.known = nil
	return at.String(), nil
}

// on does something with the collection at a place.
func (h *Home) on(ctx context.Context, place string, do func(*dav.Client, *url.URL) error) error {
	account, err := h.Account(ctx)
	if err != nil {
		return err
	}
	u, err := url.Parse(place)
	if err != nil {
		return err
	}
	return do(account.Client, u)
}

// Restyle has the collection at a place look as look.
func (h *Home) Restyle(ctx context.Context, place string, look dav.Look) error {
	return h.on(ctx, place, func(c *dav.Client, u *url.URL) error { return c.Restyle(ctx, h.kind, u, look) })
}

// Remove deletes the collection at a place with all it has. One that is gone is
// no error.
func (h *Home) Remove(ctx context.Context, place string) error {
	return h.on(ctx, place, func(c *dav.Client, u *url.URL) error {
		if err := c.Remove(ctx, u); err != nil && !errors.Is(err, dav.ErrNotFound) {
			return err
		}
		return nil
	})
}
