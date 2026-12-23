package profile

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func TestAProfileReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	s := newServer(Balanced)
	wire, held := dbusxtest.ServeHolding(t, bus, conn, s.service(conn, nil), Property, dbusx.Serve)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { s.Publish(PowerSaver); return nil },
		func() bool { return s.active.Wire() == string(PowerSaver) },
		string(Balanced), string(PowerSaver))
}
