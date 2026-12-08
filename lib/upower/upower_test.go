package upower_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/upower"
	"github.com/stubbedev/lys/lib/upower/upowertest"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestUPowerPublishesTheBatteryTheLinePowerAndTheManagersOwnView(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.Add(t, upowertest.BatteryPath, upowertest.Battery(80, upower.StateDischarging))
	fake.Add(t, upowertest.LinePowerPath, upowertest.LinePower(true))
	fake.SetOnBattery(t, true)

	client := upower.New(bus.Conn(t))
	devices, err := client.Devices(t.Context())
	if err != nil {
		t.Fatalf("reading the devices: %v", err)
	}
	if len(devices) != 2 {
		t.Fatalf("read %d devices, want the battery and the line power: %v", len(devices), devices)
	}
	battery, line := devices[0], devices[1]
	if battery.Path != upowertest.BatteryPath || line.Path != upowertest.LinePowerPath {
		t.Fatalf("read %v and %v, want the battery and the line power", battery.Path, line.Path)
	}
	if battery.Type != upower.KindBattery || battery.Percentage != 80 || battery.State != upower.StateDischarging {
		t.Errorf("the battery reads %+v, want a battery at 80%% discharging", battery)
	}
	if battery.TimeToEmpty != 3*time.Hour || battery.Energy != 40.56 || battery.EnergyRate != 8.12 || !battery.IsPresent {
		t.Errorf("the battery reads %+v, want its time to empty, energy and rate", battery)
	}
	if !line.Online || line.Type != upower.KindLinePower {
		t.Errorf("the line power reads %+v, want the adapter online", line)
	}
	manager, err := client.Manager(t.Context())
	if err != nil {
		t.Fatalf("reading the manager: %v", err)
	}
	if !manager.OnBattery {
		t.Errorf("the manager reads %+v, want the machine on its battery", manager)
	}
}

func TestADevicePropertyOfAnotherTypeIsAnErrorRatherThanADefault(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	battery := upowertest.Battery(80, upower.StateDischarging)
	battery["Percentage"] = "80"
	fake.Add(t, upowertest.BatteryPath, battery)

	devices, err := upower.New(bus.Conn(t)).Devices(t.Context())
	if err == nil {
		t.Fatalf("read %v, want the percentage of the wrong type refused", devices)
	}
	if !strings.Contains(err.Error(), "Percentage") {
		t.Errorf("the error reads %q, want it to name Percentage", err)
	}
}

func TestABatteryReportsItsUpdateTimeWhicheverWidthUPowerSends(t *testing.T) {
	want := time.Unix(1796752129, 0)
	for name, published := range map[string]any{
		"unsigned": uint64(1796752129),
		"signed":   int64(1796752129),
	} {
		t.Run(name, func(t *testing.T) {
			bus := dbustest.Start(t)
			fake := upowertest.Serve(t, bus.Conn(t))
			battery := upowertest.Battery(80, upower.StateDischarging)
			battery["UpdateTime"] = published
			fake.Add(t, upowertest.BatteryPath, battery)

			devices, err := upower.New(bus.Conn(t)).Devices(t.Context())
			if err != nil {
				t.Fatalf("reading the devices: %v", err)
			}
			if len(devices) != 1 || !devices[0].UpdateTime.Equal(want) {
				t.Fatalf("read %v, want the battery updated at %v", devices, want)
			}
		})
	}
}

func TestAnUpdateTimeThatIsNoSecondCountIsAnErrorRatherThanADefault(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	battery := upowertest.Battery(80, upower.StateDischarging)
	battery["UpdateTime"] = "yesterday"
	fake.Add(t, upowertest.BatteryPath, battery)

	devices, err := upower.New(bus.Conn(t)).Devices(t.Context())
	if err == nil {
		t.Fatalf("read %v, want the update time of the wrong type refused", devices)
	}
	if !strings.Contains(err.Error(), "UpdateTime") {
		t.Errorf("the error reads %q, want it to name UpdateTime", err)
	}
}

func TestABusWithoutUPowerIsUnavailableRatherThanEmpty(t *testing.T) {
	bus := dbustest.Start(t)
	client := upower.New(bus.Conn(t))
	if devices, err := client.Devices(t.Context()); !errors.Is(err, upower.ErrUnavailable) {
		t.Fatalf("read %v, %v, want upower.ErrUnavailable", devices, err)
	}
	if manager, err := client.Manager(t.Context()); !errors.Is(err, upower.ErrUnavailable) {
		t.Fatalf("read %+v, %v, want upower.ErrUnavailable", manager, err)
	}
	if _, _, err := upower.New(nil).Subscribe(t.Context()); !errors.Is(err, upower.ErrUnavailable) {
		t.Fatalf("subscribed without a bus, %v, want upower.ErrUnavailable", err)
	}
	if _, err := upower.New(nil).Devices(t.Context()); !errors.Is(err, upower.ErrUnavailable) {
		t.Fatalf("read without a bus, %v, want upower.ErrUnavailable", err)
	}
}

func TestAChangeOnTheBusTicksTheSubscription(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.Add(t, upowertest.BatteryPath, upowertest.Battery(80, upower.StateCharging))

	client := upower.New(bus.Conn(t))
	ticks, stop, err := client.Subscribe(t.Context())
	if err != nil {
		t.Fatalf("subscribing: %v", err)
	}
	defer func() { _ = stop() }()
	drain(ticks)

	fake.Set(t, upowertest.BatteryPath, map[string]any{"Percentage": 79.0, "State": uint32(upower.StateDischarging)})
	waittest.For(t, ticks, "a tick for the battery's change")

	fake.SetOnBattery(t, true)
	waittest.For(t, ticks, "a tick for the manager's change")

	fake.Add(t, upowertest.LinePowerPath, upowertest.LinePower(true))
	waittest.For(t, ticks, "a tick for a device added")

	fake.Remove(t, upowertest.LinePowerPath)
	waittest.For(t, ticks, "a tick for a device removed")
}

func TestTheSubscriptionEndsWithItsContext(t *testing.T) {
	bus := dbustest.Start(t)
	upowertest.Serve(t, bus.Conn(t))
	ctx, cancel := context.WithCancel(t.Context())
	ticks, stop, err := upower.New(bus.Conn(t)).Subscribe(ctx)
	if err != nil {
		t.Fatalf("subscribing: %v", err)
	}
	cancel()
	waittest.Until(t, func() bool {
		select {
		case _, open := <-ticks:
			return !open
		default:
			return false
		}
	}, "the subscription to end with its context")
	if err := stop(); err != nil {
		t.Fatalf("stopping an ended subscription: %v", err)
	}
}

// drain drops the ticks a subscription made before the test's own change.
func drain(ticks <-chan struct{}) {
	for {
		select {
		case <-ticks:
		default:
			return
		}
	}
}
