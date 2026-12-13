package capture

import (
	"errors"
	"fmt"
	"image"
	"sync/atomic"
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
	painted, err := OpenOutputStream(out.Name, CursorPainted)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = painted.Close() })
	hidden, err := OpenOutputStream(out.Name, CursorHidden)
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
	firstFrame(t, painted, "the output's first frame")
	firstFrame(t, hidden, "the output's first frame, read by the stream that hides the pointer")
	if painted.cursor == nil {
		t.Fatal("the stream that shows the pointer follows none over a seat that has one")
	}
	if hidden.cursor != nil || hidden.painter != nil {
		t.Fatal("the stream that hides the pointer follows it")
	}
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

// A stream that shows the pointer follows it only from the first frame a
// consumer reads: one whose frames nobody reads — the shared-memory side of a
// share whose consumer took zero-copy GPU buffers — opens no cursor session and
// counts no move. From the first fill of a buffer on, each move is counted and
// told to the consumer filling buffers, which sends a frame for it.
func TestHeadlessAStreamFollowsThePointerFromItsFirstReadFrame(t *testing.T) {
	wltest.Require(t)
	pointer, err := vinput.Dial("", vinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pointer.Close)
	out := headlessOutput(t)
	w, h := uint32(out.Width), uint32(out.Height)
	move := func(x, y uint32) {
		t.Helper()
		if err := errors.Join(pointer.MotionAbsolute(x, y, w, h), pointer.Roundtrip()); err != nil {
			t.Fatal(err)
		}
	}
	move(w/2, h/2)
	s, err := OpenOutputStream(out.Name, CursorPainted)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if !s.frames.shared() {
		t.Fatal("the compositor captures the output through screencopy, not a session the streams share")
	}
	for i := range 5 {
		move(uint32(30+i*11), uint32(40+i*7))
	}
	if s.cursor != nil || s.PointerMoves() != 0 {
		t.Fatalf("a stream nobody read followed the pointer: cursor %v, %d moves", s.cursor, s.PointerMoves())
	}

	fill := NewSharedFill(s)
	var told atomic.Int64
	fill.Notify(func() { told.Add(1) })
	fill.Start()
	info := s.Info()
	dst := make([]byte, info.Stride*info.Height)
	wltest.Eventually(t, "the first buffer filled", func() error {
		if _, ok := fill.Fill(dst); !ok {
			return errors.New("no frame yet")
		}
		return nil
	})
	if s.cursor == nil {
		t.Fatal("the stream follows no pointer once a buffer is filled from it")
	}
	for i := range 5 {
		moves, before := s.PointerMoves(), told.Load()
		move(uint32(60+i*9), uint32(50+i*5))
		wltest.Eventually(t, fmt.Sprintf("move %d counted and told", i), func() error {
			if s.PointerMoves() <= moves || told.Load() <= before {
				return fmt.Errorf("%d moves, was %d; told %d times, was %d", s.PointerMoves(), moves, told.Load(), before)
			}
			return nil
		})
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
	painted, err := OpenRegionStream(out.Name, region, CursorPainted)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = painted.Close() })
	hidden, err := OpenRegionStream(out.Name, region, CursorHidden)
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
