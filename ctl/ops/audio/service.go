package audio

import (
	"context"
	"fmt"
	"strconv"
	"strings"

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

func (s service) Devices(ctx context.Context, d direction) ([]Device, error) {
	list, current := s.audio.ListSinks, s.audio.DefaultSink
	if d == input {
		list, current = s.audio.ListSources, s.audio.DefaultSource
	}
	entries, err := list(ctx)
	if err != nil {
		return nil, err
	}
	inUse, err := current(ctx)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, len(entries))
	for i, entry := range entries {
		devices[i] = Device{Name: entry.Name, Description: entry.Description, Default: entry.Name == inUse}
	}
	return devices, nil
}

func (s service) Current(ctx context.Context, d direction) (Status, error) {
	read := s.audio.GetDefaultSinkInfo
	if d == input {
		read = s.audio.GetDefaultSourceInfo
	}
	info, err := read(ctx)
	if err != nil {
		return Status{}, err
	}
	volume, err := strconv.Atoi(info["volume"])
	if err != nil {
		return Status{}, fmt.Errorf("read the volume of %v: %w", info, err)
	}
	muted, err := strconv.ParseBool(info["muted"])
	if err != nil {
		return Status{}, fmt.Errorf("read the mute of %v: %w", info, err)
	}
	return Status{
		Name: info["name"], Description: info["description"],
		Volume: Volume{Volume: volume, Muted: muted},
		State:  strings.ToLower(info["state"]), Port: info["active_port"],
	}, nil
}

func (s service) SetVolume(ctx context.Context, d direction, percent float64) (float64, error) {
	if d == input {
		return s.audio.SetInputVolume(ctx, percent)
	}
	return s.audio.SetOutputVolume(ctx, percent)
}

func (s service) AdjustVolume(ctx context.Context, d direction, by float64) (float64, error) {
	if d == input {
		return s.audio.AdjustInputVolume(ctx, by)
	}
	return s.audio.AdjustOutputVolume(ctx, by)
}

func (s service) SetMuted(ctx context.Context, d direction, muted bool) error {
	if d == input {
		return s.audio.SetInputMute(ctx, muted)
	}
	return s.audio.SetOutputMute(ctx, muted)
}

func (s service) ToggleMuted(ctx context.Context, d direction) (bool, error) {
	if d == input {
		return s.audio.ToggleInputMute(ctx)
	}
	return s.audio.ToggleOutputMute(ctx)
}

func (s service) Use(ctx context.Context, d direction, name string) error {
	list, choose := s.audio.ListSinks, s.audio.SetDefaultSink
	if d == input {
		list, choose = s.audio.ListSources, s.audio.SetDefaultSource
	}
	entries, err := list(ctx)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name == name {
			return choose(ctx, entry.Index)
		}
	}
	return fmt.Errorf("the %s %s is gone", d, name)
}
