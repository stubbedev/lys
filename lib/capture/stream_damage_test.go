package capture

import (
	"errors"
	"fmt"
	"image"
	"slices"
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
			s, err := OpenRegionStream("FAKE-1", region, false)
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
	session, err := c.OpenRegionDmabufCapture(o, region, false)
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
	s, err := OpenToplevelStream("id-1", false)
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
	b := &shmBuffer{data: []byte{1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3}, width: 1, height: 3, stride: 4}
	dst := make([]byte, 12)
	if n := b.readInto(dst, true); n != 12 || !slices.Equal(dst, []byte{3, 3, 3, 3, 2, 2, 2, 2, 1, 1, 1, 1}) {
		t.Errorf("bottom-up rows read %v (%d bytes)", dst, n)
	}
	if n := b.readInto(dst, false); n != 12 || !slices.Equal(dst, b.data) {
		t.Errorf("top-down rows read %v (%d bytes)", dst, n)
	}
	b.data = nil
	if n := b.readInto(dst, true); n != 0 {
		t.Errorf("a released buffer read %d bytes", n)
	}
}
