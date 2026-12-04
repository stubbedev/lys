package bar

import (
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
)

// microphoneSources lists the microphones a recorder picker whose saved
// choice is saved offers: the pickable sources, saved among them.
func microphoneSources(devs []pulse.InputDevice, saved string) []devicechoice.DeviceChoice {
	sources := make([]devicechoice.Source, 0, len(devs))
	for _, d := range devs {
		if d.Pickable(saved != "" && d.Name == saved) {
			sources = append(sources, devicechoice.Source{Name: d.Name, Description: d.Description, Monitor: d.IsMonitor()})
		}
	}
	return devicechoice.MicrophoneChoices(sources)
}

// recorderCameras lists the system's cameras; tests substitute it.
var recorderCameras = devicechoice.Cameras
