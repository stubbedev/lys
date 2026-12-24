package portal

import (
	"context"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/lib/portaldialogs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/filechooseripc"
	"github.com/stubbedev/lys/shell/service/printipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// store is what the operations need of the permission store.
type store interface {
	List(context.Context) ([]permissions.App, error)
	// Revoke takes back the entry of table that app was granted, or all of
	// them for "", and returns how many those were.
	Revoke(ctx context.Context, app string, table permissions.Table, entry string) (int, error)
}

func onPermissionStore(c *dial.Connections) op.Service[store] {
	return dial.Session(c, dial.Identity{Name: locale.Key("portal-service-permissions"), Provider: "xdg-desktop-portal"},
		func(conn *dbus.Conn) store {
			return permissions.Store{Conn: conn, ShortcutsPath: permissions.ShortcutsPath()}
		})
}

// dialogs is the shell's services behind the portal's dialogs.
type dialogs struct {
	files   *filechooseripc.Client
	printer *printipc.Client
	sources *sharepickeripc.Client
	prompts *portaldialogs.Client
	screen  *screenshotipc.Client
}

func onDialogs(c *dial.Connections) op.Service[dialogs] {
	return dial.Session(c, dial.Identity{Name: locale.Key("portal-service-dialogs"), Provider: identity.Name},
		func(conn *dbus.Conn) dialogs {
			return dialogs{
				files:   filechooseripc.NewClient(conn),
				printer: printipc.NewClient(conn),
				sources: sharepickeripc.NewClient(conn),
				prompts: portaldialogs.NewClient(conn),
				screen:  screenshotipc.NewClient(conn),
			}
		})
}
