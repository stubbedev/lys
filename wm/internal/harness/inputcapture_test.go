package harness

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
)

const rightEdge wmipc.BarrierID = 7

type inputCaptureRig struct {
	*inputRig
	capture *wmclient.Capture
}

func startInputCapture(t *testing.T) *inputCaptureRig {
	t.Helper()
	r := &inputCaptureRig{inputRig: inputOn(t, Start(t, small, small))}
	r.focused()
	capture, err := r.h.lysWM().Capture(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = capture.Close() })
	r.capture = capture
	if e := r.next(); !strings.HasPrefix(e, `{"event":"keymap","keymap":"xkb_keymap`) {
		t.Fatalf("the capture opened with %.80s, want the keymap", e)
	}
	r.arm(wmipc.Barrier{ID: rightEdge, X1: 320, Y1: 0, X2: 320, Y2: 99})
	r.enable()
	return r
}

func (r *inputCaptureRig) arm(barriers ...wmipc.Barrier) []string {
	r.t.Helper()
	return r.applied(r.capture.SetBarriers(r.t.Context(), barriers))
}

func (r *inputCaptureRig) enable() []string {
	r.t.Helper()
	return r.applied(r.capture.Enable(r.t.Context()))
}

func (r *inputCaptureRig) applied(err error) []string {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
	var before []string
	for {
		select {
		case e := <-r.capture.Events():
			before = append(before, r.line(e))
		default:
			return before
		}
	}
}

func (r *inputCaptureRig) next() string {
	r.t.Helper()
	return r.line(waittest.For(r.t, r.capture.Events(), "a capture event"))
}

func (r *inputCaptureRig) line(e wmipc.CaptureEvent) string {
	r.t.Helper()
	if e == nil {
		r.t.Fatalf("the capture ended: %v", r.capture.Err())
	}
	line, err := wmipc.AppendCaptureEvent(nil, e)
	if err != nil {
		r.t.Fatal(err)
	}
	return strings.TrimSpace(string(line))
}

func (r *inputCaptureRig) expectEvents(want ...string) {
	r.t.Helper()
	got := make([]string, 0, len(want))
	for range want {
		got = append(got, r.next())
	}
	if !slices.Equal(got, want) {
		r.t.Fatalf("capture events %q, want %q", got, want)
	}
}

func (r *inputCaptureRig) quiet() {
	r.t.Helper()
	r.h.Do(func(*headless.Backend, *compositor.Compositor) error { return nil })
	select {
	case e := <-r.capture.Events():
		r.t.Fatalf("an unexpected capture event %s", r.line(e))
	default:
	}
}

func (r *inputCaptureRig) pushThroughTheRightEdge() {
	r.t.Helper()
	r.moveOn(1, 159, 50)
	r.expect("leave win", "frame")
	r.nudge(5, 0)
	r.expectEvents(`{"event":"activated","activation":1,"at":{"x":324,"y":50},"barrier":7}`, `{"event":"modifiers","depressed":0,"latched":0,"locked":0,"group":0}`)
	r.expect("kb_leave win")
}

func TestAPushThroughABarrierCapturesTheKeyboardAndPointer(t *testing.T) {
	t.Parallel()
	r := startInputCapture(t)
	r.pushThroughTheRightEdge()

	r.h.tap(evdev.KeyA)
	r.nudge(-3, 2)
	r.inject(func(b *headless.Backend, _ *headless.Output) error {
		return errors.Join(b.Pointer().Button(evdev.BTNLeft, true), b.Pointer().Frame(), b.Pointer().Axis(backend.Vertical, backend.Wheel, 15, 120), b.Pointer().Frame())
	})
	r.expectEvents(
		`{"event":"key","key":30,"pressed":true}`, `{"event":"key","key":30,"pressed":false}`,
		`{"event":"motion","dx":-3,"dy":2}`, `{"event":"frame"}`,
		`{"event":"button","button":272,"pressed":true}`, `{"event":"frame"}`,
		`{"event":"scroll_discrete","dx":0,"dy":120}`, `{"event":"frame"}`,
	)
	if x, y := r.cursor(); x != 319 || y != 50 {
		t.Errorf("the cursor moved to %g,%g under the capture", x, y)
	}
	r.c.Sync()
	if tail := r.in.Log[r.seen:]; len(tail) != 0 {
		t.Fatalf("the focused window saw %q while captured", tail)
	}

	if got := r.applied(r.capture.Release(t.Context(), &wmipc.CapturePoint{X: 80, Y: 50})); !slices.Equal(got, []string{`{"event":"deactivated","activation":1,"at":{"x":80,"y":50}}`}) {
		t.Errorf("the release answered %q", got)
	}
	r.expect("kb_enter win", "enter win 80,50", "frame")
	r.nothingLeakedBeforeASentinel()
	if x, y := r.cursor(); x != 80 || y != 50 {
		t.Errorf("the release left the cursor at %g,%g, want 80,50", x, y)
	}
}

