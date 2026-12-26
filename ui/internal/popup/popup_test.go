// The popup's tween paint wrapper: enter's first frame paints nothing
// (the zero-alpha skip proof), tween frames paint ink at partial
// reveal, completion rests exactly on the content rect, and the slide
// shifts toward the anchor without ever leaving the surface bounds.
package popup

import (
	"errors"
	"slices"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/third_party/wayland/xdg"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/presentpace"
	"github.com/stubbedev/lys/ui/internal/scale"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/touchinput"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// inkProbe is a leaf that fills its bounds — the paint-count hook.
// (Internal packages cannot embed widget.node, so this is hand-rolled.)
type inkProbe struct {
	widget.Nodeless
	bounds render.Rect
	paints int
}

func (p *inkProbe) Measure(axis widget.Axis, _ int) widget.Sizes {
	return widget.Sizes{Nat: widget.Size{W: 60, H: 20}.Along(axis)}
}

func (p *inkProbe) Arrange(r render.Rect) { p.bounds = r }

func (p *inkProbe) Paint(cv *render.Canvas) {
	p.paints++
	cv.FillRect(p.bounds, render.RGB(200, 100, 0))
}

func (p *inkProbe) HitTest(widget.Point) widget.Widget { return p }

// newTweenView builds the anim view over an ink probe at (0,0) sized
// 60x20, laid out the way Run lays the popup root out.
func newTweenView(t *testing.T, reveal float64, g Gravity) (*animView, *inkProbe) {
	t.Helper()
	probe := &inkProbe{}
	v := newAnimView(probe, reveal, anim.VisualGrow, g, 0, nil)
	widget.SizeWithin(v.morph, widget.Size{W: 100, H: 100})
	v.morph.Arrange(render.Rect{X: 0, Y: 0, W: 60, H: 20})
	return v, probe
}

func TestAnimViewFirstFramePaintsNothing(t *testing.T) {
	v, probe := newTweenView(t, 0, GravityBottom)
	cv := render.NewScaled(make([]byte, render.Stride(64)*24), render.Stride(64), 64, 24, render.FractionalScale(1))
	before := cv.Touched()
	v.morph.Paint(cv)
	if probe.paints != 0 || cv.Touched() != before {
		t.Errorf("enter's first frame painted: paints = %d touched delta = %d, want nothing written",
			probe.paints, cv.Touched()-before)
	}
	// And the same holds for a recycled buffer that already holds the
	// last opaque frame: Run raw-clears before the faded paint.
	v.setProgress(1, anim.VisualGrow)
	cv.ClearDevice(cv.Rect(), render.Color(0)) // raw clear, uncounted here
	v.morph.Paint(cv)
	if cv.Touched() == before {
		t.Fatal("rest state painted nothing; the probe lost ink")
	}
	opaque := cv.Touched()
	before = cv.Touched()
	v.setProgress(0.25, anim.VisualGrow)
	v.morph.Paint(cv)
	if cv.Touched() <= before || cv.Touched() < opaque/2 {
		t.Errorf("mid-exit frame painted no ink (touched %d, before %d)", cv.Touched(), before)
	}
}

func TestAnimViewRestMatchesContentRect(t *testing.T) {
	_, probe := newTweenView(t, 1, GravityBottom)
	if probe.bounds != (render.Rect{X: 0, Y: 0, W: 60, H: 20}) {
		t.Errorf("rest bounds = %v, want the exact content rect", probe.bounds)
	}
	// Mid-enter the popup grows from the edge facing its anchor: below
	// its anchor (bottom gravity) the top rows are inked and the bottom
	// ones not yet; above it (top gravity), the mirror.
	ink := func(g Gravity, y int) bool {
		v, _ := newTweenView(t, 0.4, g)
		data := make([]byte, render.Stride(60)*20)
		cv := render.New(data, render.Stride(60), 60, 20)
		v.morph.Paint(cv)
		return render.ColorFromBytes(data[y*render.Stride(60)+30*4:]).A() > 0
	}
	if !ink(GravityBottom, 2) || ink(GravityBottom, 18) {
		t.Errorf("bottom gravity mid-enter: top inked %v, bottom inked %v; want it growing down from the top", ink(GravityBottom, 2), ink(GravityBottom, 18))
	}
	if ink(GravityTop, 2) || !ink(GravityTop, 18) {
		t.Errorf("top gravity mid-enter: top inked %v, bottom inked %v; want it growing up from the bottom", ink(GravityTop, 2), ink(GravityTop, 18))
	}
}

// wireFreePopup is a Popup whose wire objects are nil: the state
// machine runs (sealing, dismissal flags, callbacks) while the wire
// requests no-op. The animation clock is pinned, so tween drives are
// exact and the exit keeps the surface mapped until it lands.
func wireFreePopup(t *testing.T, kind surfx.Kind) (*Popup, func()) {
	t.Helper()
	base := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return base })
	now := base
	drive := func() {
		for i := 0; ; i++ {
			wake, ok := clock.Next(anim.PaceTimer)
			if !ok {
				return
			}
			if i > 1000 {
				panic("schedule did not drain")
			}
			if wake.After(now) {
				now = wake
			}
			clock.Tick(now)
		}
	}
	p := &Popup{clock: clock}
	p.fx = surfx.NewCoordinator(clock, movingPopovers(), kind, p, clock.Motion)
	p.fx.Enter()
	drive()
	return p, drive
}

