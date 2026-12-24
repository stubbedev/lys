package launcher

import (
	"context"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/identity"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/shell/service/launcheripc"
)

// launcher is what the operations need of the shell's launcher.
type launcher interface {
	Search(ctx context.Context, query string, limit uint32) ([]launcherbus.Row, error)
	// RunRow returns once the row is done, which may ask the person first.
	RunRow(ctx context.Context, id rowid.ID) error
	// History is what was launched in the mode, the last first.
	History(ctx context.Context, mode string) ([]string, error)
	ClearHistory(context.Context) error
}

func onLauncher1(c *dial.Connections) op.Service[launcher] {
	return dial.Session(c, dial.Identity{Name: locale.Key("launcher-service"), Provider: identity.Name},
		func(conn *dbus.Conn) launcher { return service{launcherbus.NewClient(conn)} })
}

// service is the launcher over Launcher1, and over its socket for a row,
// which then can open the launcher's window.
type service struct{ *launcherbus.Client }

func (service) RunRow(ctx context.Context, id rowid.ID) error {
	return launcheripc.RunRow(ctx, string(id))
}
