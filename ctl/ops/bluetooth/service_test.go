package bluetooth

import (
	"context"
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/bluetooth/bluetoothtest"
	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// lysctl runs commands on what is on the system bus of the test.
func lysctl(t *testing.T) func(args ...string) clitest.Outcome {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return func(args ...string) clitest.Outcome {
		return clitest.Run(Noun(connections), append([]string{"bluetooth"}, args...)...)
	}
}

func startBlueZ(t *testing.T, powered bool) *bluetoothtest.BlueZ {
	t.Helper()
	bluez := bluetoothtest.Start(t)
	bluez.Bus.UseAsSystemBus(t)
	bluez.Add(bluetoothtest.HCI0, bluetoothtest.Adapter, bluetoothtest.AdapterProps("00:11", powered), false)
	bluez.Add(bluetoothtest.Dev1, bluetoothtest.Device, bluetoothtest.DeviceProps("AA:01", "Headset", bluetoothtest.HCI0), false)
	bluez.Add(bluetoothtest.Dev1, bluetoothtest.Battery, map[string]dbus.Variant{"Percentage": dbus.MakeVariant(uint8(80))}, false)
	return bluez
}

// TestTheServiceOverBlueZ holds the adapter to a BlueZ on a private bus.
func TestTheServiceOverBlueZ(t *testing.T) {
	bluez := startBlueZ(t, true)
	desktop, err := bluetooth.New(t.Context(), bluez.Bus.Conn(t), bluetooth.DefaultAgent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = desktop.Close() })
	run := lysctl(t)
	for _, tc := range []struct {
		args string
		out  string
	}{
		{"status", "Bluetooth\ton\nConnected\t\nName\thost\nDiscoverable\tno\nScanning\tno\nAddress\t00:11\n"},
		{"show headset", "Device\tHeadset\nState\tnew\nBattery\t80%\nAddress\tAA:01\nTrusted\tno\nKind\taudio-headphones\nSignal\t-60 dBm\n"},
		{"connect headset", "Headset\tconnected\t80%\n"},
		{"list", "*\tHeadset\tconnected\t80%\tAA:01\n"},
		{"trust headset", "on\n"},
		{"trust headset off", "off\n"},
		{"disconnect headset", "Headset\tpaired\n"},
		{"connect headset", "Headset\tconnected\t80%\n"},
		{"trust headset", "off\n"},
		{"rename headset Ears", "Ears\tconnected\t80%\n"},
		{"scan --for 1ms", "*\tEars\tconnected\t80%\tAA:01\n"},
		{"name sofa", "sofa\n"},
		{"name", "sofa\n"},
		{"discoverable on", "on\n"},
		{"discoverable", "on\n"},
		{"forget ears --yes", "forgot Ears\n"},
		{"list", ""},
		{"power off", "off\n"},
		{"power", "off\n"},
	} {
		if got := run(strings.Fields(tc.args)...); got.Status != 0 || got.Out != tc.out {
			t.Errorf("%s: got %+v, want %q", tc.args, got, tc.out)
		}
	}
	if !bluez.Called("StartDiscovery "+string(bluetoothtest.HCI0)) || bluez.Prop(bluetoothtest.HCI0, bluetoothtest.Adapter, "Discovering") != false {
		t.Error("scan did not start and stop the discovery")
	}
	if _, _, desktopIsAsked := bluez.Registration(); !desktopIsAsked {
		t.Error("a command took the pairing from the desktop")
	}
}

func TestFollowTellsOfEachChange(t *testing.T) {
	bluez := startBlueZ(t, true)
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	r, err := onBlueZ(connections).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	next, stop := iter.Pull2(distinct.Of(r.Follow(ctx), State.status))
	defer stop()
	for _, powered := range []bool{true, false} {
		if got, err, ok := next(); err != nil || !ok || got.Powered != powered {
			t.Fatalf("got %+v, %v, %v; want powered %v", got, err, ok, powered)
		}
		bluez.Update(bluetoothtest.HCI0, bluetoothtest.Adapter, map[string]dbus.Variant{"Powered": dbus.MakeVariant(false)})
	}
	cancel()
	if got, err, ok := next(); ok {
		t.Errorf("after its context ended: got %+v, %v", got, err)
	}
}

func TestWhatIsMissingIsSaid(t *testing.T) {
	t.Run("the service", func(t *testing.T) {
		dbustest.Start(t).UseAsSystemBus(t)
		want := clitest.Outcome{Status: 3, Err: "lysctl bluetooth status: Bluetooth is not running (bluetoothd provides it)\n"}
		if got := lysctl(t)("status"); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})
	t.Run("the adapter", func(t *testing.T) {
		bluetoothtest.Start(t).Bus.UseAsSystemBus(t)
		want := clitest.Outcome{Status: 1, Err: "lysctl bluetooth list: Bluetooth: this computer has no Bluetooth adapter\n"}
		if got := lysctl(t)("list"); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})
	t.Run("the power", func(t *testing.T) {
		bluez := startBlueZ(t, false)
		for _, args := range [][]string{{"scan"}, {"connect", "headset"}} {
			got := lysctl(t)(args...)
			if got.Status != 1 || got.Err != "lysctl bluetooth "+args[0]+": Bluetooth: it is off; lysctl bluetooth power on turns it on\n" {
				t.Errorf("%s: got %+v", args, got)
			}
		}
		if bluez.Called("Pair " + string(bluetoothtest.Dev1)) {
			t.Error("a device was paired")
		}
	})
}
