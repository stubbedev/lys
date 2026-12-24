package portal

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/pipewire/pwtest"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// firstOutput is the first output the test's compositor lists.
func firstOutput(t *testing.T) capture.Output {
	t.Helper()
	c, err := capture.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	outs := c.Outputs()
	if len(outs) == 0 || outs[0].Name == "" {
		t.Fatalf("outputs = %v", outs)
	}
	return outs[0]
}

// The real capture-to-PipeWire path, through shared memory, on a private
// headless sway and a private PipeWire daemon.
func TestHeadlessScreenStreams(t *testing.T) {
	swaytest.Start(t)
	pwtest.Start(t)
	output := firstOutput(t).Name
	streams := screenStreams{openDevice: openVulkanAllocator, now: time.Now}
	for _, target := range []sharepickeripc.Target{
		{Kind: sharepickeripc.TargetOutput, Name: output},
		{Kind: sharepickeripc.TargetRegion, Name: output, X: 10, Y: 20, Width: 200, Height: 100},
	} {
		s, err := streams.start(target, cursorEmbedded, defaultFPS)
		if err != nil {
			t.Fatalf("%s: %v", target.Payload(), err)
		}
		w, h := s.Size()
		if s.NodeID() == 0 || w <= 0 || h <= 0 {
			t.Errorf("%s: node %d size %dx%d", target.Payload(), s.NodeID(), w, h)
		}
		if target.Kind == sharepickeripc.TargetRegion && (w < 200 || h < 100) {
			t.Errorf("region streams %dx%d", w, h)
		}
		s.Close()
	}
	if _, err := streams.start(sharepickeripc.Target{Kind: sharepickeripc.TargetOutput, Name: "NOPE-1"}, cursorHidden, defaultFPS); err == nil {
		t.Error("a missing output streamed")
	}
	if _, err := streams.start(sharepickeripc.Target{Kind: sharepickeripc.TargetWindow, Name: "no-such-window"}, cursorHidden, defaultFPS); err == nil {
		t.Error("a missing window streamed")
	}
}