// movingPopovers is the motion of an application whose popovers grow in
// and shrink out.
func movingPopovers() *surfx.Profile {
	var motion surfx.Profile
	motion.SetStyle(surfx.KindMenu, popoverStyle(anim.VisualGrow, anim.VisualGrow))
	return &motion
}

// TestPopupDoneRoutesThroughDismiss pins the no-fast-path rule: the
// outside-click dismissal (popup_done) enters the same state machine
// as Esc and programmatic Dismiss — the logical state flips, callbacks
// fire once, and repeated popup_done mid-exit is a no-op.
func TestPopupDoneRoutesThroughDismiss(t *testing.T) {
	p, drive := wireFreePopup(t, surfx.KindMenu)
	p.HandlePopupPopupDone(xdg.PopupPopupDoneEvent{})
	if !p.Dismissed() {
		t.Fatal("popup_done did not dismiss the popup")
	}
	// The surface stays mapped for the exit tween: destroyed only after
	// the last frame lands — never on the spot (that was the old fast
	// path this machine replaces).
	if p.Destroyed() {
		t.Fatal("popup_done destroyed the surface immediately; no exit window")
	}
	drive()
	if !p.Destroyed() {
		t.Error("the exit tween landed but the wire teardown never ran")
	}
	// A popup_done again mid-exit (or after) must be a no-op.
	closed := 0
	p2, drive2 := wireFreePopup(t, surfx.KindMenu)
	p2.SetOnClosed(func() { closed++ })
	p2.HandlePopupPopupDone(xdg.PopupPopupDoneEvent{})
	p2.HandlePopupPopupDone(xdg.PopupPopupDoneEvent{})
	drive2()
	if closed != 1 {
		t.Errorf("OnClosed fired %d times for repeated popup_done, want exactly 1", closed)
	}
}

// TestInputDeadDuringExit pins the click-through contract on the client
// side: after Dismiss the surface's input handlers go inert, so a
// dying popup's tree takes no presses, no hover, and schedules no
// repaints — beside the empty input region that stops the compositor
// from routing events here in the first place.
func TestInputDeadDuringExit(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.fx.Enter()

	probe := &inkProbe{}
	router := &widget.Router{Root: probe}
	dirties := 0
	input := &popupInput{
		dismissed: p.Dismissed,
		router:    router,
		pointer:   &struct{ x, y float64 }{},
		mods:      func() widget.Mods { return 0 },
		markDirty: func() { dirties++ },
	}
	input.HandlePointerEnter(5, 5)
	input.HandlePointerButton(evdev.BTNLeft, 1, 7, 0)
	if dirties != 2 || router.Hovered() == nil {
		t.Fatalf("sanity: live popup dropped input (dirties = %d hovered = %v)", dirties, router.Hovered())
	}

	p.Dismiss()
	input.HandlePointerEnter(6, 6)
	input.HandlePointerButton(evdev.BTNLeft, 1, 8, 0)
	input.HandlePointerLeave()
	if dirties != 2 {
		t.Errorf("dismissed popup took input: dirties = %d, want none extra", dirties)
	}
}