func TestABarrierNeedsEnablingAndIsInertOffItsLine(t *testing.T) {
	t.Parallel()
	r := startInputCapture(t)
	r.applied(r.capture.Disable(t.Context()))
	r.moveOn(1, 159, 50)
	r.expect("leave win", "frame")
	r.nudge(5, 0)
	r.quiet()

	r.arm(wmipc.Barrier{ID: rightEdge, X1: 320, Y1: 60, X2: 320, Y2: 99})
	r.enable()
	r.nudge(5, 0)
	r.quiet()
	r.h.tap(evdev.KeyA)
	r.expect("key 30 1", "key 30 0")
}

func TestASessionLockDisablesAnActiveCapture(t *testing.T) {
	t.Parallel()
	r := startInputCapture(t)
	r.pushThroughTheRightEdge()
	lockSession(t, r.h)
	r.expectEvents(`{"event":"deactivated","activation":1,"at":{"x":319,"y":50}}`, `{"event":"disabled"}`)
	r.h.tap(evdev.KeyA)
	r.nudge(5, 0)
	r.quiet()
}

func TestSuperEscapeAlwaysReleasesTheCapture(t *testing.T) {
	t.Parallel()
	r := startInputCapture(t)
	r.pushThroughTheRightEdge()
	r.h.key(evdev.KeyLeftMeta, true)
	r.h.tap(evdev.KeyEsc)
	r.h.key(evdev.KeyLeftMeta, false)
	r.expectEvents(
		`{"event":"key","key":125,"pressed":true}`, `{"event":"modifiers","depressed":64,"latched":0,"locked":0,"group":0}`,
		`{"event":"deactivated","activation":1,"at":{"x":319,"y":50}}`, `{"event":"disabled"}`,
	)
	r.expect("kb_enter win", "key 125 0")
	r.nothingLeakedBeforeASentinel()

	r.nudge(5, 0)
	r.quiet()
	r.enable()
	r.nudge(5, 0)
	r.expectEvents(`{"event":"activated","activation":2,"at":{"x":324,"y":50},"barrier":7}`, `{"event":"modifiers","depressed":0,"latched":0,"locked":0,"group":0}`)
}

func TestClosingTheCaptureConnectionReleases(t *testing.T) {
	t.Parallel()
	r := startInputCapture(t)
	r.pushThroughTheRightEdge()
	if err := r.capture.Close(); err != nil {
		t.Fatal(err)
	}
	r.expect("kb_enter win")
	r.nothingLeakedBeforeASentinel()
}

func TestNewBarriersEndTheActivationAndWaitForEnable(t *testing.T) {
	t.Parallel()
	r := startInputCapture(t)
	r.pushThroughTheRightEdge()
	if got := r.arm(wmipc.Barrier{ID: 9, X1: 0, Y1: 0, X2: 0, Y2: 99}); !slices.Equal(got, []string{`{"event":"deactivated","activation":1,"at":{"x":319,"y":50}}`}) {
		t.Errorf("the new barriers answered %q", got)
	}
	r.expect("kb_enter win")
	r.moveOn(0, 0, 50)
	r.nudge(-4, 0)
	r.quiet()
	r.enable()
	r.nudge(-4, 0)
	var activated struct {
		Event   string
		Barrier wmipc.BarrierID
	}
	if err := json.Unmarshal([]byte(r.next()), &activated); err != nil || activated.Event != "activated" || activated.Barrier != 9 {
		t.Fatalf("activated %+v (%v), want the left edge's barrier 9", activated, err)
	}
}
