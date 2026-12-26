// The surfx coordinator: the dismissal state machine's contract.
// Dismiss flips logical state exactly once and seals input before the
// first exit frame; exit frames repaint until the tween lands and only
// then destroys; double dismissal and teardown interruptions cannot
// double-fire or double-destroy; the enter's first frame sits at
// progress 0; per-kind defaults differ and every instant path
// (reduced motion) runs the same machine with zero durations.
package surfx

import (
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/ui/anim"
)

// A style's reach is the furthest past rest it carries a surface: a
// bouncing spring's overshoot from where the enter starts, an easing
// that leaves [0, 1], and rest itself for motion that never passes it.
func TestStyleReachIsItsPeak(t *testing.T) {
	bouncy := Style{Enter: Spec{Spring: &anim.SpringBouncy, Visual: anim.VisualGrow}, Exit: Spec{Visual: anim.VisualLift}, From: 0.4}
	visuals, peak := bouncy.Reach()
	if want := 1 + 0.6*anim.SpringBouncy.Overshoot(); peak != want || visuals != [2]anim.Visual{anim.VisualGrow, anim.VisualLift} {
		t.Errorf("a bouncy enter reaches %v with %v, want %v with grow and lift", peak, visuals, want)
	}
	if _, peak := (Style{Enter: Spec{Duration: time.Second, Easing: anim.EaseOutBack}}).Reach(); peak <= 1 {
		t.Errorf("an overshooting easing reaches %v, want past rest", peak)
	}
	for name, still := range map[string]Style{
		"smooth spring": {Enter: Spec{Spring: &anim.SpringSmooth}},
		"linear tween":  {Enter: Spec{Duration: time.Second, Easing: anim.Linear}, Exit: Spec{Duration: time.Second, Easing: anim.Linear}},
		"no motion":     {},
	} {
		if _, peak := still.Reach(); peak != 1 {
			t.Errorf("a %s reaches %v, want rest", name, peak)
		}
	}
}

// recDriver is a fake Driver recording the call order, so tests can
// assert that sealing precedes the first exit frame and that the
// destroy follows the last.
type recDriver struct {
	events    []string
	reveal    float64
	frames    int
	sealed    bool
	destroyed int
	visual    anim.Visual
}

func (d *recDriver) ApplyVisual(reveal float64, visual anim.Visual) {
	d.visual = visual
	d.reveal = reveal
	d.frames++
	d.events = append(d.events, fmt.Sprintf("frame %.3f", reveal))
}

func (d *recDriver) MarkFrame() {}

func (d *recDriver) SealInput() {
	d.sealed = true
	d.events = append(d.events, "seal")
}

func (d *recDriver) Destroy() {
	d.destroyed++
	d.events = append(d.events, "destroy")
}

// sameStyle compares two styles' shapes; easings are functions, so
// only whether each has one counts.
func sameStyle(a, b Style) bool {
	same := func(x, y Spec) bool {
		return x.Duration == y.Duration && x.Spring == y.Spring && (x.Easing == nil) == (y.Easing == nil) && x.Visual == y.Visual
	}
	return same(a.Enter, b.Enter) && same(a.Exit, b.Exit) && a.From == b.From
}

// last, without the trailing element.
func last[T any](s []T) T { return s[len(s)-1] }

