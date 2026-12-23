// Package nm reaches NetworkManager for the nouns on it.
package nm

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Service is NetworkManager, spoken to through what client makes of the
// connection.
func Service[S any](c *dial.Connections, client func(*dbus.Conn) S) op.Service[S] {
	return dial.System(c, dial.Identity{Name: "NetworkManager"}, client)
}

// Running fails unless NetworkManager runs, which it does not start.
func Running(ctx context.Context, conn *dbus.Conn) error {
	_, err := dbusx.NameOwner(ctx, conn, networkmanager.BusName)
	return err
}

// Follow is what read reads now and after each change NetworkManager
// announces, until ctx ends or a read fails.
func Follow[T any](ctx context.Context, conn *dbus.Conn, read func(context.Context) (T, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var none T
		if err := Running(ctx, conn); err != nil {
			yield(none, err)
			return
		}
		changes, stop, err := network.NewOn(conn).Subscribe(ctx)
		if err != nil {
			yield(none, err)
			return
		}
		defer func() { _ = stop() }()
		for {
			now, err := read(ctx)
			if ctx.Err() != nil || !yield(now, err) || err != nil {
				return
			}
			if _, more := <-changes; !more {
				return
			}
		}
	}
}
