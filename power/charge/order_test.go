package charge

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func TestAStateReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	older := State{Limit: Limit80, Reason: ReasonHolding, Dock: DockUnknown}
	newer := State{Limit: Limit100, Reason: ReasonUnlimited, Dock: DockUnknown}
	s := newServer(conn, older)
	wire, held := dbusxtest.ServeHolding(t, bus, conn, s.service(conn, nil), Property, dbusx.Serve)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { s.Publish(newer); return nil },
		func() bool { return s.snapshot() == toWire(newer) },
		toWire(older), toWire(newer))
}
