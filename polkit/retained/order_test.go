package retained

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func TestTheListReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	s := newServer(conn, nil)
	newer := []Authorization{{ID: "1", ActionID: "org.example.act", Obtained: time.Unix(100, 0), Expires: time.Unix(400, 0)}}
	newerWire, err := toWire(newer)
	if err != nil {
		t.Fatal(err)
	}
	recorded, held := dbusxtest.ServeHolding(t, bus, conn, s.service(), Property, dbusx.Serve)
	recorded.RequireReadAnsweredFirst(t, held, Interface,
		func() error { return s.Publish(newer) },
		func() bool { return len(s.snapshot()) == 1 },
		[]wire{}, newerWire)
}
