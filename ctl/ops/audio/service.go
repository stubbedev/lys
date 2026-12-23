package audio

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/pulse"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// sound is what the operations need of the audio service. Everything but
// Devices is about the device in use.
type sound interface {
	Devices(context.Context, direction) ([]Device, error)
	Current(context.Context, direction) (Status, error)
	SetVolume(ctx context.Context, d direction, percent float64) (float64, error)
	AdjustVolume(ctx context.Context, d direction, by float64) (float64, error)
	SetMuted(ctx context.Context, d direction, muted bool) error
	ToggleMuted(context.Context, direction) (bool, error)
	Use(ctx context.Context, d direction, name string) error
}

func onAudio1(c *dial.Connections) op.Service[sound] {
	return dial.Session(c, dial.Identity{Name: "the audio service", Provider: "lys-shell"},
		func(conn *dbus.Conn) sound { return service{pulse.NewClient(conn)} })
}

// service is the audio service over Audio1.
type service struct{ audio *pulse.Client }

func (d direction) devices() pulse.DeviceType {
	if d == input {
		return pulse.DeviceInput
	}
	return pulse.DeviceOutput
}

func (s service) Devices(ctx context.Context, d direction) ([]Device, error) {
	listed, err := s.audio.Devices(ctx, d.devices())
	if err != nil {
		return nil, err
	}
	devices := make([]Device, len(listed))
	for i, device := range listed {
		devices[i] = Device{Name: device.Name, Description: device.Description, Default: device.Default}
	}
	return devices, nil
}

func (s service) Current(ctx context.Context, d direction) (Status, error) {
	listed, err := s.audio.Devices(ctx, d.devices())
	if err != nil {
		return Status{}, err
	}
	i := slices.IndexFunc(listed, pulse.DeviceState.IsDefault)
	if i < 0 {
		return Status{}, fmt.Errorf("there is no default %s", d)
	}
	device := listed[i]
	return Status{
		Name: device.Name, Description: device.Description, State: string(device.State), Port: device.Port,
		Volume: Volume{Volume: int(math.Round(device.Volume)), Muted: device.Muted},
	}, nil
}

func (s service) SetVolume(ctx context.Context, d direction, percent float64) (float64, error) {
	return s.audio.SetVolume(ctx, d.devices(), "", percent)
}

func (s service) AdjustVolume(ctx context.Context, d direction, by float64) (float64, error) {
	return s.audio.AdjustVolume(ctx, d.devices(), "", by)
}

func (s service) SetMuted(ctx context.Context, d direction, muted bool) error {
	return s.audio.SetMuted(ctx, d.devices(), "", muted)
}

func (s service) ToggleMuted(ctx context.Context, d direction) (bool, error) {
	return s.audio.ToggleMuted(ctx, d.devices(), "")
}

func (s service) Use(ctx context.Context, d direction, name string) error {
	return s.audio.SetDefault(ctx, d.devices(), name)
}
