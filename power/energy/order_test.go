package energy

import (
	"reflect"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func TestAReportReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	older, newer := Report{Source: SourceNone}, Report{Source: SourceBattery, Watts: 7}
	s := newServer()
	wire, held := dbusxtest.ServeHolding(t, bus, conn, s.service(func() {}), Property, dbusx.Serve)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { return s.Publish(newer) },
		func() bool { return reflect.DeepEqual(s.report.Wire(), toWire(newer)) },
		toWire(older), toWire(newer))
}