// TestPaintPlateShadowGutter pins the popup plate: with a gutter, the
// theme's elevation paints around the content rect, the plate rounds
// inside it, and the gutter's far corner stays transparent — the
// falloff must blend over whatever the popup floats above. Without a
// gutter the plate is the legacy whole-surface fill.
func TestPaintPlateShadowGutter(t *testing.T) {
	defer widget.SetTheme(widget.DarkTheme())
	widget.SetTheme(widget.DarkTheme().WithShadowBlur(6))
	bg := render.RGB(30, 30, 40)

	at := func(data []byte, stride, x, y int) render.Color {
		return render.ColorFromBytes(data[y*stride+x*4:])
	}

	t.Run("a content-painted popup gets no plate", func(t *testing.T) {
		for _, gutter := range []int{0, 6} {
			pc := &Painter{bg: bg, gutter: gutter, noPlate: true}
			data := make([]byte, render.Stride(72)*52)
			pc.paintPlate(render.New(data, render.Stride(72), 72, 52), render.Rect{X: 6, Y: 6, W: 60, H: 40})
			for _, pt := range [][2]int{{36, 26}, {2, 26}} {
				if got := at(data, render.Stride(72), pt[0], pt[1]); got != 0 {
					t.Errorf("gutter %d: pixel %v = %#08x, want transparent", gutter, pt, uint32(got))
				}
			}
		}
	})

	t.Run("gutter carries the shadow, corner stays transparent", func(t *testing.T) {
		pc := &Painter{bg: bg, gutter: 6}
		data := make([]byte, render.Stride(72)*52)
		pc.paintPlate(render.New(data, render.Stride(72), 72, 52), render.Rect{X: 6, Y: 6, W: 60, H: 40})

		if got := at(data, render.Stride(72), 0, 0); got != 0 {
			t.Errorf("gutter corner = %#08x, want untouched transparent", uint32(got))
		}
		if got := at(data, render.Stride(72), 2, 26); got.A() == 0 {
			t.Error("no falloff 3px into the gutter; the plate painted no elevation")
		}
		if got := at(data, render.Stride(72), 36, 26); got != bg {
			t.Errorf("plate center = %#08x, want the popup background %#08x", uint32(got), uint32(bg))
		}
		if got := at(data, render.Stride(72), 7, 7); got == bg {
			t.Error("cut plate corner painted plate color; the plate must round with the shadow")
		}
	})

	t.Run("no gutter fills the surface as before", func(t *testing.T) {
		pc := &Painter{bg: bg}
		w, h := 40, 30
		data := make([]byte, render.Stride(w)*h)
		pc.paintPlate(render.New(data, render.Stride(w), w, h), render.Rect{X: 0, Y: 0, W: w, H: h})

		for _, p := range [][2]int{{0, 0}, {39, 29}, {20, 15}} {
			if got := at(data, render.Stride(w), p[0], p[1]); got != bg {
				t.Errorf("plate at (%d,%d) = %#08x, want the background", p[0], p[1], uint32(got))
			}
		}
	})
}

// scrollProbe is a hit-anywhere ScrollHandler recording its steps.
type scrollProbe struct {
	inkProbe
	dx, dy int
}

func (s *scrollProbe) HitTest(widget.Point) widget.Widget { return s }
func (s *scrollProbe) ScrollBy(dx, dy int)                { s.dx += dx; s.dy += dy }

// TestPopupWheelScrolls pins the popup's wheel: a scroll over the
// content reaches what scrolls under the pointer (a dropdown's list),
// in the windows' steps, and goes inert once the popup is dismissed.
// Regression: HandlePointerAxis was empty, so nothing in a popover
// scrolled.
func TestPopupWheelScrolls(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.fx.Enter()
	probe := &scrollProbe{}
	dirties := 0
	input := &popupInput{
		dismissed: p.Dismissed,
		router:    &widget.Router{Root: probe},
		pointer:   &struct{ x, y float64 }{},
		mods:      func() widget.Mods { return 0 },
		markDirty: func() { dirties++ },
	}
	input.HandlePointerEnter(5, 5)
	input.HandlePointerAxis(0, 25)
	input.HandlePointerAxis(0, -3)
	if probe.dy != wlsession.AxisSteps(25)+wlsession.AxisSteps(-3) || probe.dy != 1 || dirties != 3 {
		t.Fatalf("scrolled %d (dirties %d), want 2 then -1 steps", probe.dy, dirties)
	}
	p.Dismiss()
	input.HandlePointerAxis(0, 40)
	if probe.dy != 1 || dirties != 3 {
		t.Errorf("a dismissed popup scrolled: %d", probe.dy)
	}
}

