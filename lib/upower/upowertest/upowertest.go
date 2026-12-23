// Package upowertest serves a fake org.freedesktop.UPower on a test's own
// bus: devices whose properties the test sets and whose changes it
// announces, so what reads them is tested without the embedded controller
// of the machine the test runs on.
package upowertest

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower"
)

// Device paths the fake serves, named as UPower names them.
var (
	BatteryPath   = dbus.ObjectPath("/org/freedesktop/UPower/devices/battery_BAT0")
	LinePowerPath = dbus.ObjectPath("/org/freedesktop/UPower/devices/line_power_AC")
)

// Battery is the properties of a laptop battery at percentage in state,
// with the rest of what UPower publishes for one: discharging above every
// threshold of upower.conf warns at Discharging, anything else at None.
func Battery(percentage float64, state upower.State) map[string]any {
	warning := upower.WarningNone
	if state == upower.StateDischarging {
		warning = upower.WarningDischarging
	}
	return map[string]any{
		"NativePath":       "BAT0",
		"Type":             uint32(upower.KindBattery),
		"PowerSupply":      true,
		"IsPresent":        true,
		"Percentage":       percentage,
		"State":            uint32(state),
		"WarningLevel":     uint32(warning),
		"Capacity":         86.1,
		"Energy":           40.56,
		"EnergyFull":       49.08,
		"EnergyFullDesign": 57.0,
		"EnergyRate":       8.12,
		"TimeToEmpty":      int64(3 * 60 * 60),
		"UpdateTime":       uint64(1796752129),
	}
}

// LinePower is the properties of the AC adapter, online or not.
func LinePower(online bool) map[string]any {
	return map[string]any{
		"NativePath":  "AC",
		"Type":        uint32(upower.KindLinePower),
		"PowerSupply": true,
		"Online":      online,
	}
}

// Peripheral is the properties of a mouse's battery, whose percentage
// UPower was told and which it reports as the coarse level full.
func Peripheral(model string, percentage float64) map[string]any {
	return map[string]any{
		"NativePath":   "hidpp_battery_0",
		"Model":        model,
		"Type":         uint32(upower.KindMouse),
		"PowerSupply":  false,
		"IsPresent":    true,
		"Percentage":   percentage,
		"BatteryLevel": uint32(upower.LevelFull),
		"State":        uint32(upower.StateFullyCharged),
		"WarningLevel": uint32(upower.WarningNone),
	}
}

// Fake is one UPower on a test's bus.
type Fake struct {
	conn *dbus.Conn

	mu        sync.Mutex
	onBattery bool
	asked     int
	devices   map[dbus.ObjectPath]map[string]any
	exports   map[dbus.ObjectPath]func()
}

// Serve owns org.freedesktop.UPower on conn, with no device on it yet.
func Serve(t testing.TB, conn *dbus.Conn) *Fake {
	t.Helper()
	f := &Fake{conn: conn, devices: map[dbus.ObjectPath]map[string]any{}, exports: map[dbus.ObjectPath]func(){}}
	export, err := dbusx.Export(conn, upower.ServicePath, dbusx.Interface{
		Name:       upower.Interface,
		Methods:    manager{f: f},
		Properties: dbusx.Getters{"OnBattery": func() any { return f.battery() }},
		Signals:    []dbusx.SignalDecl{upower.DeviceAdded, upower.DeviceRemoved},
	})
	if err != nil {
		t.Fatalf("serve %s: %v", upower.ServiceName, err)
	}
	release, err := dbusx.Own(conn, upower.ServiceName)
	if err != nil {
		export()
		t.Fatalf("own %s: %v", upower.ServiceName, err)
	}
	t.Cleanup(func() {
		release()
		export()
	})
	return f
}

// manager answers UPower's manager interface.
type manager struct{ f *Fake }

// EnumerateDevices lists the devices the fake serves, by path, and
// UPower's DisplayDevice beside them, which the fake does not serve.
func (m manager) EnumerateDevices() ([]dbus.ObjectPath, *dbus.Error) {
	return append(m.f.paths(), upower.DisplayPath), nil
}

