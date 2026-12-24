package vpn

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/nm"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/network"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/vpnipc"
)

// manager is what the operations need of the VPNs.
type manager interface {
	nm.Manager
	// Follow is the VPNs by name, now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[[]nm.Connection, error]
}

func onNetworkManager(c *dial.Connections) op.Service[manager] {
	return nm.Service(c, func(conn *dbus.Conn) manager {
		return service{nm.Saved{Conn: conn, Select: (*network.Settings).VPNs}}
	})
}

// service is the VPNs of NetworkManager.
type service struct{ nm.Saved }

func (s service) Follow(ctx context.Context) iter.Seq2[[]nm.Connection, error] {
	return nm.Follow(ctx, s.Conn, (*network.System).SubscribeActive, func(ctx context.Context) ([]nm.Connection, error) {
		return nm.Sorted(ctx, s)
	})
}

// signIns is the sign-ins that wait for the browser.
type signIns interface {
	// CompleteSignIn is dbusx.ErrNotFound when none waits.
	CompleteSignIn(ctx context.Context, uri string) error
}

func onVpn1(c *dial.Connections) op.Service[signIns] {
	return dial.Session(c, dial.Identity{Name: locale.Key("vpn-service"), Provider: identity.Name},
		func(conn *dbus.Conn) signIns { return vpnipc.NewClient(conn) })
}
