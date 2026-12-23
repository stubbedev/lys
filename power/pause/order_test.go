package pause

import (
	"reflect"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func TestAPauseReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	older, newer := State{}, State{Resumed: true}
	s := newServer(older)
	wire, held := dbusxtest.ServeHolding(t, bus, conn, s.service(conn, nil), Property, dbusx.Serve)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { s.Publish(newer); return nil },
		func() bool { return reflect.DeepEqual(s.state.Wire(), toWire(newer)) },
		toWire(older), toWire(newer))
}
