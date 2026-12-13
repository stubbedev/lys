package widget

import (
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/surfx"
)

func motionClock(m anim.Motion) *anim.Clock {
	c := anim.NewClock(time.Now)
	c.SetMotion(m)
	return c
}

func TestThemedMotionIsTheClocksReducedByTheTheme(t *testing.T) {
	t.Cleanup(func() { SetTheme(nil) })
	SetTheme(DarkTheme().WithAnimations(true))
	for _, m := range []anim.Motion{anim.MotionFull, anim.MotionReduced, anim.MotionNone} {
		if got := ThemedMotion(motionClock(m)); got != m {
			t.Errorf("a moving theme on a %d clock: %d", m, got)
		}
	}
	if got := ThemedMotion(NewStack()); got != anim.MotionFull {
		t.Errorf("a widget in no window: %d, want MotionFull", got)
	}
	SetTheme(DarkTheme().WithAnimations(false))
	for m, want := range map[anim.Motion]anim.Motion{anim.MotionFull: anim.MotionReduced, anim.MotionReduced: anim.MotionReduced, anim.MotionNone: anim.MotionNone} {
		if got := ThemedMotion(motionClock(m)); got != want {
			t.Errorf("a still theme on a %d clock: %d, want %d", m, got, want)
		}
	}
}

func TestAReducedMotionPlanFadesWithoutTravel(t *testing.T) {
	var motion surfx.Profile
	moving := motion.Plan(surfx.KindToast, anim.MotionFull)
	if moving.Enter.Spring == nil {
		t.Error("a toast did not spring to begin with")
	}
	plan := motion.Plan(surfx.KindToast, anim.MotionReduced)
	if plan.Enter.Duration <= 0 || plan.Enter.Duration > 500*time.Millisecond || plan.Enter.Spring != nil {
		t.Errorf("reduced enter %+v, want a short plain fade", plan.Enter)
	}
	if plan.Enter.Visual != anim.VisualFade || plan.Exit.Visual != anim.VisualFade {
		t.Error("a surface still grows out of its anchor")
	}
	if plan := motion.Plan(surfx.KindToast, anim.MotionNone); plan.Enter.Duration != 0 || plan.Enter.Spring != nil {
		t.Errorf("enter %+v under MotionNone", plan.Enter)
	}
}

func TestTheMediaFeatureAndMotionTokensFollowSetMediaReducedMotion(t *testing.T) {
	t.Cleanup(func() { SetMediaReducedMotion(false); SetTheme(nil) })
	SetTheme(DarkTheme().WithAnimations(true))
	zeroTokens := func() bool {
		return strings.Contains(themeCSS(Current(), environ().reducedMotion), "lys-duration-medium 0ms")
	}
	if envNow(environ()).Media.ReducedMotion || zeroTokens() {
		t.Fatalf("before: prefers-reduced-motion %v, zero tokens %v", envNow(environ()).Media.ReducedMotion, zeroTokens())
	}
	SetMediaReducedMotion(true)
	if !envNow(environ()).Media.ReducedMotion {
		t.Error("prefers-reduced-motion does not match")
	}
	if !zeroTokens() {
		t.Error("the motion tokens kept their durations")
	}
	SetMediaReducedMotion(false)
	if envNow(environ()).Media.ReducedMotion || zeroTokens() {
		t.Errorf("after: prefers-reduced-motion %v, zero tokens %v", envNow(environ()).Media.ReducedMotion, zeroTokens())
	}
}

func TestReducedMotionTurnsSlidesIntoFades(t *testing.T) {
	r := NewRevealer(NewStack())
	r.SetTransition(RevealSlideDown)
	s := NewStack()
	s.SetTransition(StackSlideLeftRight, time.Second)
	if r.shownTransition() != RevealSlideDown || s.shownTransition() != StackSlideLeftRight {
		t.Fatalf("in no window: %v, %v", r.shownTransition(), s.shownTransition())
	}
	c := motionClock(anim.MotionFull)
	t.Cleanup(Host(r, c))
	t.Cleanup(Host(s, c))
	if r.shownTransition() != RevealSlideDown || s.shownTransition() != StackSlideLeftRight {
		t.Fatalf("on a moving clock: %v, %v", r.shownTransition(), s.shownTransition())
	}
	c.SetMotion(anim.MotionReduced)
	if r.shownTransition() != RevealFade || r.Transition() != RevealSlideDown {
		t.Errorf("revealer draws %v, reports %v", r.shownTransition(), r.Transition())
	}
	if s.shownTransition() != StackCrossfade {
		t.Errorf("stack draws %v", s.shownTransition())
	}
	none := NewRevealer(NewStack())
	none.SetTransition(RevealNone)
	t.Cleanup(Host(none, c))
	if none.shownTransition() != RevealNone {
		t.Errorf("RevealNone draws %v", none.shownTransition())
	}
	c.SetMotion(anim.MotionFull)
	if r.shownTransition() != RevealSlideDown {
		t.Errorf("after the preference: %v", r.shownTransition())
	}
}

func TestEachTreeFollowsTheMotionOfItsOwnClock(t *testing.T) {
	reduced, moving := NewRevealer(NewStack()), NewRevealer(NewStack())
	reduced.SetTransition(RevealSlideDown)
	moving.SetTransition(RevealSlideDown)
	t.Cleanup(Host(reduced, motionClock(anim.MotionReduced)))
	t.Cleanup(Host(moving, motionClock(anim.MotionFull)))
	if reduced.shownTransition() != RevealFade || moving.shownTransition() != RevealSlideDown {
		t.Errorf("the reduced clock's revealer draws %v, the moving clock's %v", reduced.shownTransition(), moving.shownTransition())
	}
}
