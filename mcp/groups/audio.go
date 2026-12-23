package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/mcp"
)

// AudioService is Audio1 as the tools use it; "" is the default device.
type AudioService interface {
	Devices(context.Context, pulse.DeviceType) ([]pulse.DeviceState, error)
	SetVolume(ctx context.Context, t pulse.DeviceType, device string, percent float64) (float64, error)
	AdjustVolume(ctx context.Context, t pulse.DeviceType, device string, by float64) (float64, error)
	SetMuted(ctx context.Context, t pulse.DeviceType, device string, muted bool) error
	ToggleMuted(ctx context.Context, t pulse.DeviceType, device string) (bool, error)
	SetDefault(ctx context.Context, t pulse.DeviceType, device string) error
}

type AudioGroup struct {
	audio AudioService
}

func NewAudioGroup(a AudioService) *AudioGroup { return &AudioGroup{audio: a} }

func (g *AudioGroup) Name() string              { return "audio" }
func (g *AudioGroup) Resources() []mcp.Resource { return nil }

type audioStatus struct {
	// DefaultOutput and DefaultInput are null when there is none.
	DefaultOutput *pulse.DeviceState `json:"default_output"`
	DefaultInput  *pulse.DeviceState `json:"default_input"`
	OutputCount   int                `json:"output_count"`
	InputCount    int                `json:"input_count"`
}

func defaultOf(devices []pulse.DeviceState) *pulse.DeviceState {
	i := slices.IndexFunc(devices, pulse.DeviceState.IsDefault)
	if i < 0 {
		return nil
	}
	return &devices[i]
}

func (g *AudioGroup) status(ctx context.Context) (audioStatus, error) {
	outputs, err := g.audio.Devices(ctx, pulse.DeviceOutput)
	if err != nil {
		return audioStatus{}, err
	}
	inputs, err := g.audio.Devices(ctx, pulse.DeviceInput)
	if err != nil {
		return audioStatus{}, err
	}
	return audioStatus{DefaultOutput: defaultOf(outputs), DefaultInput: defaultOf(inputs), OutputCount: len(outputs), InputCount: len(inputs)}, nil
}

// audioTarget is the device a tool changes: the default output unless it
// says otherwise.
type audioTarget struct {
	Target string `json:"target"`
	Device string `json:"device"`
}

func (a audioTarget) kind() (pulse.DeviceType, error) {
	switch kind := pulse.DeviceType(a.Target); kind {
	case "":
		return pulse.DeviceOutput, nil
	case pulse.DeviceOutput, pulse.DeviceInput:
		return kind, nil
	}
	return "", fmt.Errorf("target is %q, want %s or %s", a.Target, pulse.DeviceOutput, pulse.DeviceInput)
}

func audioTargetSchema(extra map[string]any, required ...string) map[string]any {
	extra["target"] = mcp.Str("output or input; output when empty")
	extra["device"] = mcp.Str("Device name; the default device when empty")
	return mcp.Schema(extra, required...)
}

func (g *AudioGroup) listTool(name, description string, kind pulse.DeviceType) mcp.Tool {
	return mcp.Tool{
		Name: name, Description: description, Effect: mcp.EffectRead, InputSchema: mcp.Schema(map[string]any{}),
		Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
			devices, err := g.audio.Devices(ctx, kind)
			return mcp.Result{Data: devices}, err
		},
	}
}

func (g *AudioGroup) defaultTool(name, description string, kind pulse.DeviceType) mcp.Tool {
	return mcp.Tool{
		Name: name, Description: description, Effect: mcp.EffectRead, InputSchema: mcp.Schema(map[string]any{}),
		Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
			devices, err := g.audio.Devices(ctx, kind)
			if err != nil {
				return mcp.Result{}, err
			}
			device := defaultOf(devices)
			if device == nil {
				return mcp.Result{}, fmt.Errorf("there is no default %s", kind)
			}
			return mcp.Result{Data: device}, nil
		},
	}
}

