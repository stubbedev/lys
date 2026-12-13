package config

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/capture"
)

// output-format takes mp4 or mkv. WebM is gone with the VP9 encoder:
// a config still naming it is an error naming the key and the formats
// that remain, the default kept rather than a guess at what was meant.
func TestRecorderOutputFormatLoadsMP4AndMKVOnly(t *testing.T) {
	for raw, want := range map[string]RecorderFormat{"mp4": RecorderFormatMp4, "mkv": RecorderFormatMkv} {
		cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  recorder:\n    output-format: "+raw+"\n"))
		if err != nil || cfg.Recorder.OutputFormat != want {
			t.Errorf("output-format %s: %q, %v", raw, cfg.Recorder.OutputFormat, err)
		}
	}
	cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  recorder:\n    output-format: webm\n    framerate: 30\n"))
	var d Diagnostic
	const want = "unknown variant `webm`, expected `mp4` or `mkv`"
	if !errors.As(err, &d) || d.Field("Field") != "modules.recorder.output-format" || d.Field("Error") != want {
		t.Errorf("output-format webm: error %v, want %q", err, want)
	}
	if cfg.Recorder.OutputFormat != RecorderFormatMkv || cfg.Recorder.Framerate != 30 {
		t.Errorf("output-format webm: format %q framerate %d, want the default kept and the valid sibling applied", cfg.Recorder.OutputFormat, cfg.Recorder.Framerate)
	}
}

// show-cursor is the switch the user sets; the recorder reads the
// capture's cursor mode it stands for.
func TestShowCursorIsTheCapturesCursorMode(t *testing.T) {
	if got := Defaults().Recorder.Cursor.Mode(); got != capture.CursorPainted {
		t.Errorf("the default cursor mode is %v, want the pointer painted", got)
	}
	for raw, want := range map[string]capture.CursorMode{"true": capture.CursorPainted, "false": capture.CursorHidden} {
		cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  recorder:\n    show-cursor: "+raw+"\n"))
		if err != nil || cfg.Recorder.Cursor.Mode() != want {
			t.Errorf("show-cursor %s: %v, %v; want %v", raw, cfg.Recorder.Cursor.Mode(), err, want)
		}
	}
	_, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  recorder:\n    show-cursor: sometimes\n"))
	var d Diagnostic
	if !errors.As(err, &d) || d.Field("Field") != "modules.recorder.show-cursor" {
		t.Errorf("show-cursor sometimes: %v, want an error naming the key", err)
	}
	if m, ok := Field("modules.recorder.show-cursor"); !ok || m.Kind != FieldBool {
		t.Errorf("show-cursor is described as %+v, want a switch", m)
	}
	if v, err := DefaultValue("modules.recorder.show-cursor"); err != nil || v != true {
		t.Errorf("show-cursor's default reads %v, %v; want true", v, err)
	}
}
