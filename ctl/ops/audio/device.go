package audio

import (
	"context"
	"iter"
	"math"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/desktop/service/pulse"
)

// Sounding is a device, how loud it is, and whether it is muted.
type Sounding struct {
	Volume

	Name        string `json:"name"`
	Description string `json:"description"`
}

// Device is a sound device.
type Device struct {
	Sounding

	State   pulse.RunState `json:"state"`
	Port    string         `json:"port,omitempty"`
	Default bool           `json:"default"`
}

func soundingOf(d pulse.DeviceState) Sounding {
	return Sounding{Volume: volumeOf(d.Volume, d.Muted), Name: d.Name, Description: d.Description}
}

func deviceOf(d pulse.DeviceState) Device {
	return Device{Sounding: soundingOf(d), State: d.State, Port: d.Port, Default: d.Default}
}

func (d Device) isDefault() bool { return d.Default }

func volumeOf(percent float64, muted bool) Volume {
	return Volume{Volume: int(math.Round(percent)), Muted: muted}
}

var statusFields = op.Fields[Device]{
	{Label: "ctl-label-device", Value: func(d Device) op.Value { return op.Text(d.Description) }},
	{Label: "ctl-label-volume", Value: func(d Device) op.Value { return op.Percent(d.Volume.Volume) }},
	{Label: "ctl-label-muted", Value: func(d Device) op.Value { return op.YesNo(d.Muted) }},
	{Label: "ctl-label-state", Value: func(d Device) op.Value { return op.Text(d.State) }},
	{Label: "ctl-label-port", Value: func(d Device) op.Value { return op.Text(d.Port).In(op.Muted) }},
	{Label: "ctl-label-name", Value: func(d Device) op.Value { return op.Text(d.Name).In(op.Muted) }},
}

var listFields = op.Fields[Device]{
	{Label: "ctl-label-device", Value: func(d Device) op.Value { return op.Text(d.Description) }},
	{Label: "ctl-label-volume", Value: func(d Device) op.Value { return op.Percent(d.Volume.Volume) }},
	{Label: "ctl-label-muted", Value: func(d Device) op.Value { return op.YesNo(d.Muted) }},
	{Label: "ctl-label-name", Value: func(d Device) op.Value { return op.Text(d.Name).In(op.Muted) }},
}

func isCalled(d pulse.DeviceState, name string) bool {
	return d.Name == name || strings.EqualFold(d.Description, name)
}

// find is the device that goes by name, for "" the one in use.
func find(ctx context.Context, s sound, kind pulse.DeviceType, name string) (pulse.DeviceState, error) {
	devices, err := s.Devices(ctx, kind)
	if err != nil {
		return pulse.DeviceState{}, err
	}
	called, noDefault := deviceWords(kind)
	if name != "" {
		return named.One(called, devices, name, isCalled)
	}
	i := slices.IndexFunc(devices, pulse.DeviceState.IsDefault)
	if i < 0 {
		return pulse.DeviceState{}, locale.Fail(noDefault)
	}
	return devices[i], nil
}

// deviceWords is what the errors of finding a device of kind say.
func deviceWords(kind pulse.DeviceType) (called named.Kind, noDefault locale.Key) {
	if kind == pulse.DeviceInput {
		return named.Kind{NoneCalled: "audio-error-no-input", SeveralCalled: "audio-error-several-inputs"}, "audio-error-no-default-input"
	}
	return named.Kind{NoneCalled: "audio-error-no-output", SeveralCalled: "audio-error-several-outputs"}, "audio-error-no-default-output"
}

const deviceHelp locale.Key = "audio-param-device"

// devices completes a device of the side that is asked for.
func devices(on op.Service[sound], of *side) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, s sound) ([]pulse.DeviceState, error) {
		return s.Devices(ctx, of.kind())
	}, func(d pulse.DeviceState) op.Candidate {
		return op.Candidate{Value: d.Name, Help: locale.Verbatim(d.Description)}
	})
}

type statusParams struct {
	side

	Device string
}

func status(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, statusParams, Device]{
		Verb: "status", Effect: op.Read, Public: true,
		Summary: locale.Key("audio-status"),
		Params: func(p *statusParams) []op.Param {
			return []op.Param{p.param(), op.Flag("device", &p.Device, deviceHelp).Short('d').Completing(devices(on, &p.side))}
		},
		Run: func(ctx context.Context, s sound, p statusParams) (Device, error) {
			found, err := find(ctx, s, p.kind(), p.Device)
			return deviceOf(found), err
		},
		View: statusFields.Record,
	})
}

func list(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, side, []Device]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: locale.Key("audio-list"),
		Params:  func(p *side) []op.Param { return []op.Param{p.param()} },
		Run: func(ctx context.Context, s sound, p side) ([]Device, error) {
			states, err := s.Devices(ctx, p.kind())
			if err != nil {
				return nil, err
			}
			listed := make([]Device, len(states))
			for i, state := range states {
				listed[i] = deviceOf(state)
			}
			return listed, nil
		},
		View: listFields.Table(locale.Key("audio-list-empty"), Device.isDefault),
	})
}

type useParams struct {
	side

	Device string
}

// Chosen is the device that was chosen.
type Chosen struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (c Chosen) view() op.Document { return op.Answer(op.Text(c.Description).In(op.Active)) }

func use(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, useParams, Chosen]{
		Verb: "use", Effect: op.Write, Public: true,
		Summary:  locale.Key("audio-use"),
		Examples: []op.Example{{Args: `"HDMI Audio"`, Does: locale.Key("audio-use-example-1")}},
		Params: func(p *useParams) []op.Param {
			return []op.Param{op.Arg("device", &p.Device, deviceHelp).Completing(devices(on, &p.side)), p.param()}
		},
		Run: func(ctx context.Context, s sound, p useParams) (Chosen, error) {
			device, err := find(ctx, s, p.kind(), p.Device)
			if err != nil {
				return Chosen{}, err
			}
			return Chosen{Name: device.Name, Description: device.Description}, s.SetDefault(ctx, p.kind(), device.Name)
		},
		View: Chosen.view,
	})
}

// inUse is the device in use, nil when there is none.
func inUse(devices []pulse.DeviceState) *Sounding {
	i := slices.IndexFunc(devices, pulse.DeviceState.IsDefault)
	if i < 0 {
		return nil
	}
	now := soundingOf(devices[i])
	return &now
}

func (s *Sounding) view() op.Document {
	if s == nil {
		return op.Answer(op.Message(locale.Key("audio-none")).In(op.Muted))
	}
	return op.Answer(append([]op.Value{op.Text(s.Description)}, s.values()...)...)
}

func watch(on op.Service[sound]) op.Operation {
	return op.Watch(on, op.WatchSpec[sound, side, *Sounding]{
		Verb:    "watch",
		Summary: locale.Key("audio-watch"),
		Params:  func(p *side) []op.Param { return []op.Param{p.param()} },
		Run: func(ctx context.Context, s sound, p side) iter.Seq2[*Sounding, error] {
			return distinct.Of(s.Follow(ctx, p.kind()), inUse)
		},
		View: (*Sounding).view,
	})
}
