package itemsynctest

import (
	"context"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/remote"
)

// Translated is a Remote of items that are not Fields, for a World to sync
// Fields with. To makes an item of Fields, and From reads what of one a run
// sets.
type Translated struct {
	Remote itemsync.Partial
	To     func(Fields) itemsync.Content
	From   func(itemsync.Content) Fields
}

func (t Translated) to(c itemsync.Content) itemsync.Content   { return t.To(ParseFields(c)) }
func (t Translated) from(c itemsync.Content) itemsync.Content { return t.From(c).Content() }

func (t Translated) item(i itemsync.Item, err error) (itemsync.Item, error) {
	if err == nil {
		i.Content = t.from(i.Content)
	}
	return i, err
}

// Changes implements itemsync.Remote.
func (t Translated) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	out, err := t.Remote.Changes(ctx, since)
	for i, c := range out.Changed {
		if c.Content != nil {
			fields := t.from(*c.Content)
			out.Changed[i].Content = &fields
		}
	}
	return out, err
}

// Fetch implements itemsync.Remote.
func (t Translated) Fetch(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	out, err := t.Remote.Fetch(ctx, refs)
	for i := range out {
		out[i].Content = t.from(out[i].Content)
	}
	return out, err
}

// Find implements itemsync.Remote.
func (t Translated) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	found, err := t.Remote.Find(ctx, name)
	if found != nil {
		found.Content = t.from(found.Content)
	}
	return found, err
}

// Create implements itemsync.Remote.
func (t Translated) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	return t.item(t.Remote.Create(ctx, name, t.to(c)))
}

// Replace implements itemsync.Remote.
func (t Translated) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	return t.item(t.Remote.Replace(ctx, at, t.to(c)))
}

// Unmark implements itemsync.Marking.
func (t Translated) Unmark(ctx context.Context, at itemsync.Stamp) (itemsync.Item, error) {
	return t.item(remote.Unmark(ctx, t.Remote, at))
}

// Delete implements itemsync.Remote.
func (t Translated) Delete(ctx context.Context, at itemsync.Stamp) error {
	return t.Remote.Delete(ctx, at)
}

// Whole implements itemsync.Partial.
func (t Translated) Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool) {
	whole, owed = t.Remote.Whole(t.to(kept), t.to(got))
	return t.from(whole), owed
}

// The names of the fields that a run sets, for what translates them.
const (
	Title = title
	Note  = note
)
