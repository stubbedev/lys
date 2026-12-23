package retained

import (
	"reflect"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func TestTheListReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	s := newServer(nil)
	newer := []Authorization{{ID: "1", ActionID: "org.example.act", Obtained: time.Unix(100, 0), Expires: time.Unix(400, 0)}}
	recorded, held := dbusxtest.ServeHolding(t, bus, conn, s.service(), Property, dbusx.Serve)
	recorded.RequireReadAnsweredFirst(t, held, Interface,
		func() error { s.Publish(newer); return nil },
		func() bool { return reflect.DeepEqual(s.authorizations.Wire(), toWire(newer)) },
		[]wire{}, toWire(newer))
}