func TestDismissFiresOnceAndDestroysAfterLastFrame(t *testing.T) {
	clock := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })

	d := &recDriver{}
	fx := NewCoordinator(clock, &Profile{}, KindToast, d, movesFully)
	closed := 0
	fx.SetOnDismissed(func() { closed++ })

	fx.Enter()
	if d.frames != 1 || d.reveal != 0 {
		t.Fatalf("Enter's first frame: reveal = %v frames = %d, want one frame at 0", d.reveal, d.frames)
	}

	if !fx.Dismiss() {
		t.Fatal("first Dismiss reported already dismissed")
	}
	if !d.sealed {
		t.Fatal("Dismiss did not seal input")
	}
	// Seal strictly before the first exit frame.
	if d.events[0] != "frame 0.000" || d.events[1] != "seal" {
		t.Fatalf("event order before exit frames: %v", d.events)
	}

	// A second dismissal mid-exit — another outside click — is a no-op.
	if fx.Dismiss() {
		t.Error("second Dismiss re-entered the machine")
	}

	// Drive the exit: every tick repaints, the destroy comes only
	// after the last frame, and nothing fires twice.
	framesBefore := d.frames
	now := time.Unix(1750000000, 0)
	for steps := 0; ; steps++ {
		if _, ok := clock.Next(anim.PaceTimer); !ok {
			break
		}
		steps++
		if steps > 1000 {
			t.Fatal("exit tween never landed")
		}
		now = now.Add(anim.FrameInterval)
		clock.Tick(now)
	}
	if d.frames == framesBefore {
		t.Error("exit tween painted no frames")
	}
	if last(d.events) != "destroy" {
		t.Errorf("final event = %q, want the destroy after the last frame", last(d.events))
	}
	if d.destroyed != 1 {
		t.Errorf("destroyed %d times, want exactly 1", d.destroyed)
	}
	if closed != 1 {
		t.Errorf("OnClosed fired %d times, want exactly 1", closed)
	}
	if !fx.Dismissed() || !fx.Destroyed() {
		t.Error("Dismissed/Destroyed flags not set after the exit landed")
	}
}

func TestTeardownInterruptsTweenWithoutLeaks(t *testing.T) {
	clock := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })

	d := &recDriver{}
	fx := NewCoordinator(clock, &Profile{}, KindToast, d, movesFully)
	closed := 0
	fx.SetOnDismissed(func() { closed++ })

	fx.Enter()
	fx.Dismiss()
	// Teardown mid-exit: cancel the tween, fire once, destroy once.
	fx.Teardown()
	if closed != 1 {
		t.Errorf("OnClosed fired %d times after teardown, want exactly 1", closed)
	}
	if d.destroyed != 1 {
		t.Errorf("destroyed %d times after teardown, want exactly 1", d.destroyed)
	}
	// A tick after teardown runs nothing: the surface is gone.
	if _, ok := clock.Next(anim.PaceTimer); ok {
		t.Error("canceled tween still holds a wake deadline")
	}
	// Teardown is idempotent.
	fx.Teardown()
	if d.destroyed != 1 {
		t.Errorf("second teardown destroyed again (%d)", d.destroyed)
	}
}

func TestTeardownWithoutDismissFiresOnce(t *testing.T) {
	clock := anim.NewClock(time.Now)
	d := &recDriver{}
	fx := NewCoordinator(clock, &Profile{}, KindToast, d, movesFully)
	closed := 0
	fx.SetOnDismissed(func() { closed++ })
	// The error path: never opened, never dismissed, surface dies.
	fx.Teardown()
	if closed != 1 || d.destroyed != 1 {
		t.Errorf("teardown: closed = %d destroyed = %d, want 1/1", closed, d.destroyed)
	}
}

func TestEnterFirstFrameAtZeroAndRestAtCompletion(t *testing.T) {
	clock := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })

	d := &recDriver{}
	fx := NewCoordinator(clock, &Profile{}, KindToast, d, movesFully)
	fx.Enter()
	// The first frame is at progress 0 — hidden or offset — applied
	// synchronously, so the surface's first paint can never flash the
	// finished widget.
	if d.reveal != 0 {
		t.Fatalf("first frame reveal = %v, want 0", d.reveal)
	}
	// Enter is idempotent.
	fx.Enter()
	if d.frames != 1 {
		t.Fatalf("second Enter replayed a frame (frames = %d)", d.frames)
	}
	// Drive to rest.
	now := time.Unix(1750000000, 0)
	for steps := 0; ; steps++ {
		if _, ok := clock.Next(anim.PaceTimer); !ok {
			break
		}
		now = now.Add(anim.FrameInterval)
		clock.Tick(now)
		if steps > 1000 {
			t.Fatal("enter tween never landed")
		}
	}
	if d.reveal != 1 {
		t.Errorf("completion reveal = %v, want 1 (rest state)", d.reveal)
	}
	if d.destroyed != 0 {
		t.Error("a completed enter destroyed the surface")
	}
}

