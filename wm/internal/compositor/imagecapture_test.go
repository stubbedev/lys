package compositor

import (
	"testing"

	"github.com/stubbedev/lys/wm/internal/output"
)

func TestAWindowIsSharedOnlyByACaptureOfItOrOfTheOutputItIsOn(t *testing.T) {
	o := &output.Output{}
	placed, unplaced := &window{output: o}, &window{}
	cases := []struct {
		name     string
		source   captureSource
		placed   bool
		unplaced bool
	}{
		{"the window itself", windowSource{placed}, true, false},
		{"its output", outputSource{o}, true, false},
		{"an output that went away", outputSource{nil}, false, false},
		{"the cast target", dynamicSource{}, false, false},
		{"a gone source", goneSource{}, false, false},
	}
	for _, tc := range cases {
		c := &Compositor{captureSessions: []*captureSession{{source: tc.source}}}
		if got := c.shared(placed); got != tc.placed {
			t.Errorf("%s: shared(placed) = %v, want %v", tc.name, got, tc.placed)
		}
		if got := c.shared(unplaced); got != tc.unplaced {
			t.Errorf("%s: shared(unplaced) = %v, want %v", tc.name, got, tc.unplaced)
		}
	}
}
