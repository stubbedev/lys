package davsync_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davsync"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
)

func TestAHomeMakesNamesAndRemovesCollections(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{})
	s.Add(dav.AddressBooks, "people")
	looked := 0
	h := davsync.NewHome(dav.AddressBooks, func(ctx context.Context) (*dav.Account, error) {
		looked++
		return dav.Discovery{HTTP: s.Client(), Limits: dav.DefaultLimits}.Find(ctx, dav.AddressBooks, s.URL("/").String())
	}, itemsynctest.Counter("id"))
	names := func(when string, want ...string) {
		t.Helper()
		cols, err := h.Collections(t.Context())
		if err != nil || len(cols) != len(want) {
			t.Fatalf("%s: %+v, %v; want %q", when, cols, err, want)
		}
		for i, c := range cols {
			if c.Name != want[i] {
				t.Errorf("%s: %q, want %q", when, c.Name, want[i])
			}
		}
	}
	names("at first", "people")
	club := "Club"
	at, err := h.Make(t.Context(), func(c *dav.Client, u *url.URL) error { return c.MakeAddressBook(t.Context(), u, dav.Look{Name: &club}) })
	if err != nil {
		t.Fatal(err)
	}
	names("made", "Club", "people")
	if _, err := h.Remote(at).Create(t.Context(), "a", itemsync.Content{Data: "BEGIN:VCARD\nEND:VCARD\n"}); err != nil {
		t.Errorf("a card in it: %v", err)
	}
	other := "Choir"
	if err := h.Restyle(t.Context(), at, dav.Look{Name: &other}); err != nil {
		t.Fatal(err)
	}
	names("renamed", "Choir", "people")
	for range 2 {
		if err := h.Remove(t.Context(), at); err != nil {
			t.Fatal(err)
		}
	}
	names("removed", "people")
	if _, err := h.Remote(at).Changes(t.Context(), ""); !errors.Is(err, davsync.ErrNoCollection) {
		t.Errorf("one that is gone: %v", err)
	}
	if looked != 1 {
		t.Errorf("the account was looked for %d times", looked)
	}
}
