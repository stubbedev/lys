// Package trayipc is dev.stubbe.lys.Tray1: the items in the shell's tray
// and their menus, for another process (`lysctl tray`, lys-mcp).
package trayipc

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the tray's interface.
const Interface = "dev.stubbe.lys.Tray1"

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.TrayPath, Interface: Interface}

// Status is how prominent an item asks to be.
type Status string

// The statuses.
const (
	Passive   Status = "passive"
	Active    Status = "active"
	Attention Status = "attention"
)

// Item is one item in the tray.
type Item struct {
	// ID names the item among those now in the tray.
	ID     string `json:"id"`
	Title  string `json:"title"`
	Icon   string `json:"icon,omitempty"`
	Status Status `json:"status"`
	Menu   bool   `json:"menu"`
}

// Entry is one entry of an item's menu.
type Entry struct {
	ID int32 `json:"id"`
	// Parent is the entry whose submenu holds this one, Root for one of the
	// menu itself. It is listed before the entries under it.
	Parent int32  `json:"parent"`
	Label  string `json:"label"`
	// Enabled is whether the entry can be chosen, which none under a
	// disabled one can.
	Enabled   bool `json:"enabled"`
	Separator bool `json:"separator,omitempty"`
}

// Root is the menu itself, which is not listed.
const Root int32 = 0

var items = dbusx.Plain[[]Item]("Items")

// answerTimeout is how long an app has to answer for its item: the D-Bus
// default.
const answerTimeout = 25 * time.Second

// Tray is the tray that is served. Its errors are ErrNotFound for an item
// or an entry that is gone, and ErrUnavailable for what an item does not
// offer.
type Tray interface {
	Items() []Item
	// Changes ticks after every change of the items; stop ends the feed.
	Changes() (ticks <-chan struct{}, stop func())
	Activate(ctx context.Context, id string) error
	Menu(ctx context.Context, id string) ([]Entry, error)
	Invoke(ctx context.Context, id string, entry int32) error
}

// Export serves tray on conn until the returned func runs.
func Export(conn *dbus.Conn, tray Tray) (func(), error) {
	published := dbusx.NewPublished(items, nil)
	ticks, stop := tray.Changes()
	wait := published.Track(ticks, tray.Items)
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name: Address.Interface, Methods: methods{tray}, Published: []dbusx.PublishedProperty{published},
	})
	if err != nil {
		stop()
		wait()
		return nil, err
	}
	return func() {
		stop()
		wait()
		unexport()
	}, nil
}

type methods struct{ tray Tray }

func answering() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), answerTimeout)
}

// Activate does what a click on the item does.
func (m methods) Activate(id string) *dbus.Error {
	ctx, cancel := answering()
	defer cancel()
	return dbusx.Refuse(m.tray.Activate(ctx, id))
}

// Menu is the entries that the item's menu shows.
func (m methods) Menu(id string) ([]Entry, *dbus.Error) {
	ctx, cancel := answering()
	defer cancel()
	entries, err := m.tray.Menu(ctx, id)
	return entries, dbusx.Refuse(err)
}

// Invoke chooses an entry of the item's menu.
func (m methods) Invoke(id string, entry int32) *dbus.Error {
	ctx, cancel := answering()
	defer cancel()
	return dbusx.Refuse(m.tray.Invoke(ctx, id, entry))
}

// Client asks the running shell.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

// Items is the items in the tray, in its order.
func (c *Client) Items(ctx context.Context) ([]Item, error) {
	list, err := dbusx.Read(ctx, c.remote, items)
	if err != nil {
		return nil, fmt.Errorf("list the tray items: %w", err)
	}
	return list, nil
}

// Follow has handle take the items now and after each change, and failed
// each reason that there are none to tell.
func (c *Client) Follow(ctx context.Context, handle func([]Item), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, items, handle, failed)
}

// Activate does what a click on the item does.
func (c *Client) Activate(ctx context.Context, id string) error {
	if err := c.remote.Call(ctx, "Activate", nil, id); err != nil {
		return fmt.Errorf("activate the tray item: %w", err)
	}
	return nil
}

// Menu is the entries that the item's menu shows, each before those of its
// submenu.
func (c *Client) Menu(ctx context.Context, id string) ([]Entry, error) {
	entries, err := dbusx.Ask[[]Entry](ctx, c.remote, "Menu", id)
	if err != nil {
		return nil, fmt.Errorf("read the menu of the tray item: %w", err)
	}
	return entries, nil
}

// Invoke chooses an entry of the item's menu.
func (c *Client) Invoke(ctx context.Context, id string, entry int32) error {
	if err := c.remote.Call(ctx, "Invoke", nil, id, entry); err != nil {
		return fmt.Errorf("choose from the menu of the tray item: %w", err)
	}
	return nil
}
