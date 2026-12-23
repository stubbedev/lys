package autobrightness

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func serveHolding(t *testing.T, name string) (*Server, *dbusxtest.Wire, *dbusxtest.Held) {
	t.Helper()
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	s := newServer(Following, func(context.Context) error { return nil })
	wire, held := dbusxtest.ServeHolding(t, bus, conn, s.service(), name, dbusx.Serve)
	return s, wire, held
}

func TestAStateReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	s, wire, held := serveHolding(t, Property)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { return s.Publish(Paused) },
		func() bool { return s.state.Wire() == Paused.String() },
		Following.String(), Paused.String())
}

func TestARoomReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	s, wire, held := serveHolding(t, RoomProperty)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { return s.PublishRoom(RoomDim) },
		func() bool { return s.room.Wire() == RoomDim.String() },
		RoomUnknown.String(), RoomDim.String())
}
