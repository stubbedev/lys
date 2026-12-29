package restsync

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/remote"
)

// Shelf changes the collections of an account, each by its ID.
type Shelf interface {
	Rename(ctx context.Context, id, name string) error
	Remove(ctx context.Context, id string) error
}

// Home is the collections of an account, each by its place, which is an address
// that ends with its ID.
type Home[S Shelf] struct {
	open   func() (S, error)
	places string
}

// NewHome is the collections below an address, on the shelf that open gives each
// time something is asked.
func NewHome[S Shelf](below *url.URL, open func() (S, error)) Home[S] {
	return Home[S]{open: open, places: below.String() + "/"}
}

// Place is where the collection id is.
func (h Home[S]) Place(id string) string { return h.places + url.PathEscape(id) }

// Has reports a place of the account.
func (h Home[S]) Has(place string) bool { return strings.HasPrefix(place, h.places) }

// Shelf is the shelf.
func (h Home[S]) Shelf() (S, error) { return h.open() }

func (h Home[S]) at(place string) (S, string, error) {
	id, err := url.PathUnescape(strings.TrimPrefix(place, h.places))
	if err != nil {
		var none S
		return none, "", fmt.Errorf("the collection at %q: %w", place, err)
	}
	shelf, err := h.open()
	return shelf, id, err
}

// Remote is the collection at a place, which of finds once it is asked.
func (h Home[S]) Remote(place string, of func(ctx context.Context, shelf S, id string) (itemsync.Remote, error)) itemsync.Remote {
	return remote.NewLate(func(ctx context.Context) (itemsync.Remote, error) {
		shelf, id, err := h.at(place)
		if err != nil {
			return nil, err
		}
		return of(ctx, shelf, id)
	})
}

// Rename has the collection at a place be called name.
func (h Home[S]) Rename(ctx context.Context, place, name string) error {
	shelf, id, err := h.at(place)
	if err != nil {
		return err
	}
	return shelf.Rename(ctx, id, name)
}

// Remove deletes the collection at a place with all it has. One that is gone is
// no error.
func (h Home[S]) Remove(ctx context.Context, place string) error {
	shelf, id, err := h.at(place)
	if err != nil {
		return err
	}
	if err := shelf.Remove(ctx, id); err != nil && !errors.Is(err, dav.ErrNotFound) {
		return err
	}
	return nil
}
