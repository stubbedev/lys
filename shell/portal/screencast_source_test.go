package portal

import (
	"testing"

	"github.com/stubbedev/lys/lib/capture"
)

func TestOnlyTheEmbeddedCursorModeHasTheCompositorPaintThePointer(t *testing.T) {
	for mode, want := range map[cursorMode]capture.CursorMode{
		cursorHidden:   capture.CursorHidden,
		cursorEmbedded: capture.CursorPainted,
		cursorMetadata: capture.CursorHidden,
	} {
		if got := mode.painted(); got != want {
			t.Errorf("cursor mode %d paints %v, want %v", mode, got, want)
		}
	}
}