func (g *AudioGroup) chooseTool(name, description string, kind pulse.DeviceType) mcp.Tool {
	return mcp.Tool{
		Name: name, Description: description, Effect: mcp.EffectWrite,
		InputSchema: mcp.Schema(map[string]any{"device": mcp.Str("Device name")}, "device"),
		Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
			a, err := decode[struct {
				Device string `json:"device"`
			}](raw)
			if err != nil {
				return mcp.Result{}, err
			}
			if a.Device == "" {
				return mcp.Result{}, errors.New("device is required")
			}
			return mcp.Result{Data: map[string]any{"device": a.Device}}, g.audio.SetDefault(ctx, kind, a.Device)
		},
	}
}

func (g *AudioGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "audio.status", Description: "Read the default output and input, and how many there are.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				status, err := g.status(ctx)
				return mcp.Result{Data: status}, err
			},
		},
		g.listTool("audio.outputs", "List audio outputs with their volume and mute.", pulse.DeviceOutput),
		g.listTool("audio.inputs", "List audio inputs with their volume and mute.", pulse.DeviceInput),
		g.defaultTool("audio.default_output", "Describe the default output.", pulse.DeviceOutput),
		g.defaultTool("audio.default_input", "Describe the default input.", pulse.DeviceInput),
		{
			Name: "audio.set_volume", Description: "Set output or input volume percentage.",
			Effect:      mcp.EffectWrite,
			InputSchema: audioTargetSchema(map[string]any{"percent": mcp.Int("0-100")}, "percent"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				a, err := decode[struct {
					audioTarget
					Percent float64 `json:"percent"`
				}](raw)
				if err != nil {
					return mcp.Result{}, err
				}
				kind, err := a.kind()
				if err != nil {
					return mcp.Result{}, err
				}
				volume, err := g.audio.SetVolume(ctx, kind, a.Device, a.Percent)
				return mcp.Result{Data: map[string]any{"volume": volume}}, err
			},
		},
		{
			Name: "audio.adjust_volume", Description: "Adjust output or input volume by percentage points.",
			Effect:      mcp.EffectWrite,
			InputSchema: audioTargetSchema(map[string]any{"delta": mcp.Int("Percentage points")}, "delta"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				a, err := decode[struct {
					audioTarget
					Delta float64 `json:"delta"`
				}](raw)
				if err != nil {
					return mcp.Result{}, err
				}
				kind, err := a.kind()
				if err != nil {
					return mcp.Result{}, err
				}
				volume, err := g.audio.AdjustVolume(ctx, kind, a.Device, a.Delta)
				return mcp.Result{Data: map[string]any{"volume": volume}}, err
			},
		},
		{
			Name: "audio.set_mute", Description: "Set output or input mute.",
			Effect:      mcp.EffectWrite,
			InputSchema: audioTargetSchema(map[string]any{"muted": mcp.Bool("Muted")}, "muted"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				a, err := decode[struct {
					audioTarget
					Muted bool `json:"muted"`
				}](raw)
				if err != nil {
					return mcp.Result{}, err
				}
				kind, err := a.kind()
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"muted": a.Muted}}, g.audio.SetMuted(ctx, kind, a.Device, a.Muted)
			},
		},
		{
			Name: "audio.toggle_mute", Description: "Toggle output or input mute.",
			Effect:      mcp.EffectWrite,
			InputSchema: audioTargetSchema(map[string]any{}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				a, err := decode[audioTarget](raw)
				if err != nil {
					return mcp.Result{}, err
				}
				kind, err := a.kind()
				if err != nil {
					return mcp.Result{}, err
				}
				muted, err := g.audio.ToggleMuted(ctx, kind, a.Device)
				return mcp.Result{Data: map[string]any{"muted": muted}}, err
			},
		},
		g.chooseTool("audio.choose_output", "Make a device the default output.", pulse.DeviceOutput),
		g.chooseTool("audio.choose_input", "Make a device the default input.", pulse.DeviceInput),
	}
}