func TestInstantPathsRunTheSameMachine(t *testing.T) {
	type instantCase struct {
		name   string
		motion anim.Motion
		setup  func(p *Profile)
	}
	for _, tc := range []instantCase{
		{
			name:   "a clock that runs no motion",
			motion: anim.MotionNone,
			setup:  func(*Profile) {},
		},
		{
			name:   "profile toggle (SetEnabled(false))",
			motion: anim.MotionFull,
			setup:  func(p *Profile) { p.SetEnabled(false) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := anim.NewClock(time.Now)
			clock.SetMotion(tc.motion)
			var p Profile
			tc.setup(&p)

			d := &recDriver{}
			fx := NewCoordinator(clock, &p, KindDialog, d, clock.Motion)
			closed := 0
			fx.SetOnDismissed(func() { closed++ })

			fx.Enter()
			if d.reveal != 1 {
				t.Fatalf("instant enter reveal = %v, want 1 at once", d.reveal)
			}
			fx.Dismiss()
			if closed != 1 {
				t.Errorf("instant path fired OnClosed %d times, want exactly 1", closed)
			}
			if d.destroyed != 1 {
				t.Errorf("instant path destroyed %d times, want exactly 1", d.destroyed)
			}
			if !d.sealed {
				t.Error("instant path skipped the input seal")
			}
			// The instant surface holds no wake deadlines: the loop
			// parks immediately after.
			if _, ok := clock.Next(anim.PaceTimer); ok {
				t.Error("instant path left a tween scheduled")
			}
		})
	}
}

func TestPerKindDefaults(t *testing.T) {
	var p Profile
	tooltip, dialog := p.Plan(KindTooltip, anim.MotionFull), p.Plan(KindDialog, anim.MotionFull)
	// Dialogs morph out of their anchor on a spring; tooltips stay a
	// quick fade.
	if dialog.Enter.Spring == nil || dialog.Enter.Visual != anim.VisualGrow || dialog.Exit.Visual != anim.VisualGrow {
		t.Errorf("dialog %+v: want a spring enter that grows, and an exit that shrinks back", dialog)
	}
	if tooltip.Enter.Spring != nil || tooltip.Enter.Duration <= 0 || tooltip.Enter.Visual != anim.VisualFade || tooltip.Exit.Visual != anim.VisualFade {
		t.Errorf("tooltip %+v: want a short tween fade", tooltip)
	}
	if dialog.Exit.Duration <= 0 || dialog.Exit.Spring != nil {
		t.Errorf("dialog exit %+v: want a short tween", dialog.Exit)
	}
	// Reduced motion (the theme's switch) is a short fade, no movement;
	// the profile toggle and MotionNone are instant.
	if got := p.Plan(KindDialog, anim.MotionReduced); got.Enter.Visual != anim.VisualFade || got.Exit.Visual != anim.VisualFade || got.Enter.Spring != nil || got.Enter.Duration <= 0 || got.Enter.Duration > 100*time.Millisecond {
		t.Errorf("reduced-motion plan = %+v, want a short plain fade", got)
	}
	if got := p.Plan(KindDialog, anim.MotionNone); got.Enter.moves() || got.Exit.moves() {
		t.Errorf("instant plan = %+v, want no motion", got)
	}
}

