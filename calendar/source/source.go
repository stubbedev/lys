// Package source is where the calendars that are on no server are kept, each an
// itemsync.Remote: by lys alone, in a folder of .ics files, or at an address
// on the web.
package source

import (
	"context"

	"github.com/stubbedev/lys/lib/itemsync"
)

// Local is a calendar kept by lys alone: it takes whatever is changed as it is
// and never has anything new.
type Local struct{}

// kept is the version of every item of a Local calendar, and where each look
// at it begins.
const kept = "kept"

// Changes implements itemsync.Remote.
func (Local) Changes(context.Context, itemsync.Token) (itemsync.Changes, error) {
	return itemsync.Changes{Next: kept}, nil
}

// Fetch implements itemsync.Remote.
func (Local) Fetch(context.Context, []itemsync.Ref) ([]itemsync.Item, error) { return nil, nil }

// Find implements itemsync.Remote.
func (Local) Find(context.Context, itemsync.Name) (*itemsync.Item, error) { return nil, nil }

// Create implements itemsync.Remote.
func (Local) Create(_ context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	return itemsync.Item{Ref: itemsync.Ref(name), ETag: kept, Content: c}, nil
}

// Replace implements itemsync.Remote.
func (Local) Replace(_ context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	return itemsync.Item{Ref: at.Ref, ETag: kept, Content: c}, nil
}

// Delete implements itemsync.Remote.
func (Local) Delete(context.Context, itemsync.Stamp) error { return nil }
