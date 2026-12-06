package sleep

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func TestTheReportsReadBeforeAChangeAreAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	newer := []Report{{}}
	s := newServer(conn, nil)
	wire, held := dbusxtest.ServeHolding(t, bus, conn, s.service(), Property, dbusx.Serve)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { s.Publish(newer); return nil },
		func() bool { return len(s.snapshot()) == 1 },
		toWires(nil), toWires(newer))
}
