package itemsync

import (
	"context"
	"errors"
	"fmt"
)

// ErrChanged is an item that holds something else than the user saw when
// deleting it.
var ErrChanged = errors.New("the item has changed")

// Create adds an item.
func (e *Engine) Create(ctx context.Context, c Content) (ID, error) {
	ids, err := e.CreateAll(ctx, c)
	if err != nil {
		return "", err
	}
	return ids[0], nil
}

// CreateAll adds an item of each content, all or none.
func (e *Engine) CreateAll(ctx context.Context, contents ...Content) ([]ID, error) {
	ids := make([]ID, len(contents))
	_, err := e.apply(ctx, func(_ Tx, out *outcome) error {
		for i, c := range contents {
			id, name := e.fresh()
			ids[i] = id
			out.add(nil, keep(Record{ID: id, Name: name}.changed(&c, e.cfg.Now())))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("add %d items: %w", len(contents), err)
	}
	e.Kick()
	return ids, nil
}

// Edit changes the item id, which held from when the user began, to hold
// to. What the server changed meanwhile is kept with it, if need be by
// leaving the item as it is and adding to as a new one, whose ID it then
// returns. An item that was deleted meanwhile is brought back, so Edit is
// also how a deletion is undone.
func (e *Engine) Edit(ctx context.Context, id ID, from, to Content) (ID, error) {
	at := id
	_, err := e.apply(ctx, func(tx Tx, out *outcome) error {
		found, err := tx.ByID(ctx, []ID{id})
		if err != nil {
			return err
		}
		if len(found) == 0 {
			_, name := e.fresh()
			out.add(nil, keep(Record{ID: id, Name: name}.changed(&to, e.cfg.Now())))
			return nil
		}
		r := found[0]
		next, ok := e.rebase(r.Shown(), from, to)
		if ok {
			out.add(&r, keep(r.changed(&next, e.cfg.Now())))
			return nil
		}
		copied, name := e.fresh()
		at = copied
		own := e.cfg.Rules.Copy(to, copied)
		out.add(nil, keep(Record{ID: copied, Name: name}.changed(&own, e.cfg.Now())))
		out.conflicts = append(out.conflicts, Conflict{Kind: Copied, ID: id, Copy: copied})
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("change an item: %w", err)
	}
	e.Kick()
	return at, nil
}

// rebase is the change from one content to another made to shown, what
// the item holds now.
func (e *Engine) rebase(shown *Content, from, to Content) (Content, bool) {
	if shown == nil || *shown == from {
		return to, true
	}
	return e.cfg.Rules.Merge(from, to, *shown)
}

// Delete deletes the item id, which holds from. One that holds something
// else by now stays, and the error is ErrChanged.
func (e *Engine) Delete(ctx context.Context, id ID, from Content) error {
	_, err := e.apply(ctx, func(tx Tx, out *outcome) error {
		found, err := tx.ByID(ctx, []ID{id})
		for _, r := range found {
			switch shown := r.Shown(); {
			case shown == nil:
			case *shown != from:
				return ErrChanged
			default:
				out.add(&r, keep(r.changed(nil, e.cfg.Now())))
			}
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("delete an item: %w", err)
	}
	e.Kick()
	return nil
}

// Discard gives up the change to the item id that the server has not
// confirmed: the item holds what the server has again, and one the server
// has not is gone.
func (e *Engine) Discard(ctx context.Context, id ID) error {
	_, err := e.one(ctx, id, func(r Record) result {
		if r.Edit == nil {
			return keep(&r)
		}
		var back *Content
		if r.Base != nil {
			back = &r.Base.Content
		}
		return keep(r.changed(back, e.cfg.Now()))
	})
	if err != nil {
		return fmt.Errorf("give up a change: %w", err)
	}
	e.Kick()
	return nil
}

// RetryOne has the change to the item id sent now, if there is one.
func (e *Engine) RetryOne(ctx context.Context, id ID) error {
	_, err := e.one(ctx, id, func(r Record) result {
		if r.Edit != nil {
			r = r.again(e.cfg.Now())
		}
		return keep(&r)
	})
	if err != nil {
		return fmt.Errorf("send a change again: %w", err)
	}
	e.Kick()
	return nil
}

// Retry has every change sent now, those the server refused and those
// that wait after a failure too: the user asks for it, or the network is
// back.
func (e *Engine) Retry(ctx context.Context) error {
	_, err := e.apply(ctx, func(tx Tx, out *outcome) error {
		edits, err := tx.Edits(ctx)
		for _, r := range edits {
			next := r.again(e.cfg.Now())
			out.add(&r, keep(&next))
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("send the changes again: %w", err)
	}
	e.Kick()
	return nil
}
