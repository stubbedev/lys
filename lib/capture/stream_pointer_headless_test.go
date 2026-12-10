package capture

import (
	"errors"
	"fmt"
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/lib/wltest"
)

// headlessOutput is the test compositor's first output.
func headlessOutput(t *testing.T) Output {
	t.Helper()
	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	outs := c.Outputs()
	if len(outs) == 0 {
		t.Fatal("the compositor lists no output")
	}
	return outs[0]
}

// firstFrame waits for s's first frame.
func firstFrame(t *testing.T, s *Stream, what string) {
	t.Helper()
	wltest.Eventually(t, what, func() error {
		var f StreamFrame
		if !s.Latest(&f) {
			return errors.New("no frame yet")
		}
		return nil
	})
}

// The two streams of an output that ask for different pointers share its one
// capture, which carries none: the stream that shows the pointer follows it
// itself, each move of it counted for its consumer to send the frames again,
// and the stream that hides it follows nothing.
func TestHeadlessEachStreamOfAnOutputFollowsItsOwnPointer(t *testing.T) {
	wltest.Require(t)
	pointer, err := vinput.Dial("", vinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pointer.Close)
	out := headlessOutput(t)
	w, h := uint32(out.Width), uint32(out.Height)
	if err := errors.Join(pointer.MotionAbsolute(w/2, h/2, w, h), pointer.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	painted, err := OpenOutputStream(out.Name, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = painted.Close() })
	hidden, err := OpenOutputStream(out.Name, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hidden.Close() })
	if !painted.frames.shared() {
		t.Fatal("the compositor captures the output through screencopy, not a session the streams share")
	}
	if painted.streamCapture != hidden.streamCapture {
		t.Fatal("the streams of one output that asked for different pointers opened a capture each")
	}
	if painted.cursor == nil {
		t.Fatal("the stream that shows the pointer follows none over a seat that has one")
	}
	if hidden.cursor != nil || hidden.painter != nil {
		t.Fatal("the stream that hides the pointer follows it")
	}
	firstFrame(t, painted, "the output's first frame")
	for i := range 5 {
		before := painted.PointerMoves()
		x, y := uint32(40+i*9), uint32(30+i*7)
		if err := errors.Join(pointer.MotionAbsolute(x, y, w, h), pointer.Roundtrip()); err != nil {
			t.Fatal(err)
		}
		wltest.Eventually(t, fmt.Sprintf("move %d counted", i), func() error {
			if n := painted.PointerMoves(); n <= before {
				return fmt.Errorf("%d moves, was %d", n, before)
			}
			return nil
		})
	}
	if n := hidden.PointerMoves(); n != 0 {
		t.Fatalf("the stream that hides the pointer counted %d moves", n)
	}
	if err := painted.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-hidden.Done():
		t.Fatalf("closing the stream that shows the pointer ended the shared capture: %v", hidden.Err())
	default:
	}
}

// A region's screencopy frames are a request each, which needs no claim, so
// each stream of a region is a capture of its own: the compositor paints the
// pointer into the frames of the stream that asked for it and not into the
// other's, and closing one leaves the other running.
func TestHeadlessARegionsStreamsAreEachTheirOwnCapture(t *testing.T) {
	wltest.Require(t)
	out := headlessOutput(t)
	region := image.Rect(10, 20, 110, 70)
	painted, err := OpenRegionStream(out.Name, region, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = painted.Close() })
	hidden, err := OpenRegionStream(out.Name, region, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hidden.Close() })
	if painted.streamCapture == hidden.streamCapture {
		t.Fatal("two streams of one region share a capture, which paints one stream's pointer for both")
	}
	if painted.cursor != nil {
		t.Fatal("a region stream follows the pointer the compositor paints into its frames")
	}
	firstFrame(t, painted, "the painted region's first frame")
	firstFrame(t, hidden, "the hidden region's first frame")
	if err := painted.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-painted.Done():
	default:
		t.Fatal("a region stream's own capture runs on after the stream closed")
	}
	select {
	case <-hidden.Done():
		t.Fatalf("closing one region stream ended the other's capture: %v", hidden.Err())
	default:
	}
}
