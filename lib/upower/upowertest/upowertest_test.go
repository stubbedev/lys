package upowertest

import (
	"reflect"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower"
	"github.com/stubbedev/lys/lib/waittest"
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

func TestADevicePropertyReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	const percentage = "Percentage"
	bus := dbustest.Start(t)
	d := newDevice(Battery(80, upower.StateDischarging))
	wire, held := dbusxtest.ExportHolding(t, bus, bus.Conn(t), BatteryPath, d.deviceInterface(), percentage, func(conn *dbus.Conn, iface dbusx.Interface) (func(), error) {
		return dbusx.Export(conn, BatteryPath, iface)
	})
	wire.RequireReadAnsweredFirst(t, held, upower.DeviceInterface,
		func() error { return d.set(map[string]any{percentage: 79.0}) },
		func() bool { return d.properties[percentage].Wire() == 79.0 },
		80.0, 79.0)
}

func TestADevicesChangeIsOneAnnouncementOfWhatChanged(t *testing.T) {
	bus := dbustest.Start(t)
	f := Serve(t, bus.Conn(t))
	f.Add(t, BatteryPath, Battery(80, upower.StateDischarging))
	signals, stop := dbusxtest.Signals(t, bus.Conn(t), 4, dbus.WithMatchObjectPath(BatteryPath))
	defer stop()
	f.Set(t, BatteryPath, map[string]any{"Percentage": 80.0})
	f.Set(t, BatteryPath, map[string]any{"Percentage": 79.0, "State": uint32(upower.StateCharging), "Capacity": 86.1})
	signal := waittest.For(t, signals, "the battery's change")
	want := map[string]dbus.Variant{"Percentage": dbus.MakeVariant(79.0), "State": dbus.MakeVariant(uint32(upower.StateCharging))}
	if got, _ := signal.Body[1].(map[string]dbus.Variant); !reflect.DeepEqual(got, want) {
		t.Errorf("the first announcement says %v, want %v", got, want)
	}
	if err := newDevice(LinePower(true)).set(map[string]any{"Percentage": 1.0}); err == nil {
		t.Error("a property the device was not served with was set")
	}
}