// Menus and popovers open and close at once, asking for no frame, under
// every motion and whatever the other surfaces do, until the app styles
// them; its style then plays both ways, and as a fade under reduced
// motion.
func TestMenusStandStillUntilTheAppStylesThem(t *testing.T) {
	for _, motion := range []anim.Motion{anim.MotionFull, anim.MotionReduced, anim.MotionNone} {
		for name, setup := range map[string]func(*Profile){
			"unset":              func(*Profile) {},
			"surface motion on":  func(p *Profile) { p.SetEnabled(true) },
			"surface motion off": func(p *Profile) { p.SetEnabled(false) },
		} {
			clock := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })
			clock.SetMotion(motion)
			var p Profile
			setup(&p)
			d := &recDriver{}
			fx := NewCoordinator(clock, &p, KindMenu, d, clock.Motion)
			fx.Enter()
			if d.reveal != 1 || clock.Active() {
				t.Errorf("%s, motion %v: opened at %v, animating %v; want at rest at once", name, motion, d.reveal, clock.Active())
			}
			fx.Dismiss()
			if d.destroyed != 1 || clock.Active() {
				t.Errorf("%s, motion %v: destroyed %d times on dismissal, animating %v; want gone at once", name, motion, d.destroyed, clock.Active())
			}
		}
	}

	for _, motion := range []anim.Motion{anim.MotionFull, anim.MotionReduced} {
		clock := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })
		clock.SetMotion(motion)
		var p Profile
		p.SetStyle(KindMenu, Style{Enter: Spec{Duration: 200 * time.Millisecond}, Exit: Spec{Duration: 100 * time.Millisecond}})
		d := &recDriver{}
		fx := NewCoordinator(clock, &p, KindMenu, d, clock.Motion)
		fx.Enter()
		if !clock.Active() {
			t.Errorf("motion %v: a styled menu opened without its animation", motion)
		}
		driveClock(t, clock, nil)
		fx.Dismiss()
		if !clock.Active() || d.destroyed != 0 {
			t.Errorf("motion %v: a styled menu closed without its animation", motion)
		}
	}
}

// driveClock steps the pinned animation clock until nothing runs.
func driveClock(t *testing.T, clock *anim.Clock, onFrame func()) {
	t.Helper()
	now := time.Unix(1750000000, 0)
	for steps := 0; ; steps++ {
		if _, ok := clock.Next(anim.PaceTimer); !ok {
			return
		}
		now = now.Add(anim.FrameInterval)
		clock.Tick(now)
		if onFrame != nil {
			onFrame()
		}
		if steps > 2000 {
			t.Fatal("the motion never settled")
		}
	}
}

// A toast's spring enter swells past rest, settles exactly at it, and
// morphs all the way; reduced motion only fades.
func TestSpringEnterOvershootsAndSettles(t *testing.T) {
	clock := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })
	d := &recDriver{}
	fx := NewCoordinator(clock, &Profile{}, KindToast, d, movesFully)
	fx.Enter()
	peak := 0.0
	driveClock(t, clock, func() { peak = max(peak, d.reveal) })
	if peak <= 1 || d.reveal != 1 || d.visual != anim.VisualGrow {
		t.Errorf("peak %v, rest %v, visual %v: want an overshoot settling at exactly 1, growing", peak, d.reveal, d.visual)
	}

	reduced := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })
	d = &recDriver{}
	fx = NewCoordinator(reduced, &Profile{}, KindToast, d, fadesOnly)
	fx.Enter()
	driveClock(t, reduced, nil)
	if d.reveal != 1 || d.visual != anim.VisualFade || d.frames < 3 {
		t.Errorf("reduced motion: rest %v, visual %v over %d frames; want a plain fade over a few frames", d.reveal, d.visual, d.frames)
	}
}

// Dismissing mid-enter reverses from where the surface is: the exit's
// first frame starts at the enter's last reveal, not at rest.
func TestDismissMidEnterReverses(t *testing.T) {
	clock := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })
	d := &recDriver{}
	fx := NewCoordinator(clock, &Profile{}, KindDialog, d, movesFully)
	fx.Enter()
	now := time.Unix(1750000000, 0)
	for range 4 {
		now = now.Add(anim.FrameInterval)
		clock.Tick(now)
	}
	mid := d.reveal
	if mid <= 0 || mid >= 1 {
		t.Fatalf("mid-enter reveal %v, want a fraction", mid)
	}
	fx.Dismiss()
	now = now.Add(anim.FrameInterval)
	clock.Tick(now)
	if d.reveal >= mid || d.reveal <= 0 {
		t.Errorf("first exit frame at %v from %v: want it heading down from the mid-enter reveal", d.reveal, mid)
	}
	driveClock(t, clock, nil)
	if d.destroyed != 1 {
		t.Errorf("destroyed %d times, want once", d.destroyed)
	}
}