func TestGrabWithoutAnInputEventIsRefused(t *testing.T) {
	sess := wlsession.Unconnected()
	if _, err := New(sess, anim.NewClock(time.Now), &surfx.Profile{}, Config{Width: 10, Height: 10}); !errors.Is(err, wlsession.ErrNoInputEvent) {
		t.Errorf("grabbing popup before any input: err = %v, want ErrNoInputEvent", err)
	}
	if _, err := New(sess, anim.NewClock(time.Now), &surfx.Profile{}, Config{Width: 10, Height: 10, NoGrab: true}); errors.Is(err, wlsession.ErrNoInputEvent) {
		t.Errorf("a popup without a grab needs no input event: %v", err)
	}
}

// A popup holding the seat grab keeps it until the popup is destroyed,
// so its exit tween held the keyboard: a dialog the dismissing pick or
// click opened mapped without focus, and keys typed meanwhile went to
// the dying popup. A grabbing popup the client dismisses tears down at
// once; one the compositor dismissed (popup_done, the grab already
// gone) still runs its exit.
func TestDismissingAGrabbingPopupReleasesTheGrabAtOnce(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.grabbing = true
	closed := 0
	p.SetOnClosed(func() { closed++ })
	p.Dismiss()
	if !p.Destroyed() || closed != 1 {
		t.Errorf("a dismissed grabbing popup: destroyed %v, OnClosed fired %d times; want torn down, once", p.Destroyed(), closed)
	}

	done, drive := wireFreePopup(t, surfx.KindMenu)
	done.grabbing = true
	done.HandlePopupPopupDone(xdg.PopupPopupDoneEvent{})
	if done.Destroyed() {
		t.Fatal("popup_done tore down at once; the grab was already gone, so the exit should run")
	}
	drive()
	if !done.Destroyed() {
		t.Error("the exit landed but the teardown never ran")
	}
}

// A press or touch landing in a live popup is heard before the widgets;
// a dismissed popup hears nothing.
func TestPopupInputHearsPresses(t *testing.T) {
	presses := 0
	dismissed := false
	in := &popupInput{
		onPress:   func() { presses++ },
		dismissed: func() bool { return dismissed },
		router:    &widget.Router{Root: widget.NewBox(widget.Row, 0, 0)},
		pointer:   &struct{ x, y float64 }{},
		mods:      func() widget.Mods { return 0 },
		markDirty: func() {},
	}
	in.Input = touchinput.Input{Tracker: widget.TouchTracker{Router: in.router, Owner: anim.NewClock(time.Now)}, Blocked: in.dismissed}
	in.HandlePointerButton(evdev.BTNLeft, 1, 0, 0)
	in.HandlePointerButton(evdev.BTNLeft, 0, 0, 0)
	in.HandleTouchDown(wlsession.TouchDown{ID: 1, X: 0, Y: 0, Serial: 1})
	if presses != 2 {
		t.Errorf("heard %d presses, want the button's and the touch's", presses)
	}
	dismissed = true
	in.HandlePointerButton(evdev.BTNLeft, 1, 0, 0)
	in.HandleTouchDown(wlsession.TouchDown{ID: 2, X: 0, Y: 0, Serial: 2})
	if presses != 2 {
		t.Errorf("a dismissed popup heard presses: %d", presses)
	}
}

// The press is the widgets' before the listener hears it, so a press on
// an input reaches the listener with the input focused.
func TestPopupInputHearsAPressAfterTheWidgetsTookIt(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	entry := widget.NewEntry(widget.TextFace{Font: face, Px: 14}, render.RGB(0, 0, 0))
	entry.Arrange(render.Rect{W: 100, H: 30})
	router := &widget.Router{Root: entry}
	var focused []widget.Widget
	in := &popupInput{
		onPress:   func() { focused = append(focused, router.Focused()) },
		dismissed: func() bool { return false },
		router:    router,
		pointer:   &struct{ x, y float64 }{},
		mods:      func() widget.Mods { return 0 },
		markDirty: func() {},
	}
	in.Input = touchinput.Input{Tracker: widget.TouchTracker{Router: router, Owner: anim.NewClock(time.Now)}, Blocked: in.dismissed}
	in.HandlePointerEnter(10, 10)
	in.HandlePointerButton(evdev.BTNLeft, 1, 0, 0)
	in.HandlePointerButton(evdev.BTNLeft, 0, 0, 0)
	if len(focused) != 1 || focused[0] != entry {
		t.Fatalf("the listener heard the press with %v focused, want the entry it landed on", focused)
	}
	if err := router.SetFocus(nil); err != nil {
		t.Fatal(err)
	}
	in.HandleTouchDown(wlsession.TouchDown{ID: 1, X: 10, Y: 10, Serial: 1})
	in.HandleTouchUp(1, 0)
	if len(focused) != 2 || focused[1] != entry {
		t.Errorf("the listener heard the touch with %v focused, want the entry it landed on", focused[1:])
	}
}

