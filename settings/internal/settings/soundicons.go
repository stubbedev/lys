package settings

import (
	"cmp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/ui/widget"
)

var formFactorIcons = map[string]string{
	"headphone":  symbolic.Headphones,
	"headset":    symbolic.Headset,
	"hands-free": symbolic.Headset,
	"speaker":    symbolic.Speaker,
	"tv":         symbolic.TV,
	"webcam":     symbolic.Webcam,
	"microphone": symbolic.Mic,
}

func soundDeviceIcon(d pulse.Device, kind pulse.DeviceType) string {
	if icon, ok := formFactorIcons[d.Properties["device.form_factor"]]; ok {
		return icon
	}
	switch {
	case d.Properties["device.bus"] == "bluetooth":
		return symbolic.Bluetooth
	case strings.Contains(strings.ToLower(d.ActivePort), "hdmi"), strings.Contains(strings.ToLower(d.ActivePort), "displayport"):
		return symbolic.Monitor
	case d.Properties["device.bus"] == "usb":
		return symbolic.USB
	case kind == pulse.DeviceInput:
		return symbolic.Mic
	}
	return symbolic.Speaker
}

func soundDeviceName(d pulse.Device) string { return cmp.Or(d.Description, d.Name) }

func showSoundDevices(d *widget.Dropdown, devices []pulse.Device, kind pulse.DeviceType, current pulse.DeviceKey) []pulse.DeviceKey {
	devices = slices.DeleteFunc(slices.Clone(devices), func(dev pulse.Device) bool { return !dev.Pickable(dev.Key == current) })
	keys := make([]pulse.DeviceKey, len(devices))
	names := make([]string, len(devices))
	for i, dev := range devices {
		keys[i], names[i] = dev.Key, soundDeviceName(dev)
	}
	selected := slices.Index(keys, current)
	if slices.Equal(d.Items(), names) && d.Selected() == selected {
		return keys
	}
	rows := make([]widget.DropdownRow, len(devices))
	for i, dev := range devices {
		rows[i] = widget.DropdownRow{Label: names[i], Leading: appIconRow(soundDeviceIcon(dev, kind))}
	}
	d.SetRows(rows, selected)
	return keys
}