// A kind the app styled keeps its profile with the toggle off, its
// zero profile opens at once whatever the toggle says, and the toggle
// coming back on brings the defaults of the kinds it did not style
// back.
func TestSetStyleOverridesTheDefault(t *testing.T) {
	var p Profile
	own := Style{Enter: Spec{Duration: 5 * time.Millisecond, Easing: anim.Linear}, Exit: Spec{Duration: 5 * time.Millisecond, Visual: anim.VisualLift}, From: 0.4}
	p.SetStyle(KindDialog, own)
	if got := p.Plan(KindDialog, anim.MotionFull); !sameStyle(got, own) {
		t.Errorf("styled plan = %+v, want %+v", got, own)
	}
	p.SetEnabled(false)
	if got := p.Plan(KindDialog, anim.MotionFull); !sameStyle(got, own) {
		t.Errorf("styled plan with the toggle off = %+v, want the app's %+v", got, own)
	}
	if got := p.Plan(KindOverlay, anim.MotionFull); got.Enter.moves() || got.Exit.moves() {
		t.Errorf("unstyled plan with the toggle off = %+v, want no motion", got)
	}
	p.SetEnabled(true)
	if got := p.Plan(KindOverlay, anim.MotionFull); !sameStyle(got, Defaults[KindOverlay]) {
		t.Errorf("unstyled plan with the toggle back on = %+v, want the default", got)
	}
	p.SetStyle(KindDialog, Style{})
	if got := p.Plan(KindDialog, anim.MotionFull); got.Enter.moves() || got.Exit.moves() {
		t.Errorf("zero style plan = %+v, want no motion with the toggle on", got)
	}
}

// Two profiles in one process are two applications' motion: one
// styling a kind or turning its surface motion off leaves the other on
// the defaults.
func TestProfilesDoNotShareMotion(t *testing.T) {
	var styled, still, plain Profile
	own := Style{Enter: Spec{Duration: 5 * time.Millisecond, Easing: anim.Linear}, From: 0.4}
	styled.SetStyle(KindMenu, own)
	still.SetEnabled(false)
	if got := styled.Plan(KindMenu, anim.MotionFull); !sameStyle(got, own) {
		t.Errorf("styled profile's plan = %+v, want its own %+v", got, own)
	}
	if got := still.Plan(KindMenu, anim.MotionFull); got.Enter.moves() || got.Exit.moves() {
		t.Errorf("still profile's plan = %+v, want no motion", got)
	}
	if got := plain.Plan(KindMenu, anim.MotionFull); !sameStyle(got, Defaults[KindMenu]) {
		t.Errorf("plain profile's menu plan = %+v, want the default, not another profile's style", got)
	}
	if got := styled.Plan(KindOverlay, anim.MotionFull); !sameStyle(got, Defaults[KindOverlay]) {
		t.Errorf("styled profile's overlay plan = %+v, want the default, not another profile's toggle", got)
	}
	if got := plain.Plan(KindOverlay, anim.MotionFull); !sameStyle(got, Defaults[KindOverlay]) {
		t.Errorf("plain profile's overlay plan = %+v, want the default, not another profile's toggle", got)
	}
}

// Reduced motion keeps an app's durations and fades both ways, a lift
// or growth dropped; KindStill and MotionNone never move, styled or
// not.
func TestStyledPlanUnderReducedMotionAndStill(t *testing.T) {
	var p Profile
	own := Style{Enter: Spec{Duration: 300 * time.Millisecond, Visual: anim.VisualGrow}, Exit: Spec{Duration: 200 * time.Millisecond, Visual: anim.VisualLift}, From: 0.4}
	p.SetStyle(KindMenu, own)
	if got := p.Plan(KindMenu, anim.MotionFull); got.Enter.Visual != anim.VisualGrow || got.Exit.Visual != anim.VisualLift {
		t.Errorf("styled plan = %+v, want the app's grow in and lift out", got)
	}
	got := p.Plan(KindMenu, anim.MotionReduced)
	if got.Enter.Visual != anim.VisualFade || got.Exit.Visual != anim.VisualFade || got.Enter.Duration != own.Enter.Duration || got.Exit.Duration != own.Exit.Duration || got.From != own.From {
		t.Errorf("reduced styled plan = %+v, want the app's durations as a plain fade", got)
	}
	p.SetStyle(KindStill, own)
	if got := p.Plan(KindStill, anim.MotionFull); got.Enter.moves() || got.Exit.moves() {
		t.Errorf("still plan = %+v, want no motion even when styled", got)
	}
	if got := p.Plan(KindMenu, anim.MotionNone); got.Enter.moves() || got.Exit.moves() {
		t.Errorf("instant styled plan = %+v, want no motion", got)
	}
}

