package groups

import (
	"context"
	"encoding/json"

	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/mcp"
)

type AudioService interface {
	OutputVolume(context.Context) (float64, error)
	OutputMuted(context.Context) (bool, error)
	InputVolume(context.Context) (float64, error)
	InputMuted(context.Context) (bool, error)
	SetOutputVolume(context.Context, float64) (float64, error)
	AdjustOutputVolume(context.Context, float64) (float64, error)
	SetOutputMute(context.Context, bool) error
	ToggleOutputMute(context.Context) (bool, error)
	SetInputVolume(context.Context, float64) (float64, error)
	AdjustInputVolume(context.Context, float64) (float64, error)
	SetInputMute(context.Context, bool) error
	ToggleInputMute(context.Context) (bool, error)
	ListSinks(context.Context) ([]pulse.DeviceEntry, error)
	ListSources(context.Context) ([]pulse.DeviceEntry, error)
	GetDefaultSinkInfo(context.Context) (map[string]string, error)
	GetDefaultSourceInfo(context.Context) (map[string]string, error)
	DefaultSink(context.Context) (string, error)
	DefaultSource(context.Context) (string, error)
	SinkCount(context.Context) (uint32, error)
	SourceCount(context.Context) (uint32, error)
	SetDefaultSink(context.Context, uint32) error
	SetDefaultSource(context.Context, uint32) error
}

type AudioGroup struct {
	audio AudioService
}

func NewAudioGroup(a AudioService) *AudioGroup { return &AudioGroup{audio: a} }

func (g *AudioGroup) Name() string              { return "audio" }
func (g *AudioGroup) Resources() []mcp.Resource { return nil }

func (g *AudioGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "audio.status", Description: "Read default output and input volumes and device counts.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				outVol, err := g.audio.OutputVolume(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				outMuted, err := g.audio.OutputMuted(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				inVol, err := g.audio.InputVolume(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				inMuted, err := g.audio.InputMuted(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				sink, err := g.audio.DefaultSink(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				source, err := g.audio.DefaultSource(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				sinks, err := g.audio.SinkCount(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				sources, err := g.audio.SourceCount(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{
					"output_volume": outVol, "output_muted": outMuted, "default_sink": sink,
					"input_volume": inVol, "input_muted": inMuted, "default_source": source,
					"sink_count": sinks, "source_count": sources,
				}}, nil
			},
		},
		{
			Name: "audio.outputs", Description: "List audio outputs (sinks).",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				sinks, err := g.audio.ListSinks(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: sinks}, nil
			},
		},
		{
			Name: "audio.inputs", Description: "List audio inputs (sources).",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				inputs, err := g.audio.ListSources(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: inputs}, nil
			},
		},
		{
			Name: "audio.default_output", Description: "Describe the default output.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				info, err := g.audio.GetDefaultSinkInfo(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: info}, nil
			},
		},
		{
			Name: "audio.default_input", Description: "Describe the default input.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				info, err := g.audio.GetDefaultSourceInfo(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: info}, nil
			},
		},
		{
			Name: "audio.set_volume", Description: "Set output or input volume percentage.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"target": mcp.Str("output or input"), "percent": mcp.Int("0-100")}, "percent"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Target  string  `json:"target"`
					Percent float64 `json:"percent"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Target == "input" {
					v, err := g.audio.SetInputVolume(ctx, a.Percent)
					return mcp.Result{Data: map[string]any{"input_volume": v}}, err
				}
				v, err := g.audio.SetOutputVolume(ctx, a.Percent)
				return mcp.Result{Data: map[string]any{"output_volume": v}}, err
			},
		},
		{
			Name: "audio.adjust_volume", Description: "Adjust output or input volume by percentage points.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"target": mcp.Str("output or input"), "delta": mcp.Int("Percentage points")}, "delta"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Target string  `json:"target"`
					Delta  float64 `json:"delta"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Target == "input" {
					v, err := g.audio.AdjustInputVolume(ctx, a.Delta)
					return mcp.Result{Data: map[string]any{"input_volume": v}}, err
				}
				v, err := g.audio.AdjustOutputVolume(ctx, a.Delta)
				return mcp.Result{Data: map[string]any{"output_volume": v}}, err
			},
		},
		{
			Name: "audio.set_mute", Description: "Set output or input mute.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"target": mcp.Str("output or input"), "muted": mcp.Bool("Muted")}, "muted"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Target string `json:"target"`
					Muted  bool   `json:"muted"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Target == "input" {
					return mcp.Result{Data: map[string]any{"input_muted": a.Muted}}, g.audio.SetInputMute(ctx, a.Muted)
				}
				return mcp.Result{Data: map[string]any{"output_muted": a.Muted}}, g.audio.SetOutputMute(ctx, a.Muted)
			},
		},
		{
			Name: "audio.toggle_mute", Description: "Toggle output or input mute.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"target": mcp.Str("output or input")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Target string `json:"target"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				var muted bool
				var err error
				if a.Target == "input" {
					muted, err = g.audio.ToggleInputMute(ctx)
					if err != nil {
						return mcp.Result{}, err
					}
					return mcp.Result{Data: map[string]any{"input_muted": muted}}, nil
				}
				muted, err = g.audio.ToggleOutputMute(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"output_muted": muted}}, nil
			},
		},
		{
			Name: "audio.choose_output", Description: "Make a sink the default output by index.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"index": mcp.Int("Sink index")}, "index"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Index uint32 `json:"index"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.audio.SetDefaultSink(ctx, a.Index); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"default_sink_index": a.Index}}, nil
			},
		},
		{
			Name: "audio.choose_input", Description: "Make a source the default input by index.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"index": mcp.Int("Source index")}, "index"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Index uint32 `json:"index"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.audio.SetDefaultSource(ctx, a.Index); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"default_source_index": a.Index}}, nil
			},
		},
	}
}
