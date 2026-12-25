package capture

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
)

// copyKinds is what the fake's screencopy copies were so far.
func (f *fakeCompositor) copyKindsNow() []uint16 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.copyKinds)
}

// latestSeq polls s until it published a frame numbered at least seq.
func latestSeq(t *testing.T, s *Stream, seq uint64) StreamFrame {
	t.Helper()
	var got StreamFrame
	waittest.Until(t, func() bool { return s.Latest(&got) && got.Seq >= seq }, fmt.Sprintf("frame %d published", seq))
	return got
}

// A region stream of a still output copies its first frame at once and
// then asks for the next one only once the output changes, which a still
// output never does: one frame, one copy waiting. A changing output's
// frames keep coming, each waiting for its change.
func TestARegionStreamCopiesOnlyWhatChanges(t *testing.T) {
	region := image.Rect(10, 20, 110, 70)
	for _, still := range []bool{true, false} {
		t.Run(fmt.Sprintf("still %v", still), func(t *testing.T) {
			f := startFakeCompositor(t)
			f.mu.Lock()
			f.still = still
			f.mu.Unlock()
			s, err := OpenRegionStream("FAKE-1", region, CursorHidden)
			if err != nil {
				t.Fatal(err)
			}
			if f.copyKindsNow() != nil {
				t.Errorf("opening the stream copied %v, want nothing before the first read", f.copyKindsNow())
			}
			if info := s.Info(); info.Width != 100 || info.Height != 50 || info.Stride != 400 {
				t.Errorf("the region stream's geometry %+v", info)
			}
			if !still {
				latestSeq(t, s, 3)
				kinds := f.copyKindsNow()
				if kinds[0] != 0 || slices.ContainsFunc(kinds[1:], func(k uint16) bool { return k != 2 }) {
					t.Errorf("copies %v, want a copy then copy_with_damage only", kinds)
				}
			} else {
				first := latestSeq(t, s, 0)
				if first.Width != 100 || first.Height != 50 {
					t.Errorf("the first frame is %dx%d", first.Width, first.Height)
				}
				waittest.Until(t, func() bool { return len(f.copyKindsNow()) == 2 }, "the second copy asked for")
				if kinds := f.copyKindsNow(); !slices.Equal(kinds, []uint16{0, 2}) {
					t.Errorf("copies %v, want the first at once and the next waiting for a change", kinds)
				}
				var got StreamFrame
				if !s.Latest(&got) || got.Seq != 0 {
					t.Errorf("a still output published frame %d", got.Seq)
				}
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A session whose frame was destroyed mid-capture is reopened, so the next
// frame of a still source is its first and copied at once rather than
// waiting for damage the source will never send.
func TestAnInterruptedSessionFrameDoesNotWaitForDamageOnAStillSource(t *testing.T) {
	startFakeCompositor(t)
	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	tops, err := c.Toplevels()
	if err != nil || len(tops) != 1 {
		t.Fatalf("toplevels %v, %v", tops, err)
	}
	s, err := c.sessionFrames(tops[0])
	if err != nil {
		t.Fatal(err)
	}
	p := s.first
	buf, err := newShmBuffer(c.shm, p.width, p.height, p.stride, p.format)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.release()
	quit := atomic.Bool{}
	quit.Store(true)
	if _, err := s.next(frameWait{client: c, quit: &quit}, buf, &frameState{}); !errors.Is(err, errInterrupted) {
		t.Fatalf("the interrupted frame = %v, want errInterrupted", err)
	}
	done := make(chan error, 1)
	var got frameState
	go func() {
		_, err := s.next(frameWait{client: c}, buf, &got)
		done <- err
	}()
	if err := waittest.For(t, done, "the next frame of the still source"); err != nil {
		t.Fatalf("the next frame = %v, want it copied at once", err)
	}
	if !got.ready {
		t.Fatal("the next frame is not ready")
	}
}

// A screencopy stream whose copy was destroyed mid-capture takes its next
// frame at once, rather than waiting for damage on a still output.
func TestAnInterruptedScreencopyDoesNotWaitForDamageOnAStillOutput(t *testing.T) {
	f := startFakeCompositor(t)
	f.mu.Lock()
	f.still = true
	f.mu.Unlock()
	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	o, ok := c.OutputByName("FAKE-1")
	if !ok {
		t.Fatal("no output")
	}
	s, err := c.screencopyFrames(o, nil, CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	p := s.params
	buf, err := newShmBuffer(c.shm, p.width, p.height, p.stride, p.format)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.release()
	var first frameState
	if _, err := s.next(frameWait{client: c}, buf, &first); err != nil || !first.ready {
		t.Fatalf("the first copy = %v, ready %v", err, first.ready)
	}
	quit := atomic.Bool{}
	done := make(chan error, 1)
	go func() {
		_, err := s.next(frameWait{client: c, quit: &quit}, buf, &frameState{})
		done <- err
	}()
	waittest.Until(t, func() bool { return len(f.copyKindsNow()) == 2 }, "the next copy to wait for damage")
	quit.Store(true)
	if _, err := c.display.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, done, "the interrupted copy"); !errors.Is(err, errInterrupted) {
		t.Fatalf("the interrupted copy = %v, want errInterrupted", err)
	}
	var second frameState
	next := make(chan error, 1)
	go func() {
		_, err := s.next(frameWait{client: c}, buf, &second)
		next <- err
	}()
	if err := waittest.For(t, next, "the next copy of the still output"); err != nil || !second.ready {
		t.Fatalf("the next copy = %v, ready %v", err, second.ready)
	}
	if kinds := f.copyKindsNow(); !slices.Equal(kinds, []uint16{0, 2, 0}) {
		t.Fatalf("copies %v, want the first at once, a copy waiting for a change, then one at once", kinds)
	}
}

// A screencopy dmabuf capture copies its first frame at once and waits
// for the output to change before the next, until Close ends the wait.
func TestAScreencopyCaptureWaitsForTheOutputToChange(t *testing.T) {
	f := startFakeCompositor(t)
	f.mu.Lock()
	f.still = true
	f.mu.Unlock()
	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	o, ok := c.OutputByName("FAKE-1")
	if !ok {
		t.Fatal("no output")
	}
	region := image.Rect(0, 0, 100, 50)
	session, err := c.OpenRegionDmabufCapture(o, region, CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	buf, err := c.ImportDmabuf(fakeDmabuf(t, 100, 50))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Capture(buf); err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() { _, err := session.Capture(buf); second <- err }()
	waittest.Until(t, func() bool { return len(f.copyKindsNow()) == 2 }, "the second copy asked for")
	if kinds := f.copyKindsNow(); !slices.Equal(kinds, []uint16{0, 2}) {
		t.Errorf("copies %v, want the first at once and the next waiting for a change", kinds)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, second, "Close to end the wait"); !errors.Is(err, ErrClosed) {
		t.Fatalf("the waiting capture ended with %v, want ErrClosed", err)
	}
}

// A stream follows its source to a new size: the frames after the resize
// come in buffers of it, and Info reports it.
func TestAStreamFollowsItsSourceToANewSize(t *testing.T) {
	f := startFakeCompositor(t)
	f.mu.Lock()
	f.live, f.resizes = 1<<20, 0
	f.mu.Unlock()
	s, err := OpenToplevelStream("id-1", CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if info := s.Info(); info.Width != fakeSessionSize.X || info.Height != fakeSessionSize.Y {
		t.Fatalf("the stream opened %dx%d", info.Width, info.Height)
	}
	seen := latestSeq(t, s, 0)
	f.mu.Lock()
	f.resizes = 1
	f.mu.Unlock()
	want := fakeSessionSize.Add(image.Pt(16, 8))
	var got StreamFrame
	waittest.Until(t, func() bool { return s.Latest(&got) && got.Seq > seen.Seq && got.Width == want.X }, "a frame of the new size")
	if got.Height != want.Y || got.Stride != want.X*4 {
		t.Errorf("the resized frame is %dx%d stride %d, want %v", got.Width, got.Height, got.Stride, want)
	}
	if info := s.Info(); info.Width != want.X || info.Height != want.Y {
		t.Errorf("Info after the resize %+v, want %v", info, want)
	}
	if err := s.Err(); err != nil {
		t.Errorf("the stream ended: %v", err)
	}
}

// A bottom-up frame reads top-down; a top-down one as it is.
func TestReadIntoTurnsBottomUpRowsUpright(t *testing.T) {
	b := &shmBuffer{mapped: memoryOf(t, []byte{1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3}), width: 1, height: 3, stride: 4}
	dst := make([]byte, 12)
	if n := b.readInto(dst, true); n != 12 || !slices.Equal(dst, []byte{3, 3, 3, 3, 2, 2, 2, 2, 1, 1, 1, 1}) {
		t.Errorf("bottom-up rows read %v (%d bytes)", dst, n)
	}
	if n := b.readInto(dst, false); n != 12 || !slices.Equal(dst, b.mapped.Bytes()) {
		t.Errorf("top-down rows read %v (%d bytes)", dst, n)
	}
	b.mapped = nil
	if n := b.readInto(dst, true); n != 0 {
		t.Errorf("a released buffer read %d bytes", n)
	}
}

// A Read into a buffer it filled before copies only what changed since:
// nothing while the source is still, the damage of the frames between,
// and the whole frame into a buffer it never filled, after
// ForgetBuffers, and never into one too short for the frame.
func TestAStreamReadCopiesOnlyWhatChangedSinceItFilledTheBuffer(t *testing.T) {
	f := startFakeCompositor(t)
	f.mu.Lock()
	f.live = 1
	f.mu.Unlock()
	s, err := OpenOutputStream("FAKE-1", CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	whole := fakeSessionSize.X * fakeSessionSize.Y * 4
	a, b := make([]byte, whole), make([]byte, whole)
	var got StreamFrame
	n := 0
	waittest.Until(t, func() bool {
		var ok bool
		n, ok = s.Read(a, &got)
		return ok
	}, "the first frame")
	if n != whole || got.Seq != 0 {
		t.Fatalf("the first read copied %d bytes of frame %d, want %d of frame 0", n, got.Seq, whole)
	}
	if n, ok := s.Read(a, &got); !ok || n != 0 {
		t.Errorf("a still source's read copied %d bytes (%v), want none", n, ok)
	}
	waittest.Until(t, func() bool { return len(f.waitingNow()) > 0 }, "the next frame captured")
	for range 2 {
		f.land()
		waittest.Until(t, func() bool { return len(f.waitingNow()) > 0 }, "the next frame captured")
	}
	latestSeq(t, s, 2)
	if n, ok := s.Read(a, &got); !ok || got.Seq != 2 || n != 2*10*5*4 {
		t.Errorf("a read after two 10x5 changes copied %d bytes of frame %d (%v), want 400 of frame 2", n, got.Seq, ok)
	}
	if n, _ := s.Read(b, &got); n != whole {
		t.Errorf("a read into a new buffer copied %d bytes, want %d", n, whole)
	}
	s.ForgetBuffers()
	if n, _ := s.Read(a, &got); n != whole {
		t.Errorf("a read after ForgetBuffers copied %d bytes, want %d", n, whole)
	}
	if n, ok := s.Read(make([]byte, whole-1), &got); ok || n != 0 {
		t.Errorf("a read into a short buffer copied %d bytes (%v)", n, ok)
	}
}

// readRects copies only the rects, clipped to the buffer, at their place.
func TestReadRectsCopiesOnlyTheRects(t *testing.T) {
	b := &shmBuffer{mapped: memoryOf(t, []byte{
		1, 1, 1, 1, 2, 2, 2, 2, 9, 9, 9, 9,
		3, 3, 3, 3, 4, 4, 4, 4, 9, 9, 9, 9,
	}), width: 2, height: 2, stride: 12, format: FormatXRGB8888}
	dst := make([]byte, 24)
	want := []byte{
		0, 0, 0, 0, 2, 2, 2, 2, 0, 0, 0, 0,
		3, 3, 3, 3, 0, 0, 0, 0, 0, 0, 0, 0,
	}
	if n := b.readRects(dst, []Rect{{X: 1, Y: 0, Width: 5, Height: 1}, {X: -1, Y: 1, Width: 2, Height: 3}}); n != 8 || !slices.Equal(dst, want) {
		t.Errorf("read %v (%d bytes)", dst, n)
	}
}

// The Streams of one source share its capture: a second starts from the
// first one's latest frame, as no session of its own would get one from a
// still window on wlroots, and the capture runs until the last of them
// closes.
func TestTheStreamsOfASourceShareItsCapture(t *testing.T) {
	startFakeCompositor(t)
	a, err := OpenToplevelStream("id-1", CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	first := latestSeq(t, a, 0)
	opened := make(chan *Stream, 1)
	go func() {
		b, err := OpenToplevelStream("id-1", CursorHidden)
		if err != nil {
			t.Error(err)
		}
		opened <- b
	}()
	b := waittest.For(t, opened, "the second stream to open")
	if b == nil {
		return
	}
	var got StreamFrame
	if !b.Latest(&got) || got.Seq != first.Seq {
		t.Fatalf("the second stream starts from %+v, want the first one's frame %d", got, first.Seq)
	}
	if err := errors.Join(a.Close(), a.Close()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.Done():
		t.Fatalf("closing the first stream twice ended the capture: %v", b.Err())
	default:
	}
	if !b.Latest(&got) || got.Seq != first.Seq {
		t.Fatalf("after the first stream closed the second reads %+v", got)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.Done():
	default:
		t.Fatal("the capture runs on after its last stream closed")
	}
}
