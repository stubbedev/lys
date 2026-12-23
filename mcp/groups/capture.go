package groups

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

type ScreenshotService interface {
	Capture(context.Context, portaldialogs.Caller, screenshotipc.Shot) (string, error)
	Read(context.Context, portaldialogs.Caller, config.ScreenReading) (string, error)
	PickColorText(context.Context, portaldialogs.Caller, screenshotipc.Pick) (string, error)
}

type RecorderService interface {
	Start(context.Context) (string, error)
	Stop(context.Context) (string, error)
	Pause(context.Context) error
	Resume(context.Context) error
	StartReplay(context.Context) error
	StopReplay(context.Context) error
	SaveReplay(context.Context) (string, error)
}

type CaptureGroup struct {
	shots    ScreenshotService
	recorder RecorderService
}

func NewCaptureGroup(shots ScreenshotService, recorder RecorderService) *CaptureGroup {
	return &CaptureGroup{shots: shots, recorder: recorder}
}

func (g *CaptureGroup) Name() string              { return "capture" }
func (g *CaptureGroup) Resources() []mcp.Resource { return nil }

// cancellable is call, whose user may close what it opens: that is a
// result, not a failure.
func cancellable(call func(context.Context, json.RawMessage) (mcp.Result, error)) func(context.Context, json.RawMessage) (mcp.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
		result, err := call(ctx, raw)
		if errors.Is(err, dbusx.ErrCancelled) {
			return mcp.Result{Data: map[string]any{"cancelled": true}}, nil
		}
		return result, err
	}
}

func (g *CaptureGroup) capture(name string, mode config.ScreenshotMode, desc string) mcp.Tool {
	return mcp.Tool{
		Name: name, Description: desc, Effect: op.Read,
		InputSchema: mcp.Schema(map[string]any{"target": mcp.Str("Output name or window id")}),
		Call: cancellable(func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
			var a struct {
				Target string `json:"target"`
			}
			if err := decodeInto(raw, &a); err != nil {
				return mcp.Result{}, err
			}
			path, err := g.shots.Capture(ctx, portaldialogs.Caller{}, screenshotipc.Shot{Mode: mode, Target: a.Target})
			if err != nil {
				return mcp.Result{}, err
			}
			data, err := os.ReadFile(path) //nolint:gosec // the file the shell saved
			if err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Data: map[string]any{"path": path}, Blob: data, MimeType: "image/png"}, nil
		}),
	}
}

func (g *CaptureGroup) read(name string, kind config.ScreenReading, desc string) mcp.Tool {
	return mcp.Tool{
		Name: name, Description: desc, Effect: op.Read,
		InputSchema: mcp.Schema(map[string]any{}),
		Call: cancellable(func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
			text, err := g.shots.Read(ctx, portaldialogs.Caller{}, kind)
			if err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Text: text, MimeType: "text/plain"}, nil
		}),
	}
}

// recordFile is a tool that answers with the file of a recording.
func recordFile(name, desc string, record func(context.Context) (string, error)) mcp.Tool {
	return mcp.Tool{
		Name: name, Description: desc, Effect: op.Write,
		InputSchema: mcp.Schema(map[string]any{}),
		Call: cancellable(func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
			path, err := record(ctx)
			if err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Data: map[string]any{"path": path}}, nil
		}),
	}
}

func record(name, action, desc string, do func(context.Context) error) mcp.Tool {
	return mcp.Tool{
		Name: name, Description: desc, Effect: op.Write,
		InputSchema: mcp.Schema(map[string]any{}),
		Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
			if err := do(ctx); err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Data: map[string]any{"recorder": action}}, nil
		},
	}
}

func (g *CaptureGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		g.capture("capture.output", config.ScreenshotOutput, "Capture an output screenshot as a PNG image."),
		g.capture("capture.region", config.ScreenshotRegion, "Capture a dragged region as a PNG image."),
		g.capture("capture.window", config.ScreenshotWindow, "Capture the active window as a PNG image."),
		g.read("capture.ocr", config.ScreenReadText, "OCR text from a dragged screen region."),
		g.read("capture.qr", config.ScreenReadQR, "Scan a QR code from a dragged screen region."),
		{
			Name: "capture.pick_color", Description: "Pick a screen colour and return its formatted value.",
			Effect:      op.Read,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: cancellable(func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				text, err := g.shots.PickColorText(ctx, portaldialogs.Caller{}, screenshotipc.Pick{NoLoupe: true})
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"color": text}}, nil
			}),
		},
		recordFile("capture.record_start", "Start screen recording once the user picked what to record, and return its file.", g.recorder.Start),
		recordFile("capture.record_stop", "Stop screen recording and return its finished file.", g.recorder.Stop),
		record("capture.record_pause", "pause", "Pause screen recording.", g.recorder.Pause),
		record("capture.record_resume", "resume", "Resume screen recording.", g.recorder.Resume),
		record("capture.replay_start", "replay_start", "Arm instant replay.", g.recorder.StartReplay),
		record("capture.replay_stop", "replay_stop", "Disarm instant replay.", g.recorder.StopReplay),
		recordFile("capture.replay_save", "Save the instant replay's last seconds to a file.", g.recorder.SaveReplay),
	}
}
