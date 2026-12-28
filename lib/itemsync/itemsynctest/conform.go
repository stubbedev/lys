package itemsynctest

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/itemsync"
)

// ConformStore checks that a store does what itemsync.Store says. open
// opens it, again too, on what was stored before.
func ConformStore(t *testing.T, open func() itemsync.Store) {
	t.Helper()
	ctx := t.Context()
	now := time.Unix(1700000000, 123).UTC()
	text := itemsync.Content{Type: contentType, Data: "a\x00\xff\r\n"}
	base := &itemsync.Revision{ETag: `"1"`, Content: text}
	clean := itemsync.Record{ID: "clean", Name: "n1", Ref: "/r1", Base: base}
	made := itemsync.Record{ID: "made", Name: "n2", Edit: &itemsync.Edit{Content: &itemsync.Content{Type: contentType}, Due: now}}
	sent := itemsync.Record{ID: "sent", Name: "n3", Ref: "/r3", Base: base, Edit: &itemsync.Edit{
		Content: &text, Sent: &itemsync.Sent{Content: &text}, State: itemsync.Refused, Due: now.Add(-time.Hour), Attempts: 3, Failure: "no",
	}}
	deleted := itemsync.Record{ID: "deleted", Name: "n4", Ref: "/r4", Base: base, Edit: &itemsync.Edit{Sent: &itemsync.Sent{}, Due: now}}

	update := func(do func(itemsync.Tx) error) {
		t.Helper()
		if err := open().Update(ctx, do); err != nil {
			t.Fatal(err)
		}
	}
	holds := func(name string, read func(itemsync.Tx) ([]itemsync.Record, error), ordered bool, want ...itemsync.Record) {
		t.Helper()
		update(func(tx itemsync.Tx) error {
			got, err := read(tx)
			if !ordered {
				slices.SortFunc(got, func(a, b itemsync.Record) int { return slices.Compare([]itemsync.ID{a.ID}, []itemsync.ID{b.ID}) })
			}
			if len(got)+len(want) > 0 && !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %+v, want %+v", name, got, want)
			}
			return err
		})
	}
	edits := func(tx itemsync.Tx) ([]itemsync.Record, error) { return tx.Edits(ctx) }
	all := func(tx itemsync.Tx) ([]itemsync.Record, error) {
		return tx.ByID(ctx, []itemsync.ID{"clean", "made", "sent", "deleted", "none"})
	}

	update(func(tx itemsync.Tx) error {
		if token, err := tx.Token(ctx); token != "" || err != nil {
			t.Errorf("a new store has the token %q, %v", token, err)
		}
		return errors.Join(tx.SetToken(ctx, "t1"), tx.Write(ctx, []itemsync.Record{clean, made, sent, deleted}))
	})
	holds("by ID", all, false, clean, deleted, made, sent)
	holds("by Ref", func(tx itemsync.Tx) ([]itemsync.Record, error) {
		return tx.ByRef(ctx, []itemsync.Ref{"/r1", "/r4", "/none", ""})
	}, false, clean, deleted)
	holds("edits", edits, true, sent, deleted, made)
	update(func(tx itemsync.Tx) error {
		stamps, err := tx.Stamps(ctx)
		if want := map[itemsync.Ref]itemsync.ETag{"/r1": `"1"`, "/r3": `"1"`, "/r4": `"1"`}; !reflect.DeepEqual(stamps, want) {
			t.Errorf("the versions %v, want %v", stamps, want)
		}
		token, tokenErr := tx.Token(ctx)
		if token != "t1" {
			t.Errorf("the token %q", token)
		}
		return errors.Join(err, tokenErr)
	})

	broken := errors.New("broken")
	if err := open().Update(ctx, func(tx itemsync.Tx) error {
		return errors.Join(tx.SetToken(ctx, "t2"), tx.Drop(ctx, []itemsync.ID{"clean"}), broken)
	}); !errors.Is(err, broken) {
		t.Errorf("a transaction that fails: %v", err)
	}
	holds("after a transaction that failed", all, false, clean, deleted, made, sent)

	landed := itemsync.Record{ID: "made", Name: "n5", Ref: "/r5", Base: base}
	revived := itemsync.Record{ID: "deleted", Name: "n6", Edit: &itemsync.Edit{Content: &text, Due: now}}
	update(func(tx itemsync.Tx) error {
		return errors.Join(tx.Drop(ctx, []itemsync.ID{"clean", "none"}), tx.Write(ctx, []itemsync.Record{landed, revived}))
	})
	holds("after changes", all, false, revived, landed, sent)
	holds("edits after changes", edits, true, sent, revived)

	taken := itemsync.Record{ID: "twin", Name: "n7", Ref: "/r5", Base: base}
	if err := open().Update(ctx, func(tx itemsync.Tx) error { return tx.Write(ctx, []itemsync.Record{taken}) }); err == nil {
		t.Error("two items were stored at one Ref")
	}
	ended, cancel := context.WithCancel(ctx)
	cancel()
	if err := open().Update(ended, func(tx itemsync.Tx) error { return tx.SetToken(ended, "t3") }); err == nil {
		t.Error("a transaction ran after its context ended")
	}
}
