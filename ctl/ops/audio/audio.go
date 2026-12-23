// Package audio is the operations on sound: the volume, the mute, and
// the device in use.
package audio

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
)

// Noun is `lysctl audio`.
func Noun(c *dial.Connections) op.Noun { return noun(onAudio1(c)) }

func noun(on op.Service[sound]) op.Noun {
	return op.Noun{
		Name:    "audio",
		Area:    op.Media,
		Summary: "The volume, the mute and the sound device in use",
		Declare: func() []op.Operation { return []op.Operation{status(on), volume(on), mute(on), list(on), use(on)} },
	}
}

// Status is the device in use and how it is set.
type Status struct {
	Volume

	Name        string `json:"name"`
	Description string `json:"description"`
	State       string `json:"state"`
	Port        string `json:"port,omitempty"`
}

var statusFields = op.Fields[Status]{
	{Label: "Device", Value: func(s Status) op.Value { return op.Text(s.Description) }},
	{Label: "Volume", Value: func(s Status) op.Value { return op.Percent(s.Volume.Volume) }},
	{Label: "Muted", Value: func(s Status) op.Value { return op.YesNo(s.Muted) }},
	{Label: "State", Value: func(s Status) op.Value { return op.Text(s.State) }},
	{Label: "Port", Value: func(s Status) op.Value { return op.Text(s.Port).In(op.Muted) }},
	{Label: "Name", Value: func(s Status) op.Value { return op.Text(s.Name).In(op.Muted) }},
}

func status(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, side, Status]{
		Verb: "status", Effect: op.Read,
		Summary: "Show the device in use and how it is set",
		Params:  func(p *side) []op.Param { return []op.Param{p.param()} },
		Run:     func(ctx context.Context, s sound, p side) (Status, error) { return s.Current(ctx, p.direction()) },
		View:    statusFields.Record,
	})
}

// Volume is the volume in percent, and whether it is muted.
type Volume struct {
	Volume int  `json:"volume"`
	Muted  bool `json:"muted"`
}

func (v Volume) view() op.Document {
	return op.Answer(op.Percent(v.Volume), op.If(v.Muted, op.Text("muted").In(op.Warn)))
}

type volumeParams struct {
	side

	Level *op.Level
}

func volume(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, volumeParams, Volume]{
		Verb: "volume", Effect: op.Write,
		Summary: "Print or set the volume",
		Help:    "Without LEVEL the volume is printed. A mute stays as it is.",
		Examples: []op.Example{
			{Args: "50", Does: "set the output to 50%"},
			{Args: "+5", Does: "raise it by 5 points"},
			{Args: "-10 --input", Does: "lower the microphone by 10 points"},
		},
		Params: func(p *volumeParams) []op.Param {
			return []op.Param{
				op.OptionalArg("level", &p.Level, "The level from 0 to 100, or a step such as +5 or -10"),
				p.param(),
			}
		},
		Run: func(ctx context.Context, s sound, p volumeParams) (Volume, error) {
			return changeVolume(ctx, s, p.direction(), p.Level)
		},
		View: Volume.view,
	})
}

func changeVolume(ctx context.Context, s sound, d direction, level *op.Level) (Volume, error) {
	if level == nil {
		current, err := s.Current(ctx, d)
		return current.Volume, err
	}
	change := s.SetVolume
	if level.Relative {
		change = s.AdjustVolume
	}
	percent, err := change(ctx, d, level.Percent)
	if err != nil {
		return Volume{}, err
	}
	current, err := s.Current(ctx, d)
	return Volume{Volume: int(math.Round(percent)), Muted: current.Muted}, err
}

// Mute is whether the sound is muted.
type Mute struct {
	Muted bool `json:"muted"`
}

func (m Mute) view() op.Document {
	if m.Muted {
		return op.Answer(op.Text("muted").In(op.Warn))
	}
	return op.Answer(op.Text("unmuted"))
}

type muteParams struct {
	side

	State *op.Switch
}

