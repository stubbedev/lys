package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
)

// another is the part of an itemsync.Remote that is alike for every calendar
// that is not the user's to change, whose Changes give each item whole. what
// names it.
type another struct{ what string }

// whole are all the events of c as Changes gives them.
func whole(c *ical.Calendar, next itemsync.Token) itemsync.Changes {
	out := itemsync.Changes{Complete: true, Next: next}
	for _, part := range c.Apart() {
		text := string(part.Encode())
		sum := sha256.Sum256([]byte(text))
		out.Changed = append(out.Changed, itemsync.Change{
			Ref: itemsync.Ref(part.Entries()[0].UID), ETag: itemsync.ETag(hex.EncodeToString(sum[:])),
			Content: &itemsync.Content{Type: mediatype.Calendar, Data: text},
		})
	}
	return out
}

// Fetch implements itemsync.Remote.
func (another) Fetch(context.Context, []itemsync.Ref) ([]itemsync.Item, error) { return nil, nil }

// Find implements itemsync.Remote.
func (another) Find(context.Context, itemsync.Name) (*itemsync.Item, error) { return nil, nil }

func (a another) refused() error {
	return fmt.Errorf("%w: %s is another's", itemsync.ErrRefused, a.what)
}

// Create implements itemsync.Remote.
func (a another) Create(context.Context, itemsync.Name, itemsync.Content) (itemsync.Item, error) {
	return itemsync.Item{}, a.refused()
}

// Replace implements itemsync.Remote.
func (a another) Replace(context.Context, itemsync.Stamp, itemsync.Content) (itemsync.Item, error) {
	return itemsync.Item{}, a.refused()
}

// Delete implements itemsync.Remote.
func (a another) Delete(context.Context, itemsync.Stamp) error { return a.refused() }
