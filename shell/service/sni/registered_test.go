package sni

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func registeredIDs(items []Item) []string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	slices.Sort(ids)
	return ids
}

func TestRegisteredReadsTheItemsTheWatcherHolds(t *testing.T) {
	bus := dbustest.Start(t)
	a, b := startItem(t, bus, "alpha"), startItem(t, bus, "beta")
	startExternalWatcher(t, bus, a.conn.Names()[0], b.conn.Names()[0]+statusnotifier.ItemPath)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	items, err := Registered(ctx, bus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := registeredIDs(items); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("read %v", got)
	}
	for _, it := range items {
		if it.Title != it.ID+" title" || it.IconName != "first-icon" || len(it.IconPixmap) != 0 {
			t.Errorf("%s reads title %q, icon %q and %d pixmaps", it.ID, it.Title, it.IconName, len(it.IconPixmap))
		}
	}
}

func TestRegisteredNamesAnItemThatDoesNotAnswerAndKeepsTheRest(t *testing.T) {
	bus := dbustest.Start(t)
	a := startItem(t, bus, "alpha")
	startExternalWatcher(t, bus, a.conn.Names()[0], ":1.9999")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	items, err := Registered(ctx, bus.Conn(t))
	if err == nil || !strings.Contains(err.Error(), ":1.9999") {
		t.Fatalf("a gone item gives the error %v, want one naming it", err)
	}
	if got := registeredIDs(items); !slices.Equal(got, []string{"alpha"}) {
		t.Errorf("beside the gone item read %v, want alpha", got)
	}
}

func TestAnItemYetToAnswerHoldsUpNoOther(t *testing.T) {
	bus := dbustest.Start(t)
	a, b := startItem(t, bus, "alpha"), startItem(t, bus, "beta")
	startExternalWatcher(t, bus, a.conn.Names()[0], b.conn.Names()[0])
	first := freeze(t, a.conn, map[string]dbus.Variant{"Id": dbus.MakeVariant("alpha")})
	second := freeze(t, b.conn, map[string]dbus.Variant{"Id": dbus.MakeVariant("beta")})
	ctx, cancel := context.WithTimeout(context.Background(), 2*liveness)
	defer cancel()
	var items []Item
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		items, err = Registered(ctx, bus.Conn(t))
	}()
	waittest.For(t, first.asked, "read of the first item")
	waittest.For(t, second.asked, "read of the second item while the first has not answered")
	second.thaw()
	first.thaw()
	waittest.For(t, done, "read of both items")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "alpha" || items[1].ID != "beta" {
		t.Errorf("read %v, want alpha and beta in the order they registered", registeredIDs(items))
	}
}

func TestRegisteredWithoutAWatcherFails(t *testing.T) {
	bus := dbustest.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if items, err := Registered(ctx, bus.Conn(t)); err == nil || !strings.Contains(err.Error(), statusnotifier.WatcherName) {
		t.Fatalf("with no watcher read %v, error %v", items, err)
	}
}
