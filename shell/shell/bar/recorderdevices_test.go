package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
)

func inputDevice(index uint32, name, description string) pulse.InputDevice {
	return pulse.InputDevice{Key: pulse.DeviceKey{Index: index, Type: pulse.DeviceInput}, Name: name, Description: description}
}

func TestMicrophoneSources(t *testing.T) {
	if got := microphoneSources(nil, ""); !slices.Equal(got, []devicechoice.DeviceChoice{{ID: "", Label: "Default"}}) {
		t.Errorf("no devices = %v", got)
	}
	monitor := inputDevice(2, "speakers.monitor", "Monitor of Speakers")
	monitor.MonitorOfSink = pulse.IndexOf(1)
	devs := []pulse.InputDevice{monitor, inputDevice(10, "mic", "Microphone"), inputDevice(11, "usb", "")}
	got := microphoneSources(devs, "")
	want := []devicechoice.DeviceChoice{{ID: "", Label: "Default"}, {ID: "mic", Label: "Microphone"}, {ID: "usb", Label: "usb"}}
	if !slices.Equal(got, want) {
		t.Errorf("= %v, want %v", got, want)
	}
}

// A headset microphone with nothing in its jack is not offered, unless
// it is the saved choice, which stays so the picker shows what is set.
func TestMicrophoneSourcesOfferAnUnpluggedSourceOnlyWhenSaved(t *testing.T) {
	devs := []pulse.InputDevice{inputDevice(10, "mic", "Microphone"), {Device: unplug(inputDevice(12, "headset", "Headset Microphone").Device)}}
	unsaved := []devicechoice.DeviceChoice{{ID: "", Label: "Default"}, {ID: "mic", Label: "Microphone"}}
	if got := microphoneSources(devs, ""); !slices.Equal(got, unsaved) {
		t.Errorf("nothing saved = %v, want %v", got, unsaved)
	}
	if got := microphoneSources(devs, "mic"); !slices.Equal(got, unsaved) {
		t.Errorf("another saved = %v, want %v", got, unsaved)
	}
	saved := append(slices.Clone(unsaved), devicechoice.DeviceChoice{ID: "headset", Label: "Headset Microphone"})
	if got := microphoneSources(devs, "headset"); !slices.Equal(got, saved) {
		t.Errorf("the unplugged one saved = %v, want %v", got, saved)
	}
}
