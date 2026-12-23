package recorder

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/capture"
)

func TestTheRecordingCapturesTheCursorModeTheConfigSets(t *testing.T) {
	for shown, mode := range map[bool]capture.CursorMode{true: capture.CursorPainted, false: capture.CursorHidden} {
		cfg := config.Defaults().Recorder
		cfg.ShowCursor = shown
		cfg.OutputDirectory = "/v"
		if opts, err := BuildOptions(cfg, time.Unix(0, 0)); err != nil || opts.Cursor != mode {
			t.Errorf("show-cursor %v records with %v, %v", shown, opts.Cursor, err)
		}
	}
}
