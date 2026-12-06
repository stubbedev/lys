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
	serveState := func(conn *dbus.Conn, s dbusx.Service) (func(), error) { return serve(conn, state, s) }
	wire, held := dbusxtest.ServeHolding(t, bus, conn, service(state, Hooks{}), "Started", serveState)
	wire.RequireReadAnsweredFirst(t, held, ServiceName,
		func() error { state.SetStarted(); return nil },
		state.isStarted,
		false, true)
}
