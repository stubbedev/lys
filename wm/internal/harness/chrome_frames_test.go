package harness

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	cpt "github.com/stubbedev/lys/wm/internal/protocol/client/presentationtime"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

func frameOwedWhenTheOutputGoes(t *testing.T, gone func(b *headless.Backend, c *compositor.Compositor) error) {
	t.Helper()
	slow := small
	slow.RefreshMHz = 1000
	h := StartWith(t, throttled, slow)
	c := testclient.Connect(t, h.Socket())
	w := c.Window("painting", quadrants)
	c.DispatchUntil("the window to map", w.Mapped)
	onScreen := showing(1, 1, [3]byte{0xff, 0, 0})
	c.DispatchUntil("the window on the output", func() bool {
		shown := false
		h.Do(func(b *headless.Backend, comp *compositor.Compositor) error {
			shown = onScreen(b, comp)
			return nil
		})
		return shown
	})
	w.Stop()
	var times frameTimes
	s := w.Surface
	if _, err := s.Frame(&times); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(s.Attach(c.Buffer(w.Size, 1, quadrants), 0, 0), s.DamageBuffer(0, 0, int32(w.Size.X), int32(w.Size.Y)), s.Commit()); err != nil {
		t.Fatal(err)
	}
	if err := c.Display.Roundtrip(); err != nil {
		t.Fatal(err)
	}
	if len(times) > 0 {
		t.Fatal("the frame callback was answered before the output went, so the test proves nothing; the output's refresh is too fast")
	}
	fired := hiddenFired(h)
	h.Do(gone)
	c.DispatchUntil("the frame callback owed when the output went", func() bool { return len(times) > 0 })
	if hiddenFired(h) == fired {
		t.Fatal("the frame callback was answered without a hidden frame, so something other than the hidden rate answered it")
	}
}

func TestAFrameCallbackOwedWhenTheOutputPowersOffIsAnsweredAtTheHiddenRate(t *testing.T) {
	t.Parallel()
	frameOwedWhenTheOutputGoes(t, func(_ *headless.Backend, c *compositor.Compositor) error {
		return c.SetPower(c.Outputs()[0], false)
	})
}

func TestAFrameCallbackOwedWhenTheOutputIsUnpluggedIsAnsweredAtTheHiddenRate(t *testing.T) {
	t.Parallel()
	frameOwedWhenTheOutputGoes(t, func(b *headless.Backend, _ *compositor.Compositor) error {
		return b.RemoveOutput(b.Outputs()[0])
	})
}

type orderedFrame struct{ log *testclient.Log }

func (f orderedFrame) Done(*cw.WlCallback, uint32) error { return f.log.Note("done") }

type orderedFeedback struct {
	log     *testclient.Log
	at      time.Duration
	refresh time.Duration
}

func (*orderedFeedback) SyncOutput(*cpt.WpPresentationFeedback, *cw.WlOutput) error { return nil }

func (f *orderedFeedback) Presented(_ *cpt.WpPresentationFeedback, secHi, secLo, nsec, refresh, _, _ uint32, _ cpt.WpPresentationFeedbackKind) error {
	f.at = presentationTime(secHi, secLo, nsec)
	f.refresh = time.Duration(refresh)
	return f.log.Note("presented")
}

func (f *orderedFeedback) Discarded(*cpt.WpPresentationFeedback) error {
	return f.log.Note("discarded")
}

