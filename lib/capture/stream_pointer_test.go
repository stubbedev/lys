package capture

import "testing"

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
	frames := newTestFrames(width, height, FormatARGB8888)
	frames.paint(0, 0, 0)
	frames.publish()
	ptr := halfRedPointer(4, 4)
	at := Rect{X: 4, Y: 4, Width: 2, Height: 2}
	painted, plain := testStream(frames), testStream(frames)
	painted.Paint(ptr)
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
	painted.Paint(nil)
	ptr.state.X, ptr.state.Y = 4, 4
	if _, ok := painted.Read(a, &fa); !ok {
		t.Fatal("the stream read nothing after it stopped painting")
	}
	if len(fa.Damage) != 0 {
		t.Errorf("a stream that paints no pointer changed %v for the pointer's move", fa.Damage)
	}
}
