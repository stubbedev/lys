package recorder

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
)

// stillSource is a capture whose copies land only when the test says,
// as a still output's wait for a change.
type stillSource struct {
	started chan string
	results chan error
}

func newStillSource() *stillSource {
	return &stillSource{started: make(chan string, 8), results: make(chan error)}
}

func (s *stillSource) capture(into string) error {
	s.started <- into
	return <-s.results
}

// startedCopies drains the copies started so far.
func (s *stillSource) startedCopies() []string {
	var got []string
	for {
		select {
		case b := <-s.started:
			got = append(got, b)
		default:
			return got
		}
	}
}

// Ticks over a still output each get a frame, the latest one again, while
// a single copy waits for the output to change: the encoder keeps its
// frame rate and the compositor copies nothing.
func TestTicksOverAStillOutputStartOneCopy(t *testing.T) {
	src := newStillSource()
	d := newDoubleBuffer("a", "b", src.capture)
	const ticks = 60
	for i := range ticks {
		front, err := d.advance()
		if err != nil || front != "a" {
			t.Fatalf("tick %d: frame %q, %v; want the first frame again", i, front, err)
		}
	}
	waittest.Until(t, func() bool { return len(src.started) > 0 }, "the copy to start")
	if got := src.startedCopies(); len(got) != 1 || got[0] != "b" {
		t.Fatalf("%d ticks over a still output started copies into %v, want one into the back buffer", ticks, got)
	}
	ended := errors.New("the session ended")
	src.results <- ended
	if _, err := d.close(); !errors.Is(err, ended) {
		t.Fatalf("close returned %v, want the woken copy's %v", err, ended)
	}
}

// A change mid-recording lands in the back buffer, which the next tick
// takes as its frame, starting the next copy into the old front; a failed
// copy keeps the frame and is reported with it.
func TestAChangeIsTheNextTicksFrame(t *testing.T) {
	src := newStillSource()
	d := newDoubleBuffer("a", "b", src.capture)
	if front, _ := d.advance(); front != "a" {
		t.Fatalf("first tick %q", front)
	}
	waittest.For(t, src.started, "the copy into b to start")
	src.results <- nil
	waittest.Until(t, func() bool { return len(d.landed) == 1 }, "the copy to land")
	if front, err := d.advance(); front != "b" || err != nil {
		t.Fatalf("the tick after a change got %q, %v; want the changed frame in b", front, err)
	}
	if into := waittest.For(t, src.started, "the next copy"); into != "a" {
		t.Fatalf("the next copy went into %q, want the old front a", into)
	}
	failed := errors.New("copy failed")
	src.results <- failed
	waittest.Until(t, func() bool { return len(d.landed) == 1 }, "the failed copy to land")
	if front, err := d.advance(); front != "b" || !errors.Is(err, failed) {
		t.Fatalf("the tick after a failed copy got %q, %v; want b kept and the failure", front, err)
	}
	waittest.For(t, src.started, "the retry")
	src.results <- errors.New("closed")
	if bufs, _ := d.close(); bufs != [2]string{"b", "a"} && bufs != [2]string{"a", "b"} {
		t.Fatalf("close handed back %v", bufs)
	}
}