type recordedInput struct {
	attached map[*wl.Surface]bool
}

func (*recordedInput) Mods() wlsession.Mods { return 0 }

func (*recordedInput) SetCursor(string) error { return nil }

func (r *recordedInput) SetSurfaceInput(surf *wl.Surface, h wlsession.SurfacePointerHandler) {
	r.attached[surf] = h != nil
}

// Detaching reaches the surface it attached to, though the popup's
// Destroy cleared its field first: the session would otherwise keep the
// dead surface's input handler and hint objects.
func TestDetachReachesTheDestroyedSurface(t *testing.T) {
	surf := &wl.Surface{}
	p := &Popup{WLSurface: surf}
	rec := &recordedInput{attached: map[*wl.Surface]bool{}}
	detach, _ := p.AttachInput(rec, &widget.Router{}, nil)
	if !rec.attached[surf] {
		t.Fatal("the input never attached")
	}
	p.WLSurface = nil
	detach()
	if rec.attached[surf] {
		t.Error("the destroyed surface keeps its input handler")
	}
}

func TestTheFirstFrameStartsTheEnter(t *testing.T) {
	base := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return base })
	p := &Popup{clock: clock}
	p.fx = surfx.NewCoordinator(clock, movingPopovers(), surfx.KindMenu, p, clock.Motion)
	painter := &Painter{p: p, clock: clock, pacing: presentpace.NewSurface(clock.Now)}
	painter.dirty.Store(true)

	if err := p.EnsureUsable(); err == nil {
		t.Error("a popup with no configure yet reads usable")
	}
	if _, _, placed := p.Position(); placed {
		t.Error("a popup with no configure yet reads placed")
	}
	if err := painter.Pass(time.Now()); err != nil {
		t.Errorf("Pass while pending: %v", err)
	}
	if !painter.Owes() {
		t.Error("the frame a pending popup owes was spent")
	}
	p.enterIfDue()
	if clock.Active() {
		t.Error("the enter tween started before the configure")
	}

	p.HandleSurfaceConfigure(xdg.SurfaceConfigureEvent{Serial: 1})
	if err := p.EnsureUsable(); err != nil {
		t.Errorf("after the configure: %v", err)
	}
	if clock.Active() {
		t.Fatal("the configure started the enter before the first frame")
	}
	p.enterIfDue()
	if !clock.Active() {
		t.Fatal("the first frame did not start the enter")
	}
	if reveal, _ := p.fx.Visual(); reveal != 0 {
		t.Errorf("reveal %v at the first frame, want 0", reveal)
	}
	clock.Tick(base.Add(time.Hour))
	if clock.Active() {
		t.Fatal("the enter did not land")
	}
	p.HandleSurfaceConfigure(xdg.SurfaceConfigureEvent{Serial: 2})
	p.enterIfDue()
	if clock.Active() {
		t.Error("a later configure or frame restarted the enter")
	}
}

