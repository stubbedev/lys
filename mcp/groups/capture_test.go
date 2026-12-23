package groups

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

// fakeScreen is a shell whose user drags, picks and records what they are
// asked to, or that fails.
type fakeScreen struct {
	file    string
	failure error
	shot    screenshotipc.Shot
}

func (f *fakeScreen) Capture(_ context.Context, _ portaldialogs.Caller, shot screenshotipc.Shot) (string, error) {
	f.shot = shot
	return f.file, f.failure
}

func (f *fakeScreen) Read(_ context.Context, _ portaldialogs.Caller, kind config.ScreenReading) (string, error) {
	return "a " + string(kind), f.failure
}

func (f *fakeScreen) PickColorText(context.Context, portaldialogs.Caller, screenshotipc.Pick) (string, error) {
	return "#102030", f.failure
}

func (f *fakeScreen) Start(context.Context) (string, error) { return "/v/started.mp4", f.failure }

func (f *fakeScreen) Stop(context.Context) (string, error) { return "/v/stopped.mp4", f.failure }

func (f *fakeScreen) SaveReplay(context.Context) (string, error) { return "/v/replay.mp4", f.failure }
func (f *fakeScreen) Pause(context.Context) error                { return f.failure }
func (f *fakeScreen) Resume(context.Context) error               { return f.failure }
func (f *fakeScreen) StartReplay(context.Context) error          { return f.failure }
func (f *fakeScreen) StopReplay(context.Context) error           { return f.failure }

func (f *fakeScreen) call(t *testing.T, tool string) (mcp.Result, error) {
	t.Helper()
	return callTool(t, NewCaptureGroup(f, f), mcp.DefaultSettings(), nil, tool, "")
}

// answers is what each capture tool returns.
func answers(file string) map[string]map[string]any {
	return map[string]map[string]any{
		"capture.output":        {"path": file},
		"capture.region":        {"path": file},
		"capture.window":        {"path": file},
		"capture.ocr":           nil,
		"capture.qr":            nil,
		"capture.pick_color":    {"color": "#102030"},
		"capture.record_start":  {"path": "/v/started.mp4"},
		"capture.record_stop":   {"path": "/v/stopped.mp4"},
		"capture.record_pause":  {"recorder": "pause"},
		"capture.record_resume": {"recorder": "resume"},
		"capture.replay_start":  {"recorder": "replay_start"},
		"capture.replay_stop":   {"recorder": "replay_stop"},
		"capture.replay_save":   {"path": "/v/replay.mp4"},
	}
}

func TestCaptureToolsAnswerWithWhatTheyMade(t *testing.T) {
	png := []byte("a picture")
	screen := &fakeScreen{file: filepath.Join(t.TempDir(), "shot.png")}
	if err := os.WriteFile(screen.file, png, 0o600); err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{"capture.ocr": "a text", "capture.qr": "a qr"}
	modes := map[string]config.ScreenshotMode{"capture.output": config.ScreenshotOutput, "capture.region": config.ScreenshotRegion, "capture.window": config.ScreenshotWindow}
	for tool, want := range answers(screen.file) {
		screen.shot = screenshotipc.Shot{}
		got, err := screen.call(t, tool)
		if err != nil {
			t.Errorf("%s: %v", tool, err)
			continue
		}
		data, _ := got.Data.(map[string]any)
		if !maps.Equal(data, want) || got.Text != texts[tool] || screen.shot.Mode != modes[tool] {
			t.Errorf("%s of %+v answered %+v, want %v and the text %q", tool, screen.shot, got, want, texts[tool])
		}
		if modes[tool] != "" && !bytes.Equal(got.Blob, png) {
			t.Errorf("%s answered %q, want the picture", tool, got.Blob)
		}
	}
}

func TestACaptureTheUserCancelsIsNoFailure(t *testing.T) {
	for tool, answer := range answers("") {
		if _, asksNobody := answer["recorder"]; asksNobody {
			continue
		}
		got, err := (&fakeScreen{failure: dbusx.ErrCancelled}).call(t, tool)
		if data, _ := got.Data.(map[string]any); err != nil || data["cancelled"] != true || len(data) != 1 {
			t.Errorf("%s answered %+v, %v; want only that it was cancelled", tool, got, err)
		}
	}
}

func TestACaptureThatFailsIsAFailure(t *testing.T) {
	failure := errors.New("no outputs")
	for tool := range answers("") {
		if got, err := (&fakeScreen{failure: failure}).call(t, tool); !errors.Is(err, failure) || got.Data != nil {
			t.Errorf("%s answered %+v, %v; want %v", tool, got, err, failure)
		}
	}
}
