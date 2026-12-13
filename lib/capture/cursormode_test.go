package capture

import (
	"testing"

	"github.com/stubbedev/lys/lib/wlr"
)

func TestTheCursorModeAsksThePointerOnlyWhenPainted(t *testing.T) {
	if got := CursorPainted.sessionOptions(); got != wlr.ImageCopyCaptureManagerV1OptionsPaintCursors {
		t.Errorf("a painted cursor asks options %#x, want paint_cursors", got)
	}
	if got := CursorHidden.sessionOptions(); got != 0 {
		t.Errorf("a hidden cursor asks options %#x, want none", got)
	}
	if got := CursorPainted.screencopyOverlay(); got != 1 {
		t.Errorf("a painted cursor overlays %d, want 1", got)
	}
	if got := CursorHidden.screencopyOverlay(); got != 0 {
		t.Errorf("a hidden cursor overlays %d, want 0", got)
	}
}
