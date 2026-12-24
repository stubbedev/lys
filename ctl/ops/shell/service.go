package shell

import (
	"context"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/identity"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

// shell is what the operations need of the shell.
type shell interface {
	// Running reports whether the session has a shell, one that is still
	// starting too.
	Running(context.Context) (bool, error)
	// Started reports whether the shell has finished starting;
	// dbusx.ErrNotRunning while it does not answer yet.
	Started(context.Context) (bool, error)
	Start(context.Context) error
	Stop(context.Context) error
	Restart(context.Context) error
	Inspect(context.Context) error
}

func onShell1(c *dial.Connections) op.Service[shell] {
	return dial.Session(c, dial.Identity{Name: locale.Key("ctl-service-shell"), Provider: identity.Name},
		func(conn *dbus.Conn) shell { return shellipc.NewClient(conn) })
}
