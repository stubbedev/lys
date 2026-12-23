package shellipc

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestAStartedReadBeforeTheStartIsAnsweredBeforeTheStartIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	state := NewState(nil)
	serveState := func(conn *dbus.Conn, iface dbusx.Interface) (func(), error) { return serve(conn, state, iface) }
	wire, held := dbusxtest.ExportHolding(t, bus, conn, Address.Path, served(state, Hooks{}), "Started", serveState)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { state.SetStarted(); return nil },
		state.isStarted,
		false, true)
}
