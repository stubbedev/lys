package bluetooth

import (
	"context"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/bluetooth/bluetoothtest"
	"github.com/stubbedev/lys/desktop/service/bluetooth/internal/bluez"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func setTrustedCall(p dbus.ObjectPath) string { return bluez.Device + ".Set.Trusted " + string(p) }

func TestTrustPaired(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	ctx := context.Background()

	// The paired, untrusted headset becomes trusted.
	if err := s.TrustPaired(ctx, bluetoothtest.Dev1); err != nil {
		t.Fatalf("TrustPaired: %v", err)
	}
	if !f.Called(setTrustedCall(bluetoothtest.Dev1)) {
		t.Fatal("a paired device was not trusted")
	}
	waittest.Until(t, func() bool { d, _ := s.State().Device(bluetoothtest.Dev1); return d.Trusted }, "trusted")
	// An unpaired device is left alone: a stray trust would linger.
	if err := s.TrustPaired(ctx, bluetoothtest.Dev2); err != nil {
		t.Fatalf("TrustPaired unpaired: %v", err)
	}
	if f.Called(setTrustedCall(bluetoothtest.Dev2)) {
		t.Error("an unpaired device was trusted")
	}
	// An unknown device is an error, not a silent no-op.
	if err := s.TrustPaired(ctx, "/org/bluez/hci0/dev_GONE"); err == nil {
		t.Error("unknown device: want an error")
	}
}

func TestTrustPairedSkipsTrustedDevices(t *testing.T) {
	f := bluetoothtest.Start(t)
	props := bluetoothtest.DeviceProps("AA:BB:CC:DD:EE:01", "Headset", bluetoothtest.HCI0)
	props["Paired"] = dbus.MakeVariant(true)
	props["Trusted"] = dbus.MakeVariant(true)
	f.Add(bluetoothtest.Dev1, bluez.Device, props, false)
	s := startService(t, f)
	if err := s.TrustPaired(context.Background(), bluetoothtest.Dev1); err != nil {
		t.Fatal(err)
	}
	if f.Called(setTrustedCall(bluetoothtest.Dev1)) {
		t.Error("an already trusted device was written again")
	}
}

// A Paired or Trusted that cannot be understood is no reason to trust a
// device, nor to say it was done.
func TestTrustPairedRefusesAMistypedAnswer(t *testing.T) {
	for _, name := range []string{"Paired", "Trusted"} {
		t.Run(name, func(t *testing.T) {
			f := bluetoothtest.Start(t)
			props := bluetoothtest.DeviceProps("AA:BB:CC:DD:EE:01", "Headset", bluetoothtest.HCI0)
			props["Paired"] = dbus.MakeVariant(true)
			props[name] = dbus.MakeVariant("yes")
			f.Add(bluetoothtest.Dev1, bluez.Device, props, false)
			s := startService(t, f)
			if d, ok := s.State().Device(bluetoothtest.Dev1); !ok || d.Alias != "Headset" {
				t.Errorf("the device is listed as %+v, %v", d, ok)
			}
			if err := s.TrustPaired(t.Context(), bluetoothtest.Dev1); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("TrustPaired = %v, want an error naming %s", err, name)
			}
			if f.Called(setTrustedCall(bluetoothtest.Dev1)) {
				t.Error("the device was trusted")
			}
		})
	}
}
