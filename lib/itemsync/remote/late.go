package remote

import (
	"context"

	"github.com/stubbedev/lys/lib/itemsync"
)

// Late is a collection whose remote is found each time it is asked, so that it
// can be changed before there is one to be reached.
type Late func(context.Context) (itemsync.Remote, error)

func late[T any](ctx context.Context, l Late, do func(itemsync.Remote) (T, error)) (T, error) {
	r, err := l(ctx)
	if err != nil {
		var none T
		return none, err
	}
	return do(r)
}

// Changes implements itemsync.Remote.
func (l Late) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	return late(ctx, l, func(r itemsync.Remote) (itemsync.Changes, error) { return r.Changes(ctx, since) })
}

// Fetch implements itemsync.Remote.
func (l Late) Fetch(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	return late(ctx, l, func(r itemsync.Remote) ([]itemsync.Item, error) { return r.Fetch(ctx, refs) })
}

// Find implements itemsync.Remote.
func (l Late) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	return late(ctx, l, func(r itemsync.Remote) (*itemsync.Item, error) { return r.Find(ctx, name) })
}

// Create implements itemsync.Remote.
func (l Late) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	return late(ctx, l, func(r itemsync.Remote) (itemsync.Item, error) { return r.Create(ctx, name, c) })
}

// Replace implements itemsync.Remote.
func (l Late) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	return late(ctx, l, func(r itemsync.Remote) (itemsync.Item, error) { return r.Replace(ctx, at, c) })
}

// Delete implements itemsync.Remote.
func (l Late) Delete(ctx context.Context, at itemsync.Stamp) error {
	_, err := late(ctx, l, func(r itemsync.Remote) (struct{}, error) { return struct{}{}, r.Delete(ctx, at) })
	return err
}
