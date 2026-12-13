package recorder

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/capture"
)

func TestTheRecordingCapturesTheCursorModeTheConfigSets(t *testing.T) {
	for _, mode := range []capture.CursorMode{capture.CursorPainted, capture.CursorHidden} {
		cfg := config.Defaults().Recorder
		cfg.Cursor = config.RecorderCursorOf(mode)
		cfg.OutputDirectory = "/v"
		if opts, err := BuildOptions(cfg, time.Unix(0, 0)); err != nil || opts.Cursor != mode {
			t.Errorf("a config of %v records with %v, %v", mode, opts.Cursor, err)
		}
	}
}
