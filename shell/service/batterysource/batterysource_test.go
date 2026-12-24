package batterysource_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/upower"
	"github.com/stubbedev/lys/lib/upower/upowertest"
	"github.com/stubbedev/lys/shell/service/batterysource"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func source(t *testing.T, devices ...func(*upowertest.Fake)) *batterysource.Source {
	t.Helper()
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	for _, add := range devices {
		add(fake)
	}
	return batterysource.New(bus.Conn(t))
}

func TestTheMachineBatteryIsUPowersSampleOfIt(t *testing.T) {
	src := source(t, func(fake *upowertest.Fake) {
		fake.Add(t, upowertest.BatteryPath, upowertest.Battery(80, upower.StateDischarging))
		fake.SetOnBattery(t, true)
	})
	device, err := src.Read(t.Context())
	if err != nil {
		t.Fatalf("reading the battery: %v", err)
	}
	want := powersupply.Device{
		Percentage: 80, State: powersupply.StateDischarging, IsPresent: true,
		Energy: 40.56, EnergyFull: 49.08, EnergyRate: 8.12, Capacity: 49.08 * 100 / 57,
		TimeToEmpty: time.Duration(4.99507 * float64(time.Hour)).Round(time.Second),
	}
	if device != want {
		t.Errorf("the battery reads %+v, want %+v", device, want)
	}
}

func TestTheBatteriesAreOneDeviceWithTheRatesAddedUp(t *testing.T) {
	src := source(t, func(fake *upowertest.Fake) {
		fake.Add(t, upowertest.BatteryPath, upowertest.Battery(80, upower.StateDischarging))
		fake.Add(t, "/org/freedesktop/UPower/devices/battery_BAT1", upowertest.Battery(60, upower.StateDischarging))
	})
	device, err := src.Read(t.Context())
	if err != nil {
		t.Fatalf("reading the batteries: %v", err)
	}
	if device.Percentage < 82 || device.Percentage > 83 {
		t.Errorf("two batteries at 80%% and 60%% read %v%%, want their share of the energy, 82.6", device.Percentage)
	}
	if math.Abs(device.EnergyRate-16.24) > 1e-9 {
		t.Errorf("their rate reads %v W, want 16.24", device.EnergyRate)
	}
}

func TestTheWarningIsTheLevelUPowerPublished(t *testing.T) {
	for _, tc := range []struct {
		name       string
		percentage float64
		state      upower.State
		level      upower.WarningLevel
		want       powersupply.WarningLevel
	}{
		{"above every threshold of upower.conf", 15, upower.StateDischarging, upower.WarningNone, powersupply.WarningNone},
		{"low", 9, upower.StateDischarging, upower.WarningLow, powersupply.WarningLow},
		{"critical", 4, upower.StateDischarging, upower.WarningCritical, powersupply.WarningCritical},
		{"action", 1, upower.StateDischarging, upower.WarningAction, powersupply.WarningAction},
		{"warned while full", 25, upower.StateDischarging, upower.WarningLow, powersupply.WarningLow},
		{"charging", 4, upower.StateCharging, upower.WarningNone, powersupply.WarningNone},
	} {
		src := source(t, func(fake *upowertest.Fake) {
			battery := upowertest.Battery(tc.percentage, tc.state)
			battery["WarningLevel"] = uint32(tc.level)
			fake.Add(t, upowertest.BatteryPath, battery)
		})
		device, err := src.Read(t.Context())
		if err != nil {
			t.Fatalf("%s: reading a battery at %v%%: %v", tc.name, tc.percentage, err)
		}
		if device.WarningLevel != tc.want {
			t.Errorf("%s: at %v%% in state %d with UPower at %v, the warning is %v, want %v",
				tc.name, tc.percentage, tc.state, tc.level, device.WarningLevel, tc.want)
		}
	}
}

func TestTheMachineWarnsAtItsEmptiestBattery(t *testing.T) {
	src := source(t, func(fake *upowertest.Fake) {
		fake.Add(t, upowertest.BatteryPath, upowertest.Battery(60, upower.StateDischarging))
		critical := upowertest.Battery(30, upower.StateDischarging)
		critical["WarningLevel"] = uint32(upower.WarningCritical)
		fake.Add(t, "/org/freedesktop/UPower/devices/battery_BAT1", critical)
	})
	device, err := src.Read(t.Context())
	if err != nil {
		t.Fatalf("reading the batteries: %v", err)
	}
	if device.WarningLevel != powersupply.WarningCritical {
		t.Errorf("a battery beside a critical one reads %v, want %v", device.WarningLevel, powersupply.WarningCritical)
	}
}

func TestThePeripheralsAreTheDevicesWithABatteryOfTheirOwn(t *testing.T) {
	src := source(t, func(fake *upowertest.Fake) {
		peripheral := upowertest.Peripheral("Logitech MX Vertical", 99)
		peripheral["WarningLevel"] = uint32(upower.WarningLow)
		fake.Add(t, upowertest.BatteryPath, upowertest.Battery(80, upower.StateDischarging))
		fake.Add(t, upowertest.LinePowerPath, upowertest.LinePower(true))
		fake.Add(t, "/org/freedesktop/UPower/devices/battery_hidpp_battery_0", peripheral)
	})
	peripherals, err := src.Peripherals(t.Context())
	if err != nil {
		t.Fatalf("reading the peripherals: %v", err)
	}
	want := []powersupply.Peripheral{{
		Name: "hidpp_battery_0", Kind: powersupply.KindMouse, Model: "Logitech MX Vertical",
		Percentage: 100, State: powersupply.StateFullyCharged, WarningLevel: powersupply.WarningLow,
	}}
	if len(peripherals) != 1 || peripherals[0] != want[0] {
		t.Errorf("the peripherals read %+v, want %+v", peripherals, want)
	}
}

func TestABusWithoutUPowerHasNoBatteryRatherThanALevel(t *testing.T) {
	device, err := batterysource.New(dbustest.Start(t).Conn(t)).Read(t.Context())
	if err != nil {
		t.Fatalf("reading without UPower: %v", err)
	}
	if device.IsPresent || device.Percentage != 0 || device.State != powersupply.StateUnknown {
		t.Errorf("without UPower the battery reads %+v, want absent and unknown", device)
	}
	peripherals, err := batterysource.New(nil).Peripherals(t.Context())
	if err != nil || len(peripherals) != 0 {
		t.Errorf("without a bus the peripherals read %v, %v, want none", peripherals, err)
	}
}

func TestADeviceOfAnotherTypeIsAnErrorRatherThanADefault(t *testing.T) {
	src := source(t, func(fake *upowertest.Fake) {
		battery := upowertest.Battery(80, upower.StateDischarging)
		battery["Percentage"] = "80"
		fake.Add(t, upowertest.BatteryPath, battery)
	})
	device, err := src.Read(t.Context())
	if err == nil {
		t.Fatalf("read %+v, want the percentage of the wrong type refused", device)
	}
	if !strings.Contains(err.Error(), "Percentage") {
		t.Errorf("the error reads %q, want it to name Percentage", err)
	}
}

func TestTheSourceOpensNoPowerSupplyClass(t *testing.T) {
	entries, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(entry)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), kernfs.PowerSupply) {
			t.Errorf("%s names the power_supply class: the bar reads UPower, which is its one poller", entry)
		}
	}
}
