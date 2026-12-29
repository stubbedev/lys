// Package remote has the itemsync.Remotes of collections that are on no server
// or on one that is not known yet.
package remote

import (
	"context"

	"github.com/stubbedev/lys/lib/itemsync"
)

// Local is a collection kept by lys alone: it takes whatever is changed as it is
// and never has anything new.
type Local struct{}

// kept is the version of every item of a Local collection, and where each look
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