// GetDisplayDevice names the composite the fake does not serve.
func (m manager) GetDisplayDevice() (dbus.ObjectPath, *dbus.Error) {
	return upower.DisplayPath, nil
}

// Add serves a device at path with properties and announces it.
func (f *Fake) Add(t testing.TB, path dbus.ObjectPath, properties map[string]any) {
	t.Helper()
	if err := f.serve(path, properties); err != nil {
		t.Fatalf("serve %s: %v", path, err)
	}
	if err := upower.DeviceAdded.Emit(f.conn, upower.ServicePath, upower.DeviceChange{Device: path}); err != nil {
		t.Fatalf("announce %s: %v", path, err)
	}
}

// Set changes the properties of the device at path and announces the
// ones it changed; a property the device was not served with is refused.
func (f *Fake) Set(t testing.TB, path dbus.ObjectPath, changed map[string]any) {
	t.Helper()
	f.mu.Lock()
	properties, served := f.devices[path]
	if !served {
		f.mu.Unlock()
		t.Fatalf("%s is not served", path)
	}
	variants := make(map[string]dbus.Variant, len(changed))
	for name, value := range changed {
		if _, known := properties[name]; !known {
			f.mu.Unlock()
			t.Fatalf("%s has no property %s", path, name)
		}
		properties[name] = value
		variants[name] = dbus.MakeVariant(value)
	}
	f.mu.Unlock()
	if err := dbusxtest.EmitPropertiesChanged(f.conn, path, dbusx.ChangedProperties{
		Interface: upower.DeviceInterface,
		Changed:   variants,
	}); err != nil {
		t.Fatalf("announce %s at %s: %v", upower.DeviceInterface, path, err)
	}
}

// Remove takes the device at path away and announces it.
func (f *Fake) Remove(t testing.TB, path dbus.ObjectPath) {
	t.Helper()
	f.mu.Lock()
	export, served := f.exports[path]
	delete(f.exports, path)
	delete(f.devices, path)
	f.mu.Unlock()
	if !served {
		t.Fatalf("%s is not served", path)
	}
	export()
	if err := upower.DeviceRemoved.Emit(f.conn, upower.ServicePath, upower.DeviceChange{Device: path}); err != nil {
		t.Fatalf("announce %s: %v", path, err)
	}
}

// SetOnBattery says whether the machine runs on its battery and, when
// that changed, announces it.
func (f *Fake) SetOnBattery(t testing.TB, on bool) {
	t.Helper()
	f.mu.Lock()
	same := f.onBattery == on
	f.onBattery = on
	f.mu.Unlock()
	if same {
		return
	}
	if err := dbusxtest.EmitPropertiesChanged(f.conn, upower.ServicePath, dbusx.ChangedProperties{
		Interface: upower.Interface,
		Changed:   map[string]dbus.Variant{"OnBattery": dbus.MakeVariant(on)},
	}); err != nil {
		t.Fatalf("announce OnBattery: %v", err)
	}
}

// serve exports one device's properties at path, which reads them as
// they are when asked.
func (f *Fake) serve(path dbus.ObjectPath, properties map[string]any) error {
	getters := make(dbusx.Getters, len(properties))
	for name := range properties {
		getters[name] = func() any { return f.property(path, name) }
	}
	export, err := dbusx.Export(f.conn, path, dbusx.Interface{Name: upower.DeviceInterface, Properties: getters})
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, taken := f.exports[path]; taken {
		export()
		return fmt.Errorf("%s is already served", path)
	}
	f.devices[path] = properties
	f.exports[path] = export
	return nil
}

func (f *Fake) property(path dbus.ObjectPath, name string) any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.devices[path][name]
}

// Asked is how often a client has read OnBattery.
func (f *Fake) Asked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked
}

func (f *Fake) battery() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked++
	return f.onBattery
}

func (f *Fake) paths() []dbus.ObjectPath {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]dbus.ObjectPath, 0, len(f.devices))
	for path := range f.devices {
		out = append(out, path)
	}
	slices.Sort(out)
	return out
}
