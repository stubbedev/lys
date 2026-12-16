package groups

import (
	"context"
	"encoding/json"
	"os"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/portaldialogs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/recorder"
	"github.com/stubbedev/lys/shell/shell/screenshot"
)

type CaptureService interface {
	Capture(context.Context, string, string) (string, error)
	Read(context.Context, string) (string, error)
	PickColor(context.Context) (string, bool, error)
	Record(context.Context, string) error
	ReplaySave(context.Context) (string, error)
}

type CaptureGroup struct {
	svc CaptureService
}

func NewCaptureGroup(svc CaptureService) *CaptureGroup { return &CaptureGroup{svc: svc} }

func (g *CaptureGroup) Name() string              { return "capture" }
func (g *CaptureGroup) Resources() []mcp.Resource { return nil }

func (g *CaptureGroup) Tools() []mcp.Tool {
	captureTool := func(name, mode, desc string) mcp.Tool {
		return mcp.Tool{
			Name: name, Description: desc, Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"target": mcp.Str("Output name or window id")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Target string `json:"target"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				path, err := g.svc.Capture(ctx, mode, a.Target)
				if err != nil {
					return mcp.Result{}, err
				}
				if path == "" {
					return mcp.Result{Data: map[string]any{"cancelled": true}}, nil
				}
				data, err := os.ReadFile(path) //nolint:gosec
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"path": path}, Image: data, ImageMime: "image/png"}, nil
			},
		}
	}
	recordTool := func(name, action, desc string) mcp.Tool {
		return mcp.Tool{
			Name: name, Description: desc, Effect: mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := g.svc.Record(ctx, action); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"recorder": action}}, nil
			},
		}
	}
	readTool := func(name, kind, desc string) mcp.Tool {
		return mcp.Tool{
			Name: name, Description: desc, Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				text, err := g.svc.Read(ctx, kind)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Text: text, MimeType: "text/plain"}, nil
			},
		}
	}
	return []mcp.Tool{
		captureTool("capture.output", "output", "Capture an output screenshot as a PNG image."),
		captureTool("capture.region", "region", "Capture a dragged region as a PNG image."),
		captureTool("capture.window", "window", "Capture the active window as a PNG image."),
		readTool("capture.ocr", "text", "OCR text from a dragged screen region."),
		readTool("capture.qr", "qr", "Scan a QR code from a dragged screen region."),
		{
			Name: "capture.pick_color", Description: "Pick a screen colour and return its formatted value.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				text, picked, err := g.svc.PickColor(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"picked": picked, "color": text}}, nil
			},
		},
		recordTool("capture.record_start", "start", "Start screen recording."),
		recordTool("capture.record_stop", "stop", "Stop screen recording."),
		recordTool("capture.record_pause", "pause", "Pause screen recording."),
		recordTool("capture.record_resume", "resume", "Resume screen recording."),
		recordTool("capture.replay_start", "replay_start", "Arm instant replay."),
		recordTool("capture.replay_stop", "replay_stop", "Disarm instant replay."),
		{
			Name: "capture.replay_save", Description: "Save the instant replay's last seconds to a file.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				path, err := g.svc.ReplaySave(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"path": path}}, nil
			},
		},
	}
}

type RealCapture struct {
	conn   *dbus.Conn
	shot   *screenshot.Client
	recObj dbus.BusObject
}

func NewRealCapture(conn *dbus.Conn) *RealCapture {
	r := &RealCapture{conn: conn}
	if conn != nil {
		r.shot = screenshot.NewClient(conn)
		r.recObj = conn.Object(recorder.ServiceName, recorder.ServicePath)
	}
	return r
}

func (r *RealCapture) Capture(ctx context.Context, mode, target string) (string, error) {
	m, err := config.ParseScreenshotMode(mode)
	if err != nil {
		return "", err
	}
	return r.shot.Capture(ctx, portaldialogs.Caller{}, m, target)
}

func (r *RealCapture) Read(ctx context.Context, kind string) (string, error) {
	k, err := config.ParseScreenReading(kind)
	if err != nil {
		return "", err
	}
	return r.shot.Read(ctx, portaldialogs.Caller{}, k)
}

func (r *RealCapture) PickColor(ctx context.Context) (string, bool, error) {
	return r.shot.PickColorText(ctx, portaldialogs.Caller{}, "", true, false)
}

func (r *RealCapture) Record(ctx context.Context, action string) error {
	method := map[string]string{
		"start": "Start", "stop": "Stop", "toggle": "Toggle", "pause": "Pause",
		"resume": "Resume", "replay_start": "ReplayStart", "replay_stop": "ReplayStop",
	}[action]
	if method == "" {
		return mcp.Unknown("recorder action", action)
	}
	return r.recObj.CallWithContext(ctx, recorder.ServiceName+"."+method, 0).Err
}

func (r *RealCapture) ReplaySave(ctx context.Context) (string, error) {
	var path string
	err := r.recObj.CallWithContext(ctx, recorder.ServiceName+".ReplaySave", 0).Store(&path)
	return path, err
}
