// Package itemsynctest is what the tests of a sync are made of: a store
// and a server in memory, items of a few fields with the rules that merge
// them, and a run of every order in which two changes, a sync and a crash
// can happen.
package itemsynctest

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/stubbedev/lys/lib/itemsync"
)

// Store is an itemsync.Store in memory.
type Store struct {
	mu      sync.Mutex
	token   itemsync.Token
	records map[itemsync.ID]itemsync.Record
}

// NewStore makes an empty store.
func NewStore() *Store { return &Store{records: map[itemsync.ID]itemsync.Record{}} }

// Update implements itemsync.Store.
func (s *Store) Update(ctx context.Context, do func(itemsync.Tx) error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx := &tx{token: s.token, records: maps.Clone(s.records)}
	if err := do(tx); err != nil {
		return err
	}
	s.token, s.records = tx.token, tx.records
	return nil
}

type tx struct {
	token   itemsync.Token
	records map[itemsync.ID]itemsync.Record
}

func (t *tx) Token(context.Context) (itemsync.Token, error) { return t.token, nil }

func (t *tx) SetToken(_ context.Context, token itemsync.Token) error {
	t.token = token
	return nil
}

func (t *tx) Stamps(context.Context) (map[itemsync.Ref]itemsync.ETag, error) {
	out := map[itemsync.Ref]itemsync.ETag{}
	for _, r := range t.records {
		if r.Base != nil {
			out[r.Ref] = r.Base.ETag
		}
	}
	return out, nil
}

// where are the records that pick holds for, by when their Edit is due
// and by ID.
func (t *tx) where(pick func(itemsync.Record) bool) []itemsync.Record {
	var out []itemsync.Record
	for _, r := range t.records {
		if pick(r) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b itemsync.Record) int {
		if a.Edit != nil && b.Edit != nil && !a.Edit.Due.Equal(b.Edit.Due) {
			return a.Edit.Due.Compare(b.Edit.Due)
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func (t *tx) ByRef(_ context.Context, refs []itemsync.Ref) ([]itemsync.Record, error) {
	return t.where(func(r itemsync.Record) bool { return r.Ref != "" && slices.Contains(refs, r.Ref) }), nil
}

func (t *tx) ByID(_ context.Context, ids []itemsync.ID) ([]itemsync.Record, error) {
	return t.where(func(r itemsync.Record) bool { return slices.Contains(ids, r.ID) }), nil
}

func (t *tx) Edits(context.Context) ([]itemsync.Record, error) {
	return t.where(func(r itemsync.Record) bool { return r.Edit != nil }), nil
}

// Write implements itemsync.Tx. It refuses the records no engine should
// write.
func (t *tx) Write(_ context.Context, records []itemsync.Record) error {
	for _, r := range records {
		if r.ID == "" || r.Name == "" || r.Base == nil && r.Edit == nil || (r.Base == nil) != (r.Ref == "") {
			return fmt.Errorf("a record that cannot be: %+v", r)
		}
		for _, other := range t.records {
			if r.Ref != "" && other.Ref == r.Ref && other.ID != r.ID {
				return fmt.Errorf("the items %s and %s are both at %s", r.ID, other.ID, r.Ref)
			}
		}
		t.records[r.ID] = r
	}
	return nil
}

func (t *tx) Drop(_ context.Context, ids []itemsync.ID) error {
	for _, id := range ids {
		delete(t.records, id)
	}
	return nil
}

// Records are the records in store, by ID.
func Records(ctx context.Context, store itemsync.Store) (map[itemsync.ID]itemsync.Record, error) {
	out := map[itemsync.ID]itemsync.Record{}
	err := store.Update(ctx, func(tx itemsync.Tx) error {
		edits, err := tx.Edits(ctx)
		if err != nil {
			return err
		}
		stamps, err := tx.Stamps(ctx)
		if err != nil {
			return err
		}
		held, err := tx.ByRef(ctx, slices.Collect(maps.Keys(stamps)))
		for _, r := range append(edits, held...) {
			out[r.ID] = r
		}
		return err
	})
	return out, err
}
