package bar

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/shell/internal/apptest"
)

// On sway an auto-hiding dock without window geometry hides to a strip
// as wide as the panel it shows, reveals when the pointer reaches the
// edge, stays while the pointer rests there, and hides again a delay
// after the pointer leaves. The delay is a held timer the test fires,
// so what hides the dock is the pointer's events, never the load. Sway
// places the grown surface before the dock draws it, and a still
// pointer left off the strip's old buffer is picked again only by its
// next motion, so the pointer moves along the edge once the revealed
// dock is drawn.
func TestHeadlessAutoHidingDockRevealsAtTheEdgeOnSway(t *testing.T) {
	swaytest.Start(t)
	autoHidingDockRevealsAtTheEdge(t, pointerMovesAfterReveal)
}

// lys-wm re-picks the surface under the pointer on every layer commit, so
// a pointer parked on the screen's last row must be on the dock's input
// region: the panel's margin up to the edge counts, and the dock stays
// revealed under a still pointer instead of hiding again.
func TestHeadlessAutoHidingDockRevealsAtTheEdgeOnLysWM(t *testing.T) {
	lyswmtest.Headless(t)
	autoHidingDockRevealsAtTheEdge(t, pointerRestsAfterReveal)
}

// afterReveal is what the pointer does once the dock it revealed is
// drawn: rest where it reached the edge, on a compositor that picks the
// surface under a still pointer again on every commit, or move along
// the edge, on one that picks it on motion alone.
type afterReveal bool

const (
	pointerRestsAfterReveal afterReveal = false
	pointerMovesAfterReveal afterReveal = true
)

func autoHidingDockRevealsAtTheEdge(t *testing.T, after afterReveal) {
	t.Helper()
	sess, err := app.Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sess.Close)
	application := app.NewApplication(sess)
	cfg := config.Defaults()
	cfg.Dock.Enabled = true
	cfg.Dock.AutoHide = true
	cfg.Dock.AutoHideDelayMs = 200
	cfg.Dock.Pinned = []string{"firefox", "foot"}
	ctx := styledContext(t, cfg)
	ctx.App, ctx.loop = application, application
	ctx.Tasks = newTaskHub(&fakeToplevels{}, application.Invoke, nil)
	ctx.Tasks.apps.goOff = func(func()) {}
	rt := &barRuntime{ctx: ctx, font: ctx.Font, style: *ctx.Style, moduleStyle: *ctx.Style}
	outputs := sess.Outputs()
	if len(outputs) == 0 {
		t.Fatal("the compositor shows no outputs")
	}
	var timers heldTimers
	layer, err := (&dockHost{app: application, rt: rt, after: timers.after}).open(outputs[0], cfg.Dock)
	if err != nil {
		t.Fatal(err)
	}
	w := layer.(*dockWindow)
	done := make(chan error, 1)
	go func() { done <- application.Run() }()
	t.Cleanup(func() {
		application.Invoke(func() {
			w.Close()
			application.Quit()
		})
		if err := <-done; err != nil && !errors.Is(err, app.ErrClosed) {
			t.Errorf("the loop ended with %v", err)
		}
	})
	type state struct {
		width, height int
		hidden        bool
		hovered       bool
		hides         int
		rest          int
		pending       int
	}
	read := func() state {
		got := make(chan state, 1)
		application.Invoke(func() {
			width, height := w.layer.Size()
			h := w.dock.hide
			got <- state{width, height, h.hidden, h.hovered, h.hides, w.dock.size.W, timers.pending()}
		})
		return <-got
	}
	fire := func() {
		fired := make(chan struct{})
		application.Invoke(func() {
			timers.fire()
			close(fired)
		})
		<-fired
	}
	wait := func(what string, cond func(state) bool) state {
		t.Helper()
		var s state
		untilNil(t, what, func() error {
			if s = read(); cond(s) {
				return nil
			}
			return fmt.Errorf("%+v", s)
		})
		return s
	}
	pointer, err := vinput.Dial("", vinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer pointer.Close()
	ow, oh := pointer.OutputSize()
	cursor := func(x, y int32) {
		t.Helper()
		if err := pointer.MotionAbsolute(intconv.Clamp[uint32](x), intconv.Clamp[uint32](y), intconv.Clamp[uint32](ow), intconv.Clamp[uint32](oh)); err != nil {
			t.Fatal(err)
		}
		if err := pointer.Roundtrip(); err != nil {
			t.Fatal(err)
		}
	}

	cursor(ow/2, oh/2)
	wait("the hide delay to start", func(s state) bool { return !s.hidden && s.pending == 1 })
	fire()
	hidden := wait("the dock to hide", func(s state) bool { return s.hidden && s.height == revealPx && s.pending == 0 })
	if hidden.rest == 0 || hidden.width != hidden.rest {
		t.Fatalf("the strip is %d wide, want the shown panel's %d", hidden.width, hidden.rest)
	}
	apptest.Drawn(t, application, apptest.On(application, w.layer.HostSurface), w.root.Invalidate)
	cursor(ow/2, oh-1)
	cursor(ow/2+1, oh-1)
	if after == pointerMovesAfterReveal {
		wait("the dock to grow out of its strip", func(s state) bool { return !s.hidden && s.height > revealPx })
		apptest.Drawn(t, application, apptest.On(application, w.layer.HostSurface), w.root.Invalidate)
		cursor(ow/2+2, oh-1)
	}
	wait("the pointer at the edge to reveal it", func(s state) bool {
		return !s.hidden && s.hovered && s.height > revealPx && s.pending == 0
	})
	fire()
	if s := read(); s.hidden || s.hides != hidden.hides {
		t.Fatalf("with the pointer resting on it the dock went %+v, hiding again", s)
	}
	cursor(ow/2, oh/2)
	left := wait("the hide delay to start once the pointer left", func(s state) bool { return !s.hovered && s.pending == 1 })
	if left.hidden || left.hides != hidden.hides {
		t.Fatalf("the dock went %+v before its delay passed", left)
	}
	fire()
	wait("the dock to hide once its delay passed", func(s state) bool { return s.hidden && s.hides == hidden.hides+1 })
}

// heldTimers runs the auto-hide timers on the loop only when the test
// fires them, in the order they started; a stopped timer never runs.
// It is used on the loop alone.
type heldTimers struct {
	timers []*heldTimer
}

type heldTimer struct {
	fn      func()
	stopped bool
}

func (h *heldTimers) after(_ time.Duration, fn func()) (stop func()) {
	t := &heldTimer{fn: fn}
	h.timers = append(h.timers, t)
	return func() { t.stopped = true }
}

// pending is how many timers wait to be fired.
func (h *heldTimers) pending() int {
	n := 0
	for _, t := range h.timers {
		if !t.stopped {
			n++
		}
	}
	return n
}

// fire runs every timer that waits, as their delays passing would.
func (h *heldTimers) fire() {
	due := h.timers
	h.timers = nil
	for _, t := range due {
		if !t.stopped {
			t.stopped = true
			t.fn()
		}
	}
}
