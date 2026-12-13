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
	s, err := OpenToplevelStream("id-1", false)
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
	waittest.Until(t, func() bool { return len(f.waitingNow()) == 1 }, "the new session's frame")
	if o, _ := f.sessionCounts(); o != opened+1 {
		t.Fatalf("started again, the capture opened %d sessions, want one more than the %d before", o, opened)
	}
	if err := claims.exclusive(s.key); !errors.Is(err, ErrSourceClaimed) {
		t.Fatalf("a zero-copy claim on a window the fill reads again = %v, want ErrSourceClaimed", err)
	}
	f.land()
	waittest.Until(t, func() bool { return fill.Changed() }, "the new session's frame to be published")
	if _, ok := fill.Fill(dst); !ok {
		t.Fatal("started again, the fill found no frame")
	}
	if fill.Changed() {
		t.Fatal("the frame just filled counts as a change")
	}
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
