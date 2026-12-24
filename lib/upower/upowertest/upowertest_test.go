package upowertest

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower"
)

func TestOnBatteryReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	f := newFake(conn)
	wire, held := dbusxtest.ExportHolding(t, bus, conn, upower.ServicePath, f.managerInterface(), string(upower.OnBattery), func(conn *dbus.Conn, iface dbusx.Interface) (func(), error) {
		return dbusx.Export(conn, upower.ServicePath, iface)
	})
	wire.RequireReadAnsweredFirst(t, held, upower.Interface,
		func() error { f.SetOnBattery(true); return nil },
		func() bool { return f.onBattery.Wire() },
		false, true)
}

func TestOnBatteryIsAnnouncedOnlyWhenItChanges(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	f := Serve(t, conn)
	wire := dbusxtest.DialWire(t, bus, conn.Names()[0], upower.ServicePath, string(upower.OnBattery))
	f.SetOnBattery(false)
	f.SetOnBattery(true)
	wire.Require(t, "signal true")
	f.SetOnBattery(true)
	var on bool
	if err := wire.Conn.Object(upower.ServiceName, upower.ServicePath).Call(dbusx.MethodGet, 0, upower.Interface, string(upower.OnBattery)).Store(&on); err != nil {
		t.Fatalf("read OnBattery: %v", err)
	}
	wire.Require(t, "signal true", "reply true")
	if n := f.Asked(); n != 1 {
		t.Errorf("one read of OnBattery was counted as %d", n)
	}
}
