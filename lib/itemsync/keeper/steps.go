package keeper

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/itemsync"
)

// ErrNotKept is a collection that is not synced.
var ErrNotKept = errors.New("no such collection")

func (k *Keeper[ID]) engine(id ID) (*itemsync.Engine, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	o, ok := k.kept[id]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrNotKept, id)
	}
	return o.engine, nil
}

// Discard gives up a change that the server refused.
func (k *Keeper[ID]) Discard(ctx context.Context, id ID, item itemsync.ID) error {
	engine, err := k.engine(id)
	if err != nil {
		return err
	}
	return engine.Discard(ctx, item)
}

// Step is what a change makes of one item: nil Before for one it makes, nil
// After for one it deletes.
type Step[ID ~string] struct {
	In            ID
	Item          itemsync.ID
	Before, After *itemsync.Content
}

// Back is the step that undoes s.
func (s Step[ID]) Back() Step[ID] { return Step[ID]{s.In, s.Item, s.After, s.Before} }

// Revertible reports whether undoing s, whose item now holds held, nil for
// nothing, loses nothing that was changed since.
func (s Step[ID]) Revertible(rules itemsync.Rules, held *itemsync.Content) bool {
	switch {
	case s.After == nil:
		return held == nil
	case held == nil:
		return false
	case *held == *s.After:
		return true
	case s.Before == nil:
		return false
	}
	_, ok := rules.Merge(*s.After, *s.Before, *held)
	return ok
}

// Write takes steps, all or, as far as nothing else fails besides, none, and
// gives them with the items they made.
func (k *Keeper[ID]) Write(ctx context.Context, steps []Step[ID]) ([]Step[ID], error) {
	steps = slices.Clone(steps)
	made := map[ID][]int{}
	var order []ID
	for i, st := range steps {
		if _, err := k.engine(st.In); err != nil {
			return nil, err
		}
		if st.Item == "" {
			if made[st.In] == nil {
				order = append(order, st.In)
			}
			made[st.In] = append(made[st.In], i)
		}
	}
	taken := make([]Step[ID], 0, len(steps))
	was := make([]bool, len(steps))
	failed := func(err error) ([]Step[ID], error) {
		ctx := context.WithoutCancel(ctx)
		for _, st := range slices.Backward(taken) {
			if _, back := k.take(ctx, st.Back()); back != nil {
				err = errors.Join(err, back)
			}
		}
		return nil, err
	}
	for _, id := range order {
		engine, err := k.engine(id)
		if err != nil {
			return failed(err)
		}
		contents := make([]itemsync.Content, len(made[id]))
		for i, at := range made[id] {
			contents[i] = *steps[at].After
		}
		items, err := engine.CreateAll(ctx, contents...)
		if err != nil {
			return failed(err)
		}
		for i, at := range made[id] {
			steps[at].Item, was[at] = items[i], true
			taken = append(taken, steps[at])
		}
	}
	for i, st := range steps {
		if was[i] {
			continue
		}
		item, err := k.take(ctx, st)
		if err != nil {
			return failed(err)
		}
		steps[i].Item = item
		taken = append(taken, steps[i])
	}
	return steps, nil
}

// take takes a step of an item that has a name.
func (k *Keeper[ID]) take(ctx context.Context, st Step[ID]) (itemsync.ID, error) {
	engine, err := k.engine(st.In)
	if err != nil {
		return "", err
	}
	switch {
	case st.After == nil && st.Before == nil:
		return st.Item, nil
	case st.After == nil:
		return st.Item, engine.Delete(ctx, st.Item, *st.Before)
	case st.Before == nil:
		return engine.Edit(ctx, st.Item, *st.After, *st.After)
	default:
		return engine.Edit(ctx, st.Item, *st.Before, *st.After)
	}
}
