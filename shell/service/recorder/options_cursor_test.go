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
		if got := BuildOptions(cfg, time.Unix(0, 0)).Cursor; got != mode {
			t.Errorf("a config of %v records with %v", mode, got)
		}
	}
}
