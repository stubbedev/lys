package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/pulse"
)

func TestASoundDeviceShowsWhatItIs(t *testing.T) {
	dev := func(props map[string]string, port string) pulse.Device {
		return pulse.Device{Properties: props, ActivePort: port}
	}
	for _, c := range []struct {
		d    pulse.Device
		kind pulse.DeviceType
		want string
	}{
		{dev(map[string]string{"device.form_factor": "headset", "device.bus": "bluetooth"}, ""), pulse.DeviceOutput, symbolic.Headset},
		{dev(map[string]string{"device.bus": "bluetooth"}, ""), pulse.DeviceOutput, symbolic.Bluetooth},
		{dev(map[string]string{"device.bus": "pci"}, "hdmi-output-0"), pulse.DeviceOutput, symbolic.Monitor},
		{dev(map[string]string{"device.bus": "usb"}, "analog-output"), pulse.DeviceOutput, symbolic.USB},
		{dev(map[string]string{"device.bus": "pci"}, "analog-input-mic"), pulse.DeviceInput, symbolic.Mic},
		{dev(nil, ""), pulse.DeviceOutput, symbolic.Speaker},
	} {
		if got := soundDeviceIcon(c.d, c.kind); got != c.want {
			t.Errorf("%+v reads %s, want %s", c.d.Properties, got, c.want)
		}
	}
}
