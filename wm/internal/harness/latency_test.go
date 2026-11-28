package harness

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

// latencyPhases are where after a vblank an input lands, in eighths of
// a refresh.
var latencyPhases = []int{1, 3, 5, 7}

// latencyProbe measures, on a held clock, how many vblanks pass from an
// input to the vblank that shows the frame it caused.
type latencyProbe struct {
	h       *Harness
	refresh time.Duration
}

func newLatencyProbe(h *Harness) latencyProbe {
	h.Hold()
	return latencyProbe{h: h, refresh: small.Interval()}
}

func (p latencyProbe) vblankGrid() time.Duration {
	var last time.Duration
	p.h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		last = b.Outputs()[0].LastVblank()
		return nil
	})
	return last
}

// to settles every frame owed and moves the clock to eighths/8 of a
// refresh past a vblank, returning that instant and the vblank before it.
func (p latencyProbe) to(eighths int) (at, vblank time.Duration) {
	p.h.stepHeldTo(quiet)
	last, now := p.vblankGrid(), p.h.Now()
	vblank = last
	for vblank+p.refresh*time.Duration(eighths)/8 <= now {
		vblank += p.refresh
	}
	at = vblank + p.refresh*time.Duration(eighths)/8
	p.h.AdvanceTo(at)
	return at, vblank
}

func (p latencyProbe) presents() uint64 {
	var n uint64
	p.h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		n = b.Outputs()[0].Presents()
		return nil
	})
	return n
}

// shown steps frames until one more than before was composed, and counts
// the vblanks from vblank to the one that shows it: 1 is the next.
func (p latencyProbe) shown(vblank time.Duration, before uint64) int {
	p.h.stepHeldTo(func(b *headless.Backend, _ *compositor.Compositor) bool { return b.Outputs()[0].Presents() > before })
	composed := p.h.Now()
	return int((composed - vblank + p.refresh - 1) / p.refresh)
}

// reachable is the vblanks an input eighths/8 of a refresh past a vblank
// needs at the least: the next one while a frame still has the time a
// render takes before it, else the one after.
func (p latencyProbe) reachable(eighths int) int {
	if p.refresh-p.refresh*time.Duration(eighths)/8 >= 3*time.Millisecond {
		return 1
	}
	return 2
}

func TestPointerMotionOverAStillSceneShowsOnTheFirstVblankAFrameCanMake(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	settle(t, h)
	p := newLatencyProbe(h)
	for i, eighths := range latencyPhases {
		_, vblank := p.to(eighths)
		before := p.presents()
		h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
			return errors.Join(b.Pointer().MoveTo(b.Outputs()[0], 0.2+0.1*float64(i), 0.5), b.Pointer().Frame())
		})
		if got, want := p.shown(vblank, before), p.reachable(eighths); got != want {
			t.Errorf("motion %d/8 of a refresh past a vblank shows %d vblanks later, want %d", eighths, got, want)
		}
	}
}

func TestPointerMotionOverACursorPlaneMovesItForTheNextVblank(t *testing.T) {
	t.Parallel()
	h := StartWithCursorPlanes(t, plane, func(*compositor.Config) {}, small)
	h.Eventually("the arrow on the cursor plane", func(b *headless.Backend, c *compositor.Compositor) bool {
		return b.Outputs()[0].Cursor().Visible()
	})
	settle(t, h)
	p := newLatencyProbe(h)
	for i, eighths := range latencyPhases {
		p.to(eighths)
		before := planeOf(h)
		h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
			return errors.Join(b.Pointer().MoveTo(b.Outputs()[0], 0.2+0.1*float64(i), 0.5), b.Pointer().Frame())
		})
		if after := planeOf(h); after.moves != before.moves+1 || after.presents != before.presents {
			t.Errorf("motion %d/8 of a refresh past a vblank: plane %+v after %+v, want the plane moved at once and no frame composed", eighths, after, before)
		}
	}
}

func TestAClientCommitShowsOnTheFirstVblankAFrameCanMake(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c := testclient.Connect(t, h.Socket())
	w := c.Window("redraw", quadrants)
	c.DispatchUntil("the window to map", w.Mapped)
	w.Stop()
	c.Sync()
	settle(t, h)
	p := newLatencyProbe(h)
	for i, eighths := range latencyPhases {
		_, vblank := p.to(eighths)
		before := p.presents()
		replace(t, c, w.Surface, w.Size, testclient.Fill(byte(40*i), 0x80, 0x20))
		c.Sync()
		if got, want := p.shown(vblank, before), p.reachable(eighths); got != want {
			t.Errorf("a commit %d/8 of a refresh past a vblank shows %d vblanks later, want %d", eighths, got, want)
		}
	}
}

func TestAnInputBatchWakesTheLoopOnceWhateverItsLength(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	settle(t, h)
	p := newLatencyProbe(h)
	wakes := func(events int) int {
		p.to(1)
		before := h.Wakeups()
		h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
			var err error
			for i := range events {
				err = errors.Join(err, b.Pointer().Move(1, float64(i%2)), b.Pointer().Frame())
			}
			return err
		})
		h.stepHeldTo(quiet)
		return h.Wakeups() - before
	}
	one, many := wakes(1), wakes(64)
	if many != one {
		t.Errorf("a batch of 64 motions woke the loop %d times, one motion %d: want the same", many, one)
	}
}
