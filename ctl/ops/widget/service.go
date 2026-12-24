package widget

import (
	"context"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/identity"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

// widgets is what the operations need of the shell.
type widgets interface {
	// Widgets is the IDs of the custom widgets.
	Widgets(context.Context) ([]string, error)
	Presets(context.Context) ([]widgetipc.Preset, error)
	Update(ctx context.Context, id, text string) error
	ShowToast(context.Context, widgetipc.Toast) error
}

func onWidget1(c *dial.Connections) op.Service[widgets] {
	return dial.Session(c, dial.Identity{Name: locale.Key("ctl-service-shell"), Provider: identity.Name},
		func(conn *dbus.Conn) widgets { return widgetipc.NewClient(conn) })
}
