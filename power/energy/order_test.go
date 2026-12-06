package energy

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func TestAReportReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	older, newer := Report{Source: SourceNone}, Report{Source: SourceBattery, Watts: 7}
	s := newServer(conn)
	wire, held := dbusxtest.ServeHolding(t, bus, conn, s.service(func() {}), Property, dbusx.Serve)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { return s.Publish(newer) },
		func() bool { return s.snapshot().Source == SourceBattery.String() },
		toWire(older), toWire(newer))
}
