package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower/upowertest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/nap"
)

func TestEveryConfiguredNapLevelIsALevelAppNapKnows(t *testing.T) {
	configured := map[string]config.NapLevel{}
	for _, l := range config.NapLevels() {
		configured[string(l)] = l
	}
	got, err := napLevels(configured)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(nap.Levels()) {
		t.Fatalf("the config names %d levels and App Nap knows %d", len(got), len(nap.Levels()))
	}
	for name, l := range got {
		if l.String() != name {
			t.Errorf("%s became %v", name, l)
		}
	}
	if _, err := napLevels(map[string]config.NapLevel{"x": "deep"}); err == nil {
		t.Error("an unknown level was taken")
	}
}

// TestAppNapReadsThePowerSourceFromUPower is App Nap's view of the
// machine: UPower's OnBattery, and the tick its changes come on.
func TestAppNapReadsThePowerSourceFromUPower(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.SetOnBattery(t, true)
	onBattery, ticks, stop, err := followSupply(t.Context(), bus.Conn(t))
	if err != nil {
		t.Fatalf("following UPower: %v", err)
	}
	defer func() { _ = stop() }()
	if on, err := onBattery(t.Context()); err != nil || !on {
		t.Fatalf("a machine on its battery reads %v, %v", on, err)
	}
	fake.SetOnBattery(t, false)
	waittest.For(t, ticks, "the power source change")
	if on, err := onBattery(t.Context()); err != nil || on {
		t.Errorf("a machine back on mains reads %v, %v", on, err)
	}
}

// TestAppNapWithoutUPowerNapsAsOnMainsPower is the other half: an
// unknown power source naps as mains does, and is never taken for a
// battery.
func TestAppNapWithoutUPowerNapsAsOnMainsPower(t *testing.T) {
	for name, system := range map[string]*dbus.Conn{
		"no UPower on the bus": dbustest.Start(t).Conn(t),
		"no system bus":        nil,
	} {
		onBattery, ticks, stop, err := followSupply(t.Context(), system)
		if err != nil {
			t.Fatalf("%s: App Nap gave up: %v", name, err)
		}
		if on, err := onBattery(t.Context()); err != nil || on {
			t.Errorf("%s: App Nap reads %v, %v, want mains", name, on, err)
		}
		if system == nil && ticks != nil {
			t.Errorf("%s: App Nap follows a power source that is not there", name)
		}
		if err := stop(); err != nil {
			t.Errorf("%s: stopping the follow: %v", name, err)
		}
	}
}
