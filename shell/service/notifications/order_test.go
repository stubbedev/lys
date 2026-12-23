package notifications

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestADndReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	svc := newTestService(t)
	serve := func(conn *dbus.Conn, iface dbusx.Interface) (func(), error) { return serveLysShell(conn, svc, iface) }
	wire, held := dbusxtest.ExportHolding(t, bus, conn, LysShellAddress.Path, lysShellInterface(svc), string(Dnd), serve)
	wire.RequireReadAnsweredFirst(t, held, LysShellInterface,
		func() error { svc.SetDND(true); return nil },
		func() bool { return svc.Focus().On },
		false, true)
}
