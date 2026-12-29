package remote_test

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/itemsync/remote"
	"github.com/stubbedev/lys/lib/mediatype"
)

func content(data string) itemsync.Content { return itemsync.Content{Type: mediatype.Text, Data: data} }

func TestALocalCollectionKeepsWhatItIsGiven(t *testing.T) {
	e, store := itemsynctest.NewEngine(t, remote.Local{})
	id, err := e.Create(t.Context(), content("a"))
	if err != nil {
		t.Fatal(err)
	}
	itemsynctest.Sync(t, e)
	if _, err := e.Edit(t.Context(), id, content("a"), content("b")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		itemsynctest.Sync(t, e)
		if got, waiting := itemsynctest.Shown(t, store); !slices.Equal(got, []string{"b"}) || waiting != 0 {
			t.Errorf("it keeps %v, and %d wait", got, waiting)
		}
	}
	if err := e.Delete(t.Context(), id, content("b")); err != nil {
		t.Fatal(err)
	}
	itemsynctest.Sync(t, e)
	if got, waiting := itemsynctest.Shown(t, store); len(got) != 0 || waiting != 0 {
		t.Errorf("once deleted it keeps %v, and %d wait", got, waiting)
	}
}
