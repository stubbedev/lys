package capture

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
)

// A GPU stream that filled its buffers from its source's shared capture stops
// the fill to copy the source zero-copy again: the tests here pin that the
// capture then lets go of the source — its session closed, its claim given up
// — once nothing else reads it, and holds on to it while something does.

// sessionCounts is how many capture sessions the fake opened and ended.
func (f *fakeCompositor) sessionCounts() (opened, ended int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sessions, f.sessionsEnded
}

// stillWindowFill is a fill reading the shared capture of the fake's one
// window, a still one: the capture's first frame lands, and the next waits.
func stillWindowFill(t *testing.T) (*fakeCompositor, *Stream, *SharedFill, []byte) {
	t.Helper()
	f := startFakeCompositor(t)
	s, err := OpenToplevelStream("id-1", CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	fill := NewSharedFill(s)
	fill.Start()
	dst := make([]byte, fakeSessionSize.X*fakeSessionSize.Y*4)
	waittest.Until(t, func() bool {
		_, ok := fill.Fill(dst)
		return ok
	}, "the window's first frame")
	waittest.Until(t, func() bool { return len(f.waitingNow()) == 1 }, "the capture to wait for the window to change")
	return f, s, fill, dst
}

func TestAStoppedFillLetsGoOfTheSource(t *testing.T) {
	f, s, fill, dst := stillWindowFill(t)
	if err := claims.exclusive(s.key); !errors.Is(err, ErrSourceClaimed) {
		t.Fatalf("a zero-copy claim on a window the fill reads = %v, want ErrSourceClaimed", err)
	}
	if !fill.Alone() {
		t.Fatal("a fill that alone reads the capture is not alone")
	}
	opened, ended := f.sessionCounts()

	fill.Stop()
	if o, e := f.sessionCounts(); o != opened || e != ended+1 {
		t.Fatalf("after Stop the fake opened %d sessions and ended %d, want the capture's own ended: %d and %d", o, e, opened, ended+1)
	}
	if err := claims.exclusive(s.key); err != nil {
		t.Fatalf("a zero-copy claim on a window nothing reads = %v, want it taken", err)
	}
	claims.abandon(s.key)
	if _, ok := fill.Fill(dst); ok {
		t.Fatal("a fill after Stop found the frame the capture held while it let go")
	}
	if fill.Changed() {
		t.Fatal("a capture that let go has a new frame")
	}

	fill.Start()
	waittest.Until(t, func() bool { return len(f.waitingNow()) == 1 }, "the capture to wait for the new session's second frame")
	if o, _ := f.sessionCounts(); o != opened+1 {
		t.Fatalf("started again, the capture opened %d sessions, want one more than the %d before", o, opened)
	}
	if err := claims.exclusive(s.key); !errors.Is(err, ErrSourceClaimed) {
		t.Fatalf("a zero-copy claim on a window the fill reads again = %v, want ErrSourceClaimed", err)
	}
	takeFrame := func(which string) {
		t.Helper()
		if !fill.Changed() {
			t.Fatalf("%s does not count as a change", which)
		}
		if _, ok := fill.Fill(dst); !ok {
			t.Fatalf("the fill did not find %s", which)
		}
		if fill.Changed() {
			t.Fatalf("%s still counts as a change once filled", which)
		}
	}
	takeFrame("the new session's first frame")
	f.land()
	waittest.Until(t, func() bool { return fill.Changed() }, "the new session's second frame to be published")
	takeFrame("the new session's second frame")
}

// A capture that the stream itself reads, or another fill, holds on to the
// source when one fill stops: their frames keep coming. A Stop without a
// Start, or a second one, drops nothing.
func TestAStoppedFillLeavesACaptureOthersRead(t *testing.T) {
	for _, tc := range []struct {
		name  string
		other func(*Stream) func()
	}{
		{"the stream's own read", func(s *Stream) func() {
			s.Latest(&StreamFrame{})
			return func() {}
		}},
		{"another fill", func(s *Stream) func() {
			other := NewSharedFill(s)
			other.Start()
			return other.Stop
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, s, fill, dst := stillWindowFill(t)
			stopOther := tc.other(s)
			if fill.Alone() {
				t.Fatal("a fill is alone on a capture another reads")
			}
			opened, ended := f.sessionCounts()
			NewSharedFill(s).Stop()
			fill.Stop()
			fill.Stop()
			if o, e := f.sessionCounts(); o != opened || e != ended {
				t.Fatalf("a stopped fill of a capture others read opened %d sessions and ended %d, want %d and %d", o, e, opened, ended)
			}
			if err := claims.exclusive(s.key); !errors.Is(err, ErrSourceClaimed) {
				t.Fatalf("a zero-copy claim on a window others read = %v, want ErrSourceClaimed", err)
			}
			if _, ok := fill.Fill(dst); !ok {
				t.Fatal("the frame of a capture others read went stale")
			}
			stopOther()
		})
	}
}

// A fill whose fellow reader leaves is alone on the capture again: a Stream
// that closes and a fill that stops drop their reads. A fill that does not read
// is never alone.
func TestAFillIsAloneOnceTheOtherReaderLeaves(t *testing.T) {
	for _, tc := range []struct {
		name  string
		other func(*testing.T, *Stream) (leave func())
	}{
		{"a stream that closes", func(t *testing.T, s *Stream) func() {
			other, err := OpenToplevelStream("id-1", CursorHidden)
			if err != nil {
				t.Fatal(err)
			}
			if other.streamCapture != s.streamCapture {
				t.Fatal("a second stream of the window opened a capture of its own")
			}
			other.Latest(&StreamFrame{})
			return func() {
				if err := other.Close(); err != nil {
					t.Error(err)
				}
			}
		}},
		{"a fill that stops", func(_ *testing.T, s *Stream) func() {
			other := NewSharedFill(s)
			other.Start()
			return other.Stop
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, s, fill, _ := stillWindowFill(t)
			leave := tc.other(t, s)
			if fill.Alone() {
				t.Fatal("a fill is alone on a capture another reads")
			}
			leave()
			if !fill.Alone() {
				t.Fatal("a fill whose fellow reader left is not alone")
			}
			if idle := NewSharedFill(s); idle.Alone() {
				t.Fatal("a fill that does not read is alone")
			}
			fill.Stop()
			if fill.Alone() {
				t.Fatal("a stopped fill is alone")
			}
		})
	}
}
