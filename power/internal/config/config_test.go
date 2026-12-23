package config

import (
	"testing"

	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/internal/devicepower"
)

func load(vars map[string]string) (Config, error) {
	getenv := func(key string) string { return vars[key] }
	return Load(LoadPaths(getenv), getenv)
}

func TestDevicePolicyDefaultsToBatteryWithNothingDenied(t *testing.T) {
	t.Parallel()
	cfg, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Devices.Mode != device.ModeBattery || len(cfg.Devices.Deny) != 0 {
		t.Errorf("defaults %+v", cfg.Devices)
	}
}

func TestDevicePolicyReadsTheModeAndDenylist(t *testing.T) {
	t.Parallel()
	cfg, err := load(map[string]string{
		"LYS_POWER_DEVICE_POLICY": "always",
		"LYS_POWER_DEVICE_DENY":   "pci:8086:a840  usb:046d:c52b",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []devicepower.Denied{
		{Bus: devicepower.BusPCI, ID: devicepower.DeviceID{Vendor: 0x8086, Product: 0xa840}},
		{Bus: devicepower.BusUSB, ID: devicepower.DeviceID{Vendor: 0x046d, Product: 0xc52b}},
	}
	if cfg.Devices.Mode != device.ModeAlways || len(cfg.Devices.Deny) != 2 || cfg.Devices.Deny[0] != want[0] || cfg.Devices.Deny[1] != want[1] {
		t.Errorf("read %+v", cfg.Devices)
	}
}

func TestABadDevicePolicyFailsTheLoad(t *testing.T) {
	t.Parallel()
	for env, value := range map[string]string{
		"LYS_POWER_DEVICE_POLICY": "sometimes",
		"LYS_POWER_DEVICE_DENY":   "8086:a840",
	} {
		t.Run(env, func(t *testing.T) {
			t.Parallel()
			if _, err := load(map[string]string{env: value}); err == nil {
				t.Errorf("%s=%s loaded", env, value)
			}
		})
	}
}