func commitTimed(t *testing.T, c *testclient.Client, p *cpt.WpPresentation, w *testclient.Window, frame int) *orderedFeedback {
	t.Helper()
	fb := &orderedFeedback{log: &testclient.Log{}}
	s := w.Surface
	_, errFrame := s.Frame(orderedFrame{fb.log})
	_, errFeedback := p.Feedback(s, fb)
	if err := errors.Join(errFrame, errFeedback, s.Attach(c.Buffer(w.Size, frame, quadrants), 0, 0), s.DamageBuffer(0, 0, int32(w.Size.X), int32(w.Size.Y)), s.Commit(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	return fb
}

func TestAWindowMovedToASlowerOutputLearnsItsRefreshBeforeItsNextFrameCallback(t *testing.T) {
	t.Parallel()
	fast := small
	fast.RefreshMHz = 144000
	h := Start(t, fast, small)
	c := testclient.Connect(t, h.Socket())
	p, err := cpt.NewWpPresentation(c.Display, 2, &presentationEvents{})
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(p)
	w := c.Window("moved", quadrants)
	c.DispatchUntil("the window to map", w.Mapped)
	w.Stop()
	commit := func(frame int) (testclient.Log, time.Duration) {
		t.Helper()
		fb := commitTimed(t, c, p, w, frame)
		c.DispatchUntil("the frame callback and the feedback", func() bool { return len(*fb.log) == 2 })
		return *fb.log, fb.refresh
	}
	order := testclient.Log{"presented", "done"}
	if log, refresh := commit(1); refresh != fast.Interval() || !slices.Equal(log, order) {
		t.Fatalf("on the %v output a commit got %v with refresh %v, want %v with refresh %v", fast.Interval(), log, refresh, order, fast.Interval())
	}
	h.dispatch("movetooutput HEADLESS-2")
	for frame := 2; ; frame++ {
		log, refresh := commit(frame)
		if !slices.Equal(log, order) {
			t.Fatalf("frame %d got %v: a client that draws on its frame callback times that frame by the refresh it knew before, and Chrome drops a begin frame whose time runs backwards from it, never to paint again", frame, log)
		}
		if refresh == small.Interval() {
			return
		}
		if frame > 64 {
			t.Fatalf("the window still reported refresh %v %d frames after it moved to the %v output", refresh, frame, small.Interval())
		}
	}
}

func TestAFeedbackAnotherOutputShowedWaitsForTheMainOutputOrItsLeaving(t *testing.T) {
	t.Parallel()
	fast := small
	fast.RefreshMHz = 144000
	byOther := func(shownAt time.Duration) backend.Presentation {
		return backend.Presentation{Time: shownAt, Refresh: small.Interval()}
	}
	byMain := func(shownAt time.Duration) backend.Presentation {
		return backend.Presentation{Time: shownAt + fast.Interval(), Refresh: fast.Interval()}
	}
	for _, tc := range []struct {
		name string
		then func(b *headless.Backend, comp *compositor.Compositor, at time.Duration) error
		want func(shownAt time.Duration) backend.Presentation
	}{
		{"the main output drops it", func(b *headless.Backend, comp *compositor.Compositor, at time.Duration) error {
			return errors.Join(comp.Frame(b.Outputs()[0]), comp.Presented(b.Outputs()[0], byMain(at)))
		}, byOther},
		{"the main output powers off", func(_ *headless.Backend, comp *compositor.Compositor, _ time.Duration) error {
			return comp.SetPower(comp.Outputs()[0], false)
		}, byOther},
		{"the main output is unplugged", func(b *headless.Backend, _ *compositor.Compositor, _ time.Duration) error {
			return b.RemoveOutput(b.Outputs()[0])
		}, byOther},
		{"the main output presents what it still shows", func(b *headless.Backend, comp *compositor.Compositor, at time.Duration) error {
			return comp.Presented(b.Outputs()[0], byMain(at))
		}, byMain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := Start(t, fast, small)
			c := testclient.Connect(t, h.Socket())
			p, err := cpt.NewWpPresentation(c.Display, 2, &presentationEvents{})
			if err != nil {
				t.Fatal(err)
			}
			c.Bind(p)
			w := c.Window("moved", quadrants)
			c.DispatchUntil("the window to map", w.Mapped)
			quiesce(t, h, c, w)
			h.Hold()
			h.pastVblank(0, 1)
			h.dispatch("movetooutput HEADLESS-2")
			fb := commitTimed(t, c, p, w, 1)
			c.Sync()
			var shownAt time.Duration
			h.doHeld(func(b *headless.Backend, comp *compositor.Compositor, _ func(time.Duration)) error {
				other := b.Outputs()[1]
				shownAt = h.clock.Now()
				if err := errors.Join(comp.Frame(other), comp.Presented(other, byOther(shownAt))); err != nil {
					return err
				}
				return tc.then(b, comp, shownAt)
			})
			c.Sync()
			if want := (testclient.Log{"presented", "done"}); !slices.Equal(*fb.log, want) {
				t.Fatalf("a commit another output showed before its main output got %v, want %v", *fb.log, want)
			}
			if want := tc.want(shownAt); fb.at != want.Time || fb.refresh != want.Refresh {
				t.Fatalf("the commit was presented at %v with refresh %v, want %v with refresh %v", fb.at, fb.refresh, want.Time, want.Refresh)
			}
		})
	}
}
