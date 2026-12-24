package tray

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/identity"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

// tray is what the operations need of the tray.
type tray interface {
	Items(context.Context) ([]trayipc.Item, error)
	Activate(ctx context.Context, id string) error
	// Menu is the entries of the item's menu, each before those of its
	// submenu.
	Menu(ctx context.Context, id string) ([]trayipc.Entry, error)
	Invoke(ctx context.Context, id string, entry int32) error
	// Follow is the items now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[[]trayipc.Item, error]
}

func onTray1(c *dial.Connections) op.Service[tray] {
	return dial.Session(c, dial.Identity{Name: locale.Key("tray-service"), Provider: identity.Name},
		func(conn *dbus.Conn) tray { return service{trayipc.NewClient(conn)} })
}

// service is the tray over Tray1.
type service struct{ *trayipc.Client }

func (s service) Follow(ctx context.Context) iter.Seq2[[]trayipc.Item, error] {
	return latest.Of(ctx, s.Client.Follow)
}
