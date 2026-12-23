package sni

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

func servedTray(t *testing.T, bus *dbustest.Bus, store *Store) *trayipc.Client {
	t.Helper()
	conn := bus.Conn(t)
	shellbustest.Serve(t, conn, func(conn *dbus.Conn) (func(), error) { return ServeDaemon(conn, store, &Actions{conn: conn}) })
	return trayipc.NewClient(bus.Conn(t))
}

func (it *fakeItem) put(store *Store, id string) {
	store.Put(&Item{Bus: it.conn.Names()[0], Path: statusnotifier.ItemPath, ID: id, MenuPath: "/MenuBar", Status: StatusNeedsAttention})
}

func TestTheTrayIsServed(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	client := servedTray(t, bus, store)
	if items, err := client.Items(t.Context()); err != nil || len(items) != 0 {
		t.Errorf("an empty tray lists %+v, %v", items, err)
	}
	store.Put(&Item{Bus: ":1.90", Path: "/a", ID: "chat", Title: "Chat", Tooltip: Tooltip{IconName: "chat-icon"}, Status: "Odd"})
	store.Put(&Item{Bus: ":1.91", Path: "/b", ID: "chat", IconName: "own-icon", MenuPath: "/menu", Status: StatusNeedsAttention})
	store.Put(&Item{Bus: ":1.92", Path: "/c", Status: StatusActive})
	want := []trayipc.Item{
		{ID: "chat", Title: "Chat", Icon: "chat-icon", Status: trayipc.Passive},
		{ID: ":1.91/b", Icon: "own-icon", Status: trayipc.Attention, Menu: true},
		{ID: ":1.92/c", Status: trayipc.Active},
	}
	followed := make(chan []trayipc.Item, 8)
	watch, err := client.Follow(t.Context(), func(items []trayipc.Item) { followed <- items }, func(err error) { t.Errorf("follow: %v", err) })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watch.Stop() }()
	for got := []trayipc.Item(nil); !slices.Equal(got, want); {
		got = waittest.For(t, followed, "the three items")
	}
	store.Remove(":1.90", "/a")
	for got := []trayipc.Item(nil); len(got) != 2 || got[0].ID != "chat"; {
		got = waittest.For(t, followed, "the item left with the name of its own")
	}
}

func TestAnItemsMenuIsServedAndChosenFrom(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	client := servedTray(t, bus, store)
	item := startItem(t, bus, "app")
	item.put(store, "app")
	entries, err := client.Menu(t.Context(), "app")
	if err != nil || len(entries) == 0 {
		t.Fatalf("menu %+v, %v", entries, err)
	}
	if err := client.Invoke(t.Context(), "app", entries[0].ID); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		item.menu.mu.Lock()
		defer item.menu.mu.Unlock()
		return slices.Equal(item.menu.clicked, []int32{entries[0].ID})
	}, "the app to hear of the choice")
}

func TestWhatAnItemCannotDoIsToldApart(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	client := servedTray(t, bus, store)
	startItem(t, bus, "app").put(store, "app")
	store.Put(&Item{Bus: ":1.9999", Path: "/gone", ID: "gone", MenuPath: "/menu"})
	store.Put(&Item{Bus: bus.Conn(t).Names()[0], Path: "/bare", ID: "bare"})
	menu := func(id string) error {
		_, err := client.Menu(t.Context(), id)
		return err
	}
	for what, tc := range map[string]struct{ got, want error }{
		"activating no item":            {client.Activate(t.Context(), "nobody"), dbusx.ErrNotFound},
		"activating a gone app":         {client.Activate(t.Context(), "gone"), dbusx.ErrNotFound},
		"activating a menu only":        {client.Activate(t.Context(), "app"), dbusx.ErrUnavailable},
		"the menu of no item":           {menu("nobody"), dbusx.ErrNotFound},
		"the menu of a gone app":        {menu("gone"), dbusx.ErrNotFound},
		"the menu of an item without":   {menu("bare"), dbusx.ErrUnavailable},
		"an entry of no item":           {client.Invoke(t.Context(), "nobody", 1), dbusx.ErrNotFound},
		"an entry the menu has not got": {client.Invoke(t.Context(), "app", 4096), dbusx.ErrNotFound},
		"a disabled entry":              {client.Invoke(t.Context(), "app", 4), dbusx.ErrUnavailable},
		"a separator":                   {client.Invoke(t.Context(), "app", 2), dbusx.ErrUnavailable},
		"a hidden entry":                {client.Invoke(t.Context(), "app", 5), dbusx.ErrNotFound},
	} {
		if !errors.Is(tc.got, tc.want) {
			t.Errorf("%s: %v, want %v", what, tc.got, tc.want)
		}
	}
}

func TestShownLeavesOutTheHiddenAndDisablesUnderTheDisabled(t *testing.T) {
	leaf := func(id int32) MenuItem { return MenuItem{ID: id, Label: "_Leaf", Enabled: true, Visible: true} }
	root := MenuItem{Children: []MenuItem{
		leaf(1),
		{ID: 2, Label: "Off", Visible: true, Children: []MenuItem{leaf(3)}},
		{ID: 4, Label: "Hidden", Enabled: true, Children: []MenuItem{leaf(5)}},
		{ID: 6, Enabled: true, Visible: true, Separator: true},
	}}
	want := []trayipc.Entry{
		{ID: 1, Label: "Leaf", Enabled: true},
		{ID: 2, Label: "Off"},
		{ID: 3, Parent: 2, Label: "Leaf"},
		{ID: 6, Enabled: true, Separator: true},
	}
	if got := root.Shown(); !slices.Equal(got, want) {
		t.Errorf("shows %+v, want %+v", got, want)
	}
}
