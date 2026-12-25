package capture

import (
	"strings"
	"testing"
)

// The pointer is each consumer's: the streams of one source read one capture's
// frames, and a stream that shows the pointer blends its own into its copy of
// them, where the other stream's copy holds the frame alone.

// testStream is a consumer of frames' capture: a Stream of it whose capture
// loop the test never runs, since the test publishes the frames itself.
func testStream(frames *testFrames) *Stream {
	sc := frames.sc
	sc.start.Do(func() {})
	return &Stream{streamCapture: sc}
}

// TestTwoStreamsOfOneCapturePaintTheirOwnPointer pins the two cursor modes of
// one source against each other: the pointer a stream paints is its own, and
// the stream that paints none gets the frames without it.
func TestTwoStreamsOfOneCapturePaintTheirOwnPointer(t *testing.T) {
	const width, height = 8, 8
	const stride = width * 4
	frames := newTestFrames(t, width, height, FormatARGB8888)
	frames.paint(0, 0, 0)
	frames.publish()
	ptr := halfRedPointer(4, 4)
	at := Rect{X: 4, Y: 4, Width: 2, Height: 2}
	painted, plain := testStream(frames), testStream(frames)
	painted.paint(ptr)
	a, b := make([]byte, stride*height), make([]byte, stride*height)
	var fa, fb StreamFrame

	n, ok := painted.Read(a, &fa)
	if !ok || n != len(a) {
		t.Fatalf("the painted stream copied %d bytes of the whole frame (%v)", n, ok)
	}
	if _, ok := plain.Read(b, &fb); !ok {
		t.Fatal("the stream that paints no pointer read no frame")
	}
	wantPixel(t, a, stride, FormatARGB8888, 4, 4, 0x80, 0, 0)
	wantPixel(t, b, stride, FormatARGB8888, 4, 4, 0, 0, 0)
	if !covered(fa.Damage, at) {
		t.Errorf("the painted stream changed %v, without the pointer's %v", fa.Damage, at)
	}

	// The pointer moves with no frame in between: the stream that paints it
	// copies the place it left and blends the place it holds, and the other
	// stream's copy, which has neither, keeps it as it was.
	ptr.state.X, ptr.state.Y = 1, 1
	if _, ok := painted.Read(a, &fa); !ok {
		t.Fatal("the painted stream read nothing of a still frame")
	}
	if !covered(fa.Damage, at) || !covered(fa.Damage, Rect{X: 1, Y: 1, Width: 2, Height: 2}) {
		t.Errorf("the pointer's move changed %v, without its old and new places", fa.Damage)
	}
	wantPixel(t, a, stride, FormatARGB8888, 4, 4, 0, 0, 0)
	wantPixel(t, a, stride, FormatARGB8888, 1, 1, 0x80, 0, 0)
	if _, ok := plain.Read(b, &fb); !ok {
		t.Fatal("the stream that paints no pointer read nothing of a still frame")
	}
	wantPixel(t, b, stride, FormatARGB8888, 1, 1, 0, 0, 0)
	if len(fb.Damage) != 0 {
		t.Errorf("the stream that paints no pointer changed %v over a still frame", fb.Damage)
	}

	// Painting none again takes the pointer out of what the stream's next
	// frame changes: a stream that paints no pointer has no pixels to send
	// for its move.
	painted.paint(nil)
	ptr.state.X, ptr.state.Y = 4, 4
	if _, ok := painted.Read(a, &fa); !ok {
		t.Fatal("the stream read nothing after it stopped painting")
	}
	if len(fa.Damage) != 0 {
		t.Errorf("a stream that paints no pointer changed %v for the pointer's move", fa.Damage)
	}
}

// A frame a stream copies out on its own carries the pointer the stream
// paints, blended into the copy: the capture's buffer, which the source's
// other streams read, keeps the frame alone, and so does the copy of a
// stream that paints none.
func TestAStreamsFrameCarriesItsOwnPointer(t *testing.T) {
	const width, height = 8, 8
	const stride = width * 4
	frames := newTestFrames(t, width, height, FormatARGB8888)
	frames.paint(0, 0, 0)
	frames.publish()
	painted, plain := testStream(frames), testStream(frames)
	painted.paint(halfRedPointer(4, 4))

	var fa, fb StreamFrame
	if !painted.Latest(&fa) || !plain.Latest(&fb) {
		t.Fatal("a stream of a published frame has none")
	}
	a, err := fa.Frame()
	if err != nil {
		t.Fatal(err)
	}
	b, err := fb.Frame()
	if err != nil {
		t.Fatal(err)
	}
	wantPixel(t, a.Data, stride, FormatARGB8888, 4, 4, 0x80, 0, 0)
	wantPixel(t, a.Data, stride, FormatARGB8888, 0, 0, 0, 0, 0)
	wantPixel(t, b.Data, stride, FormatARGB8888, 4, 4, 0, 0, 0)
	wantPixel(t, frames.sc.ring[0].mapped.Bytes(), stride, FormatARGB8888, 4, 4, 0, 0, 0)
}

