package capture_test

import (
	"errors"
	"fmt"
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/wltest"
)

// wlr-screencopy takes no claim, unlike the ext-image-copy sessions the
// claims of this package cover: a zwlr_screencopy_frame_v1 is one request per
// frame on the requesting client's connection, and the first copy of one is a
// plain copy the compositor serves at once, whatever else captures the output.
// So a second screencopy stream of an output has no wait for a change to sit
// through, and the tests here pin that rather than a shared capture.

// TestHeadlessTwoScreencopyStreamsOfOneStillOutput is the measurement the
// claim would come from: two regions of one output, a screencopy session each,
// neither of which may wait for the output to change.
func TestHeadlessTwoScreencopyStreamsOfOneStillOutput(t *testing.T) {
	wltest.Require(t)
	p := wltest.NewPainter(t)
	p.Layer(wltest.AnchorTop|wltest.AnchorBottom|wltest.AnchorLeft|wltest.AnchorRight, 0, 0, fillRed)
	p.Run()
	c := captureClient(t)
	out := c.Outputs()[0]
	regions := []image.Rectangle{image.Rect(10, 20, 110, 70), image.Rect(200, 100, 300, 150)}
	streams := make([]*capture.Stream, 0, len(regions))
	for i, r := range regions {
		s, err := capture.OpenRegionStream(out.Name, r, capture.CursorHidden)
		if err != nil {
			t.Fatalf("region %d: %v", i, err)
		}
		t.Cleanup(func() { _ = s.Close() })
		streams = append(streams, s)
	}
	// Nothing repaints the output from here on: the frame each stream's first
	// copy takes is the only one there is.
	for i, s := range streams {
		var frame capture.StreamFrame
		wltest.Eventually(t, fmt.Sprintf("stream %d's frame of a still output", i), func() error {
			if !s.Latest(&frame) {
				return errors.New("no frame yet")
			}
			return nil
		})
		if want := regions[i]; frame.Width != want.Dx() || frame.Height != want.Dy() {
			t.Fatalf("stream %d frames %dx%d, want the region's %dx%d", i, frame.Width, frame.Height, want.Dx(), want.Dy())
		}
	}
}

// TestHeadlessTwoScreencopySessionsOfOneRegion is the dmabuf half of the same
// measurement, on one target: two ScreencopySessions of a region both take
// their first frame of a still output, so neither is held back by the other,
// and the frame a session took is not the other's to read.
func TestHeadlessTwoScreencopySessionsOfOneRegion(t *testing.T) {
	wltest.Require(t)
	c := captureClient(t)
	if !c.HasDmabuf() {
		t.Skip("compositor offers no linux-dmabuf (CPU renderer)")
	}
	p := wltest.NewPainter(t)
	p.Layer(wltest.AnchorTop|wltest.AnchorBottom|wltest.AnchorLeft|wltest.AnchorRight, 0, 0, fillRed)
	p.Run()
	out := c.Outputs()[0]
	region := image.Rect(10, 20, 110, 70)
	format, err := c.DmabufRegionFormat(out, region, capture.CursorHidden)
	if errors.Is(err, capture.ErrUnsupported) {
		t.Skip("compositor offers no dmabuf screencopy target")
	}
	if err != nil {
		t.Fatal(err)
	}
	var sessions []capture.DmabufCapture
	var bufs []*capture.DmabufBuffer
	for i := range 2 {
		s, err := c.OpenRegionDmabufCapture(out, region, capture.CursorHidden)
		if err != nil {
			t.Fatalf("session %d: %v", i, err)
		}
		t.Cleanup(func() { _ = s.Close() })
		sessions = append(sessions, s)
		bufs = append(bufs, importUdmabuf(t, c, format))
	}
	// Each session copies its first frame at once: a session that waited for
	// the output to change would hang here, with nothing left to paint it.
	for i, s := range sessions {
		if _, err := s.Capture(bufs[i]); err != nil {
			t.Fatalf("session %d's first frame of a still output: %v", i, err)
		}
	}
}

// importUdmabuf imports a buffer of format, whose pixels the test owns,
// skipping when the machine cannot make or import one.
func importUdmabuf(t *testing.T, c *capture.Client, format capture.DmabufFormat) *capture.DmabufBuffer {
	t.Helper()
	stride := format.Width * 4
	fd, _ := newUdmabuf(t, (stride*format.Height+4095)&^4095)
	buf, err := c.ImportDmabuf(dmabuf.Buffer{
		Width: format.Width, Height: format.Height, Format: format.Fourcc,
		Planes: []dmabuf.Plane{{FD: fd, Stride: uint32(stride)}},
	})
	if errors.Is(err, capture.ErrDmabufRejected) {
		t.Skip("compositor cannot import udmabuf memory")
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(buf.Destroy)
	return buf
}
