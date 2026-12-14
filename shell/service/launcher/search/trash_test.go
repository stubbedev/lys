package search

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
)

// fakeTrash is a trash of count files, counting what was asked.
type fakeTrash struct {
	mu      sync.Mutex
	count   int
	err     error
	counts  int
	emptied int
}

func (f *fakeTrash) Count(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counts++
	return f.count, f.err
}

func (f *fakeTrash) Empty(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.emptied++
	f.count = 0
	return nil
}

func TestEmptyTrashAsksFirstAndEmptiesIt(t *testing.T) {
	f := &fakeTrash{count: 3}
	p := NewTrash(f)
	s := &sink{}
	e := start(t, s, nil, p)
	e.SetQuery("trash", 1)
	title := i18n.T("launcher-trash-empty")
	untilHas(t, s, title)
	row := *rowTitled(t, s.last(), title).Entry
	if row.Subtitle != i18n.T("launcher-trash-items", i18n.Int("count", 3)) {
		t.Errorf("subtitle %q, want the count", row.Subtitle)
	}
	push, ok := p.Actions(row)[0].Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Empty Trash does not ask first")
	}
	if f.emptied != 0 {
		t.Fatal("emptied before the second Enter")
	}
	confirm := push.Level.Providers[0].Actions(push.Level.Providers[0].(*fixedProvider).entries[0])[0]
	if o := confirm.Run(context.Background()); o != (Close{}) || f.emptied != 1 {
		t.Fatalf("confirm: %#v, emptied %d times", o, f.emptied)
	}
	if o, ok := confirm.Run(context.Background()).(Stay); !ok || o.Message != i18n.T("launcher-trash-already-empty") || f.emptied != 1 {
		t.Errorf("emptying an empty trash = %#v, emptied %d times, want it said and nothing done", o, f.emptied)
	}
}

func TestAnEmptyOrUnreadableTrashOffersNothing(t *testing.T) {
	for _, f := range []*fakeTrash{{}, {count: 2, err: errors.New("permission denied")}} {
		s := &sink{}
		e := start(t, s, nil, NewTrash(f))
		e.SetQuery("trash", 1)
		until(t, s)
	}
}
