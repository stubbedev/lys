package bar

import (
	"log"

	"github.com/stubbedev/lys/desktop/service/mpris"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/calendar"
	"github.com/stubbedev/lys/shell/service/sni"
)

// serveCLIDaemons exports the interfaces the `lys-shell` CLI and `lysctl`
// drive on the shell's session connection. Each is optional: one whose service did not
// start is left out, and its CLI reports it as not available.
func serveCLIDaemons(conn *dbus.Conn, ctx ModuleContext, media *mpris.Service, tray *sni.Host) (stop func()) {
	if conn == nil {
		log.Print("cli daemons: no session bus")
		return func() {}
	}
	var down teardown
	if ctx.Calendar != nil {
		down.export(conn, "calendar", func(conn *dbus.Conn) (func(), error) { return calendar.ServeDaemon(conn, ctx.Calendar) })
	}
	// The bar's media service is the one the daemon serves, so `lys-shell
	// media` and the module agree on the active player.
	if media != nil {
		down.export(conn, "media", func(conn *dbus.Conn) (func(), error) { return mpris.ServeDaemon(conn, media) })
	}
	if tray != nil {
		down.export(conn, "systray", func(conn *dbus.Conn) (func(), error) {
			return sni.ServeDaemon(conn, ctx.SNI, tray.Actions(), tray.IsWatcher())
		})
	}
	return down.run
}