// A popover style of zero duration has the popup at rest as its first
// frame paints; a long one has it showing at its From there, rising;
// KindStill ignores the style.
func TestFirstFrameFollowsThePopoverStyle(t *testing.T) {
	base := time.Unix(1750000000, 0)
	configured := func(kind surfx.Kind, style surfx.Style) (*Popup, *anim.Clock) {
		t.Helper()
		var motion surfx.Profile
		motion.SetStyle(surfx.KindMenu, style)
		clock := anim.NewClock(func() time.Time { return base })
		p := &Popup{clock: clock}
		p.fx = surfx.NewCoordinator(clock, &motion, kind, p, clock.Motion)
		p.HandleSurfaceConfigure(xdg.SurfaceConfigureEvent{Serial: 1})
		p.enterIfDue()
		return p, clock
	}
	if p, clock := configured(surfx.KindMenu, surfx.Style{From: 0.4}); p.Reveal() != 1 || clock.Active() {
		t.Errorf("instant popover: reveal %v, tween running %v at the first frame; want rest", p.Reveal(), clock.Active())
	}
	long := surfx.Style{Enter: surfx.Spec{Duration: time.Hour, Visual: anim.VisualGrow}, From: 0.4}
	p, clock := configured(surfx.KindMenu, long)
	if p.Reveal() != 0.4 || !clock.Active() {
		t.Errorf("long popover: reveal %v, tween running %v at the first frame; want 0.4, rising", p.Reveal(), clock.Active())
	}
	clock.Tick(base.Add(30 * time.Minute))
	if r := p.Reveal(); r <= 0.4 || r >= 1 {
		t.Errorf("long popover halfway: reveal %v, want between From and rest", r)
	}
	if p, clock := configured(surfx.KindStill, long); p.Reveal() != 1 || clock.Active() {
		t.Errorf("still popover: reveal %v, tween running %v; want rest whatever the style", p.Reveal(), clock.Active())
	}
}

// A popup's place in its parent's surface counts from the surface's own
// corner, past the shadow gutter or margin its parent's window geometry
// starts at.
func TestAPopupIsPlacedInItsParentsSurface(t *testing.T) {
	for _, margin := range []int{0, 18} {
		p := &Popup{gutter: 10, cfg: Config{ParentMargin: margin}}
		p.HandlePopupConfigure(xdg.PopupConfigureEvent{X: 40, Y: 60, Width: 100, Height: 50})
		if x, y, _ := p.Position(); x != 40-10+margin || y != 60-10+margin {
			t.Errorf("inside a margin of %d the surface is at %d,%d, want %d,%d", margin, x, y, 40-10+margin, 60-10+margin)
		}
	}
}

func TestPopupDismissedBeforeItsConfigure(t *testing.T) {
	base := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return base })
	p := &Popup{clock: clock}
	p.fx = surfx.NewCoordinator(clock, &surfx.Profile{}, surfx.KindMenu, p, clock.Motion)
	closed := 0
	p.SetOnClosed(func() { closed++ })
	p.Close()
	p.HandleSurfaceConfigure(xdg.SurfaceConfigureEvent{Serial: 1})
	if closed != 1 || !p.Destroyed() {
		t.Errorf("closed %d times, destroyed %v", closed, p.Destroyed())
	}
	if clock.Active() {
		t.Error("a configure after the close started an enter")
	}
}

func TestPopupInputAppliesTheHoveredCursor(t *testing.T) {
	button := widget.NewButton(widget.NewSpacer(40, 40), 0, 0)
	root := widget.NewBox(widget.Row, 0, 0)
	root.Append(button, false).Append(widget.NewSpacer(40, 40), false)
	widget.SizeWithin(root, widget.Size{W: 80, H: 40})
	root.Arrange(render.Rect{W: 80, H: 40})
	var pushed []string
	in := &popupInput{
		dismissed: func() bool { return false },
		router:    &widget.Router{Root: root},
		pointer:   &struct{ x, y float64 }{},
		markDirty: func() {},
		setCursor: func(s string) error { pushed = append(pushed, s); return nil },
	}
	in.HandlePointerEnter(10, 10)
	in.HandlePointerMotion(12, 12)
	in.HandlePointerMotion(60, 10)
	in.HandlePointerLeave()
	in.HandlePointerEnter(10, 10)
	if want := []string{"pointer", "", "pointer"}; !slices.Equal(pushed, want) {
		t.Errorf("pushed shapes %q, want %q", pushed, want)
	}
}