// A styled enter with a From above zero shows the surface on its first
// frame: synchronously at From, rising to rest over the duration; a
// zero duration lands at rest before Enter returns.
func TestStyledEnterStartsAtFrom(t *testing.T) {
	var p Profile
	p.SetStyle(KindMenu, Style{Enter: Spec{Duration: 400 * time.Millisecond, Easing: anim.Linear, Visual: anim.VisualGrow}, From: 0.4})
	clock := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })
	d := &recDriver{}
	fx := NewCoordinator(clock, &p, KindMenu, d, movesFully)
	fx.Enter()
	if d.events[0] != "frame 0.400" || fx.Reveal() != 0.4 {
		t.Fatalf("first frame %v reveal %v, want 0.4", d.events, fx.Reveal())
	}
	frames := 0
	driveClock(t, clock, func() {
		frames++
		if d.reveal < 0.4 {
			t.Errorf("a frame fell below From: %v", d.reveal)
		}
	})
	if d.reveal != 1 || frames < 10 {
		t.Errorf("rest %v after %d frames, want 1 after a 400ms rise", d.reveal, frames)
	}

	p.SetStyle(KindMenu, Style{From: 0.4})
	instant := anim.NewClock(time.Now)
	d = &recDriver{}
	NewCoordinator(instant, &p, KindMenu, d, movesFully).Enter()
	if d.reveal != 1 || instant.Active() {
		t.Errorf("zero duration: reveal %v, clock active %v; want rest inside Enter", d.reveal, instant.Active())
	}
}

// Each direction draws its own visual: a growing enter grows on every
// frame, the lifting exit lifts on every frame from the first, and the
// visual a driver reads back follows the direction running.
func TestEachDirectionAppliesItsOwnVisual(t *testing.T) {
	var p Profile
	p.SetStyle(KindMenu, Style{
		Enter: Spec{Duration: 100 * time.Millisecond, Easing: anim.Linear, Visual: anim.VisualGrow},
		Exit:  Spec{Duration: 100 * time.Millisecond, Easing: anim.Linear, Visual: anim.VisualLift},
	})
	clock := anim.NewClock(func() time.Time { return time.Unix(1750000000, 0) })
	d := &recDriver{}
	fx := NewCoordinator(clock, &p, KindMenu, d, movesFully)
	fx.Enter()
	driveClock(t, clock, func() {
		if d.visual != anim.VisualGrow {
			t.Errorf("an enter frame drew %v, want the enter's growth", d.visual)
		}
	})
	if _, v := fx.Visual(); v != anim.VisualGrow || d.reveal != 1 {
		t.Fatalf("at rest: visual %v reveal %v, want the enter's growth at 1", v, d.reveal)
	}
	fx.Dismiss()
	if _, v := fx.Visual(); v != anim.VisualLift {
		t.Errorf("dismissed: visual %v, want the exit's lift", v)
	}
	exitFrames := 0
	driveClock(t, clock, func() {
		exitFrames++
		if d.visual != anim.VisualLift {
			t.Errorf("an exit frame drew %v, want the exit's lift", d.visual)
		}
	})
	if exitFrames == 0 || d.destroyed != 1 {
		t.Errorf("exit ran %d frames, destroyed %d times; want a lifting exit, then one destroy", exitFrames, d.destroyed)
	}
}

func movesFully() anim.Motion { return anim.MotionFull }

func fadesOnly() anim.Motion { return anim.MotionReduced }
