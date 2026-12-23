package sni

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

// Driver is what the served tray does with an item (*Actions).
type Driver interface {
	Activate(ctx context.Context, it Item, x, y int32) error
	MenuOpening(ctx context.Context, it Item) error
	MenuLayout(ctx context.Context, it Item) (MenuItem, error)
	MenuClicked(ctx context.Context, it Item, id int32) error
}

// ServeDaemon serves the items of store, driven through driver, on conn
// until release.
func ServeDaemon(conn *dbus.Conn, store *Store, driver Driver) (release func(), err error) {
	return trayipc.Export(conn, served{store: store, driver: driver})
}

// served is the tray as other processes are shown it.
type served struct {
	store  *Store
	driver Driver
}

// identified are items with the id each is served under: its own, but for
// an item without one and for one that shares it with an item before it,
// which goes by where it is on the bus.
func identified(items []Item) iter.Seq2[string, Item] {
	return func(yield func(string, Item) bool) {
		taken := make(map[string]bool, len(items))
		for _, it := range items {
			id := it.ID
			if id == "" || taken[id] {
				id = it.Key()
			}
			taken[id] = true
			if !yield(id, it) {
				return
			}
		}
	}
}

var servedStatuses = map[Status]trayipc.Status{
	StatusPassive: trayipc.Passive, StatusActive: trayipc.Active, StatusNeedsAttention: trayipc.Attention,
}

// Items implements trayipc.Tray.
func (s served) Items() []trayipc.Item {
	items := s.store.Items()
	rows := make([]trayipc.Item, 0, len(items))
	for id, it := range identified(items) {
		rows = append(rows, trayipc.Item{
			ID: id, Title: it.Title, Icon: cmp.Or(it.IconName, it.Tooltip.IconName),
			Status: servedStatuses[ParseStatus(string(it.Status))], Menu: it.MenuPath != "",
		})
	}
	return rows
}

// Changes implements trayipc.Tray.
func (s served) Changes() (<-chan struct{}, func()) { return s.store.Subscribe() }

func (s served) item(name string) (Item, error) {
	for id, it := range identified(s.store.Items()) {
		if id == name {
			return it, nil
		}
	}
	return Item{}, fmt.Errorf("tray item %q: %w", name, dbusx.ErrNotFound)
}

// answered is the failure of a call to the item's app: ErrNotFound for an
// app that is gone, ErrUnavailable for one that does not offer what was
// called.
func answered(id string, err error) error {
	reply, _ := errors.AsType[dbus.Error](err)
	switch {
	case err == nil:
		return nil
	case dbusx.Gone(err):
		return fmt.Errorf("tray item %q: %w: %w", id, dbusx.ErrNotFound, err)
	case slices.Contains([]string{dbusx.NameUnknownMethod, dbusx.NameUnknownInterface, dbusx.NameUnknownObject}, reply.Name):
		return fmt.Errorf("tray item %q does not offer it: %w", id, dbusx.ErrUnavailable)
	}
	return fmt.Errorf("tray item %q: %w", id, err)
}

// Activate implements trayipc.Tray.
func (s served) Activate(ctx context.Context, id string) error {
	it, err := s.item(id)
	if err != nil {
		return err
	}
	return answered(id, s.driver.Activate(ctx, it, 0, 0))
}

// menu is the item and the entries its menu shows, read as it is when it
// opens.
func (s served) menu(ctx context.Context, id string) (Item, []trayipc.Entry, error) {
	it, err := s.item(id)
	if err != nil {
		return Item{}, nil, err
	}
	if it.MenuPath == "" {
		return Item{}, nil, fmt.Errorf("tray item %q has no menu: %w", id, dbusx.ErrUnavailable)
	}
	if err := s.driver.MenuOpening(ctx, it); err != nil {
		return Item{}, nil, answered(id, err)
	}
	root, err := s.driver.MenuLayout(ctx, it)
	if err != nil {
		return Item{}, nil, answered(id, err)
	}
	return it, root.Shown(), nil
}

// Menu implements trayipc.Tray.
func (s served) Menu(ctx context.Context, id string) ([]trayipc.Entry, error) {
	_, entries, err := s.menu(ctx, id)
	return entries, err
}

// Invoke implements trayipc.Tray.
func (s served) Invoke(ctx context.Context, id string, entry int32) error {
	it, entries, err := s.menu(ctx, id)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(entries, func(e trayipc.Entry) bool { return e.ID == entry })
	switch {
	case i < 0:
		return fmt.Errorf("entry %d in the menu of tray item %q: %w", entry, id, dbusx.ErrNotFound)
	case !entries[i].Enabled || entries[i].Separator:
		return fmt.Errorf("entry %d in the menu of tray item %q cannot be chosen: %w", entry, id, dbusx.ErrUnavailable)
	}
	return answered(id, s.driver.MenuClicked(ctx, it, entry))
}