// A popup owed a frame right after its last one was presented holds it
// until its pacer's start before the next vblank, as a window does, and
// says when that is for the loop to wake.
func TestAPacedPopupFrameWaitsForItsStart(t *testing.T) {
	base := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return base })
	p := &Popup{clock: clock}
	p.fx = surfx.NewCoordinator(clock, &surfx.Profile{}, surfx.KindMenu, p, clock.Motion)
	p.HandleSurfaceConfigure(xdg.SurfaceConfigureEvent{Serial: 1})
	painter := &Painter{p: p, clock: clock, pacing: presentpace.NewSurface(clock.Now)}
	if _, held := painter.Deadline(); held {
		t.Fatal("a painter owing nothing holds a frame")
	}
	for range 8 {
		f := painter.pacing.Pacer.Begin(base)
		painter.pacing.Pacer.Committed(&f, base)
	}
	painter.pacing.Commit(nil).Presented(base, time.Second/60, true)
	painter.dirty.Store(true)
	now := base.Add(time.Millisecond)
	if err := painter.Pass(now); err != nil {
		t.Fatalf("Pass: %v", err)
	}
	start, held := painter.Deadline()
	if !painter.Owes() || !held || !start.After(now) || !start.Before(base.Add(time.Second/60)) {
		t.Errorf("owes %v, held %v until %v at %v; want the frame held until before the next vblank", painter.Owes(), held, start, now)
	}
}

// A popup owing no frame holds none and arms no deadline for the loop,
// even with presentations heard.
func TestAnIdlePopupHoldsNoFrame(t *testing.T) {
	base := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return base })
	p := &Popup{clock: clock}
	p.fx = surfx.NewCoordinator(clock, &surfx.Profile{}, surfx.KindMenu, p, clock.Motion)
	p.HandleSurfaceConfigure(xdg.SurfaceConfigureEvent{Serial: 1})
	p.dirty.Store(false)
	painter := &Painter{p: p, clock: clock, pacing: presentpace.NewSurface(clock.Now)}
	for range 8 {
		f := painter.pacing.Pacer.Begin(base)
		painter.pacing.Pacer.Committed(&f, base)
	}
	painter.pacing.Commit(nil).Presented(base, time.Second/60, true)
	for i := range 8 {
		if err := painter.Pass(base.Add(time.Duration(i) * time.Millisecond)); err != nil {
			t.Fatalf("Pass: %v", err)
		}
		if at, held := painter.Deadline(); held {
			t.Fatalf("an idle popup holds a frame until %v", at)
		}
	}
}

// hitCounter counts the hit tests routed into it.
type hitCounter struct {
	widget.Box
	hits int
	at   widget.Point
}

func (h *hitCounter) HitTest(p widget.Point) widget.Widget {
	h.hits++
	h.at = p
	return h
}

// Ten motions over a popup route nothing until its frame, which routes
// the last position once; a press after motions lands where they put
// the pointer, through one hit test for them.
func TestPopupMotionRoutesOnceAFrame(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.w, p.h = 40, 20
	visual := widget.NewSpacer(40, 20)
	pc := p.NewPainter(wlsession.Unconnected(), nil, 0, visual, render.RGB(0, 0, 0))
	p.HandleSurfaceConfigure(xdg.SurfaceConfigureEvent{Serial: 1})
	p.sc = &scale.Controller{}
	for {
		if _, err := pc.pool.Acquire(); err != nil {
			break
		}
	}
	probe := &hitCounter{}
	p.WLSurface = &wl.Surface{}
	rec := &recordedInput{attached: map[*wl.Surface]bool{}}
	detach, _ := p.AttachInput(rec, &widget.Router{Root: probe}, nil)
	t.Cleanup(detach)
	for i := range 10 {
		p.input.HandlePointerMotion(float64(i), 5)
	}
	if probe.hits != 0 {
		t.Fatalf("ten motions routed %d hit tests before the frame, want none", probe.hits)
	}
	if !pc.Owes() && !p.dirty.Load() {
		t.Fatal("the motions owed no frame")
	}
	if err := pc.Pass(time.Now()); err != nil {
		t.Fatal(err)
	}
	if probe.hits != 1 || probe.at != (widget.Point{X: 9, Y: 5}) {
		t.Errorf("the frame routed %d hit tests, the last at %v; want one at the last position (9,5)", probe.hits, probe.at)
	}
	if err := pc.Pass(time.Now()); err != nil {
		t.Fatal(err)
	}
	if probe.hits != 1 {
		t.Errorf("a frame without motion routed %d hit tests in all, want still one", probe.hits)
	}

	for i := range 10 {
		p.input.HandlePointerMotion(20, float64(i))
	}
	p.input.HandlePointerButton(evdev.BTNLeft, 1, 0, 0)
	if probe.at != (widget.Point{X: 20, Y: 9}) {
		t.Errorf("the press after the motions routed the pointer to %v, want (20,9)", probe.at)
	}
}
