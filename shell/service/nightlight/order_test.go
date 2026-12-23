package nightlight

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestAnEnabledReadBeforeASwitchIsAnsweredBeforeTheSwitchIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	d := NewDaemon(func(bool) {}, func(int) {})
	wire, held := dbusxtest.ExportHolding(t, bus, conn, Address.Path, d.served(), string(Enabled), func(conn *dbus.Conn, iface dbusx.Interface) (func(), error) {
		return dbusx.Export(conn, Address.Path, iface)
	})
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { d.Show(true); return nil },
		func() bool { return d.enabled.Wire() == true },
		false, true)
}
