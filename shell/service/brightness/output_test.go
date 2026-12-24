package brightness

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/kernfs"
)

type fakeSysfs struct {
	t        *testing.T
	devices  string
	drm      string
	adapters string
}

func newFakeSysfs(t *testing.T) *fakeSysfs {
	t.Helper()
	root := t.TempDir()
	f := &fakeSysfs{
		t:        t,
		devices:  filepath.Join(root, "devices", "pci0000:00", "0000:00:02.0"),
		drm:      filepath.Join(root, kernfs.ClassDir, kernfs.DRM),
		adapters: filepath.Join(root, "bus", "i2c", "devices"),
	}
	for _, dir := range []string{f.devices, f.drm, f.adapters} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *fakeSysfs) hardware() hardware {
	return hardware{drmDir: f.drm, i2cAdapterDir: f.adapters}
}

func (f *fakeSysfs) link(target, link string) {
	f.t.Helper()
	if err := os.Symlink(target, link); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeSysfs) connector(sysname string) string {
	f.t.Helper()
	dir := filepath.Join(f.devices, "drm", "card1", sysname)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	f.link(dir, filepath.Join(f.drm, sysname))
	return dir
}

func (f *fakeSysfs) adapter(bus uint32, parent string) string {
	f.t.Helper()
	dir := filepath.Join(parent, i2cNodePrefix+strconv.FormatUint(uint64(bus), 10))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	f.link(dir, filepath.Join(f.adapters, filepath.Base(dir)))
	return dir
}

func TestI2CConnectorFromDPAuxAndHDMIDDCLink(t *testing.T) {
	sysfs := newFakeSysfs(t)
	sysfs.adapter(6, sysfs.connector("card1-DP-2"))
	hdmi := sysfs.adapter(3, sysfs.devices)
	sysfs.link(hdmi, filepath.Join(sysfs.connector("card1-HDMI-A-1"), "ddc"))
	sysfs.adapter(9, sysfs.devices)
	hw := sysfs.hardware()
	for bus, want := range map[uint32]string{6: "DP-2", 3: "HDMI-A-1", 9: ""} {
		if got, err := hw.i2cConnector(bus); err != nil || got != want {
			t.Errorf("i2c-%d lights %q (%v), want %q", bus, got, err, want)
		}
	}
	if got, err := hw.i2cConnector(12); err == nil {
		t.Errorf("a bus with no adapter resolved to %q", got)
	}
}

func deviceNames(devices []Device) []string {
	names := make([]string, len(devices))
	for i, d := range devices {
		names[i] = d.Name
	}
	return names
}

func TestForOutputPicksTheDevicesWiredToTheOutput(t *testing.T) {
	devices := []Device{
		{Name: "intel_backlight", Type: TypeRaw, Connector: "eDP-1"},
		{Name: "acpi_video0", Type: TypeFirmware},
		{Name: "ddci2c-6", Type: TypeDDC, Connector: "DP-2"},
		{Name: "ddci2c-3", Type: TypeDDC, Connector: "HDMI-A-1"},
	}
	for output, want := range map[string][]string{
		"eDP-1":    {"intel_backlight"},
		"DP-2":     {"ddci2c-6"},
		"HDMI-A-1": {"ddci2c-3"},
	} {
		got, err := forOutput(devices, output)
		if err != nil || !slices.Equal(deviceNames(got), want) {
			t.Errorf("forOutput(%s) = %v, %v; want %v", output, deviceNames(got), err, want)
		}
	}
}

func TestForOutputFallsBackToUnwiredBacklightsOnlyForAnInternalPanel(t *testing.T) {
	devices := []Device{
		{Name: "nvidia_0", Type: TypeRaw},
		{Name: "acpi_video0", Type: TypeFirmware},
		{Name: "ddci2c-6", Type: TypeDDC, Connector: "DP-2"},
		{Name: "ddci2c-9", Type: TypeDDC},
	}
	for _, panel := range []string{"eDP-1", "LVDS-1", "DSI-1"} {
		got, err := forOutput(devices, panel)
		if err != nil || !slices.Equal(deviceNames(got), []string{"acpi_video0"}) {
			t.Errorf("forOutput(%s) = %v, %v; want the firmware backlight alone", panel, deviceNames(got), err)
		}
	}
	_, err := forOutput(devices, "HDMI-A-2")
	want := "no backlight or DDC/CI monitor drives output HDMI-A-2 (outputs with one: DP-2)"
	if err == nil || err.Error() != want {
		t.Errorf("an external output without a device: %v, want %q", err, want)
	}
}

func TestForOutputKeepsTheBestBacklightKindAndEveryMonitor(t *testing.T) {
	devices := []Device{
		{Name: "raw", Type: TypeRaw, Connector: "eDP-1"},
		{Name: "platform", Type: TypePlatform, Connector: "eDP-1"},
		{Name: "ddcci", Type: TypeDDC, Connector: "eDP-1"},
	}
	got, err := forOutput(devices, "eDP-1")
	if err != nil || !slices.Equal(deviceNames(got), []string{"platform", "ddcci"}) {
		t.Errorf("forOutput = %v, %v; want platform and the monitor", deviceNames(got), err)
	}
}

func TestForOutputWithNoDevicesNamesNone(t *testing.T) {
	_, err := forOutput(nil, "eDP-1")
	if err == nil || err.Error() != "no backlight or DDC/CI monitor drives output eDP-1" {
		t.Errorf("no devices: %v", err)
	}
}
