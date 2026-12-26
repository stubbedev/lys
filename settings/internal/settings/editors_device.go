package settings

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
)

// deviceOptions are devices as the options of a live closed choice,
// writing the picked one's id.
func deviceOptions(devices []devicechoice.DeviceChoice) []choice {
	out := make([]choice, len(devices))
	for i, d := range devices {
		out[i] = choice{value: d.ID, label: d.Label}
	}
	return out
}

// newDeviceChoice is a live closed choice of devices.
func newDeviceChoice(k *kit, s slot[string], devices []devicechoice.DeviceChoice) *choiceControl {
	return newChoiceControl(k, s, closedChoice{options: deviceOptions(devices), live: true})
}

// microphoneQueryTimeout bounds the audio daemon's listing of its inputs.
const microphoneQueryTimeout = 5 * time.Second

// microphoneChoices asks the audio daemon for its inputs
// (dev.stubbe.lys.Audio1), monitors dropped by their name; with
// no daemon the list is the default alone.
func microphoneChoices() []devicechoice.DeviceChoice {
	sources, err := audioDaemonSources()
	if err != nil {
		log.Printf("settings: the audio inputs beyond the default: %v", err)
	}
	return devicechoice.MicrophoneChoices(sources)
}

func audioDaemonSources() ([]devicechoice.Source, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), microphoneQueryTimeout)
	defer cancel()
	entries, err := pulse.NewClient(conn).Devices(ctx, pulse.DeviceInput)
	if err != nil {
		return nil, fmt.Errorf("list the audio inputs: %w", err)
	}
	sources := make([]devicechoice.Source, len(entries))
	for i, e := range entries {
		sources[i] = devicechoice.Source{Name: e.Name, Description: e.Description, Monitor: strings.HasSuffix(e.Name, ".monitor")}
	}
	return sources, nil
}

// webcamDevice is webcam_device_select: automatic alone at first, the
// cameras once their probe off the loop lands, or why they could not be
// listed beside automatic.
var webcamDevice = withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
	c := newDeviceChoice(k, slotOf[string](s), devicechoice.NoCameras())
	async(k, func() cameraListing {
		devices, err := k.cameraChoices()
		return cameraListing{devices: devices, err: err}
	}, func(l cameraListing) {
		if l.err != nil {
			problem := k.inlineState()
			problem.Result(locale.T().Get("settings-cameras-not-listed"), l.err)
			c.root.Append(problem.widget(), false)
			return
		}
		c.setOptions(deviceOptions(l.devices))
	})
	return c
})

// cameraListing is one probe of the cameras: the choices, or why there
// are none.
type cameraListing struct {
	devices []devicechoice.DeviceChoice
	err     error
}

// microphoneDevice is microphone_device_select: the default alone at
// first, the daemon's sources once they arrive, the picked one's live level
// beside it.
var microphoneDevice = withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
	return newLevelledDevice(k, slotOf[string](s), microphoneTarget, func(s slot[string]) control {
		c := newDeviceChoice(k, s, devicechoice.MicrophoneChoices(nil))
		async(k, k.microphoneChoices, func(devices []devicechoice.DeviceChoice) { c.setOptions(deviceOptions(devices)) })
		return c
	})
})
