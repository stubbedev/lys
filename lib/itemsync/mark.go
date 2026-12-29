package itemsync

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// unmarkings is how many marks one sync takes off by requests of their own.
const unmarkings = 50

// note remembers whether the item at ref has a mark.
func (e *Engine) note(ref Ref, marked bool) {
	if marked {
		e.marked[ref] = true
		return
	}
	delete(e.marked, ref)
}

// unmark takes the marks off items that are recorded with their Ref, some at a
// time. One that is about to be written loses it with that.
func (e *Engine) unmark(ctx context.Context) error {
	remote, ok := e.cfg.Remote.(Marking)
	if !ok || len(e.marked) == 0 {
		return nil
	}
	refs := slices.Sorted(maps.Keys(e.marked))
	refs = refs[:min(len(refs), unmarkings)]
	var records []Record
	if err := e.cfg.Store.Update(ctx, func(tx Tx) error {
		var err error
		records, err = tx.ByRef(ctx, refs)
		return err
	}); err != nil {
		return fmt.Errorf("read the items to take marks off: %w", err)
	}
	known := make(map[Ref]Record, len(records))
	for _, r := range records {
		known[r.Ref] = r
	}
	for _, ref := range refs {
		r, ok := known[ref]
		if ok && r.Edit != nil && r.Edit.State == Queued {
			continue
		}
		if ok {
			item, err := remote.Unmark(ctx, r.stamp())
			switch {
			case errors.Is(err, ErrConflict), errors.Is(err, ErrGone), errors.Is(err, ErrRefused):
			case err != nil:
				return fmt.Errorf("take the mark off an item: %w", err)
			default:
				if _, err := e.one(ctx, r.ID, func(r Record) result { return meet(r, item, e.sense, e.fresh) }); err != nil {
					return err
				}
			}
		}
		delete(e.marked, ref)
	}
	return nil
}