func mute(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, muteParams, Mute]{
		Verb: "mute", Effect: op.Write,
		Summary: "Print or set the mute",
		Help:    "Without STATE the mute is printed.",
		Examples: []op.Example{
			{Args: "toggle", Does: "mute the output, or unmute it"},
			{Args: "on --input", Does: "mute the microphone"},
		},
		Params: func(p *muteParams) []op.Param {
			return []op.Param{op.OptionalArg("state", &p.State, "Mute, unmute, or switch between the two"), p.param()}
		},
		Run: func(ctx context.Context, s sound, p muteParams) (Mute, error) {
			return changeMute(ctx, s, p.direction(), p.State)
		},
		View: Mute.view,
	})
}

func changeMute(ctx context.Context, s sound, d direction, state *op.Switch) (Mute, error) {
	if state == nil {
		current, err := s.Current(ctx, d)
		return Mute{Muted: current.Muted}, err
	}
	if *state == op.Toggle {
		muted, err := s.ToggleMuted(ctx, d)
		return Mute{Muted: muted}, err
	}
	muted := *state == op.On
	return Mute{Muted: muted}, s.SetMuted(ctx, d, muted)
}

// Device is a sound device.
type Device struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Default     bool   `json:"default"`
}

func (d Device) isDefault() bool { return d.Default }

func (d Device) called(name string) bool {
	return d.Name == name || strings.EqualFold(d.Description, name)
}

var deviceFields = op.Fields[Device]{
	{Label: "Device", Value: func(d Device) op.Value { return op.Text(d.Description) }},
	{Label: "Name", Value: func(d Device) op.Value { return op.Text(d.Name).In(op.Muted) }},
}

func list(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, side, []Device]{
		Verb: "list", Effect: op.Read,
		Summary: "List the devices and mark the one in use",
		Params:  func(p *side) []op.Param { return []op.Param{p.param()} },
		Run: func(ctx context.Context, s sound, p side) ([]Device, error) {
			return s.Devices(ctx, p.direction())
		},
		View: deviceFields.Table("There are no devices.", Device.isDefault),
	})
}

type useParams struct {
	side

	Device string
}

func use(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, useParams, Device]{
		Verb: "use", Effect: op.Write,
		Summary:  "Choose the device to use",
		Examples: []op.Example{{Args: `"HDMI Audio"`, Does: "play through that device"}},
		Params: func(p *useParams) []op.Param {
			candidates := op.CompletingFrom(on, func(ctx context.Context, s sound) ([]op.Candidate, error) {
				return candidates(ctx, s, p.direction())
			})
			return []op.Param{
				op.Arg("device", &p.Device, "The name or the description of a device, as list shows them").Completing(candidates),
				p.param(),
			}
		},
		Run: func(ctx context.Context, s sound, p useParams) (Device, error) {
			return useDevice(ctx, s, p.direction(), p.Device)
		},
		View: func(d Device) op.Document { return op.Answer(op.Text(d.Description).In(op.Active)) },
	})
}

func useDevice(ctx context.Context, s sound, d direction, name string) (Device, error) {
	devices, err := s.Devices(ctx, d)
	if err != nil {
		return Device{}, err
	}
	var found []Device
	for _, device := range devices {
		if device.called(name) {
			found = append(found, device)
		}
	}
	switch len(found) {
	case 0:
		return Device{}, fmt.Errorf("no %s is called %q", d, name)
	case 1:
		chosen := Device{Name: found[0].Name, Description: found[0].Description, Default: true}
		return chosen, s.Use(ctx, d, chosen.Name)
	default:
		return Device{}, fmt.Errorf("%d %ss are called %q; name one of them by its name", len(found), d, name)
	}
}

func candidates(ctx context.Context, s sound, d direction) ([]op.Candidate, error) {
	devices, err := s.Devices(ctx, d)
	if err != nil {
		return nil, err
	}
	candidates := make([]op.Candidate, len(devices))
	for i, device := range devices {
		candidates[i] = op.Candidate{Value: device.Name, Help: device.Description}
	}
	return candidates, nil
}