// A fill of buffers from a stream's frames shows what the stream shows: the
// pointer the stream paints, and none for a stream that paints none.
func TestASharedFillPaintsItsStreamsPointer(t *testing.T) {
	const width, height = 8, 8
	const stride = width * 4
	frames := newTestFrames(t, width, height, FormatARGB8888)
	frames.paint(0, 0, 0)
	frames.publish()
	painted, plain := testStream(frames), testStream(frames)
	painted.paint(halfRedPointer(4, 4))

	a, b := make([]byte, stride*height), make([]byte, stride*height)
	if _, ok := NewSharedFill(painted).Fill(a); !ok {
		t.Fatal("the painted stream's fill had no frame")
	}
	if _, ok := NewSharedFill(plain).Fill(b); !ok {
		t.Fatal("the plain stream's fill had no frame")
	}
	wantPixel(t, a, stride, FormatARGB8888, 4, 4, 0x80, 0, 0)
	wantPixel(t, b, stride, FormatARGB8888, 4, 4, 0, 0, 0)
}

// A stream that shows the pointer follows it only once a consumer reads its
// frames, and one it cannot follow ends the stream with the reason: no frame
// read, Done closed, Err saying why. A stream that shows none reads its
// frames without following anything.
func TestAStreamFollowsItsPointerWhenItsFramesAreRead(t *testing.T) {
	const width, height = 4, 4
	frames := newTestFrames(t, width, height, FormatARGB8888)
	frames.paint(0, 0, 0)
	frames.publish()
	frames.sc.start.Do(func() {})
	frames.sc.source = streamSource{socket: t.TempDir() + "/no-compositor", kind: streamOutput, name: "HEADLESS-1"}

	plain := newStream(frames.sc)
	var f StreamFrame
	if !plain.Latest(&f) || plain.cursor != nil {
		t.Fatalf("a stream that shows no pointer read no frame, or followed a pointer: %v", plain.cursor)
	}

	painted := newStream(frames.sc)
	painted.showPointer = true
	select {
	case <-painted.Done():
		t.Fatal("a stream ended before anything read its frames")
	default:
	}
	if painted.Err() != nil {
		t.Fatalf("an unread stream reports %v", painted.Err())
	}
	if painted.Latest(&f) {
		t.Fatal("a stream read a frame without the pointer it shows")
	}
	select {
	case <-painted.Done():
	default:
		t.Fatal("a stream whose pointer cannot be followed did not end")
	}
	if err := painted.Err(); err == nil || !strings.Contains(err.Error(), "follow the pointer") {
		t.Fatalf("the stream ended with %v, want the pointer it could not follow", err)
	}
	dst := make([]byte, width*height*4)
	if _, ok := painted.Read(dst, &f); ok {
		t.Fatal("an ended stream read a frame")
	}
	if _, ok := NewSharedFill(painted).Fill(dst); ok {
		t.Fatal("an ended stream filled a buffer")
	}
	select {
	case <-plain.Done():
		t.Fatal("the pointer one stream could not follow ended another stream of the capture")
	default:
	}
}

// A consumer that asked is told of each frame the capture publishes, and of
// nothing once its stream left the capture; a stream of another capture is
// not told of this one's frames.
func TestAStreamsConsumerIsToldOfEachFrame(t *testing.T) {
	frames, other := newTestFrames(t, 4, 4, FormatARGB8888), newTestFrames(t, 4, 4, FormatARGB8888)
	told, elsewhere := newStream(frames.sc), newStream(other.sc)
	var n, m int
	NewSharedFill(told).Notify(func() { n++ })
	NewSharedFill(elsewhere).Notify(func() { m++ })
	for i := range 3 {
		frames.publish()
		if n != i+1 {
			t.Fatalf("%d frames told %d times", i+1, n)
		}
	}
	if m != 0 {
		t.Fatalf("a stream of another capture was told %d times of this one's frames", m)
	}
	told.unwatch()
	frames.publish()
	if n != 3 {
		t.Fatalf("a stream that left the capture was told of its frame: %d", n)
	}
}
