package wallpaper

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/anim"
)

func lastFor(h *harness, d time.Duration) {
	ms := config.AnimationMS(d / time.Millisecond)
	h.s.anims.Wallpaper.EnterDuration = &ms
}

func TestTheTransitionStepsOnceEveryFrame(t *testing.T) {
	h := newHarness(t, config.AnimationFade, "DP-1")
	h.plug("DP-1", 64, 36)
	h.settle()
	const duration, frame = 104 * time.Millisecond, time.Second / 120
	lastFor(h, duration)
	h.show("b.png")
	v := h.s.surfaces["DP-1"].view
	if v.prev == nil || v.progress != 0 {
		t.Fatalf("the crossfade did not start: progress %v", v.progress)
	}
	frames, last := 0, v.progress
	for h.transitioning() {
		if frames++; frames > 100 {
			t.Fatal("the crossfade never ended")
		}
		h.frame(frame)
		if v.progress <= last {
			t.Fatalf("frame %d showed progress %v after %v: a frame without a step", frames, v.progress, last)
		}
		last = v.progress
	}
	if want := int((duration + frame - 1) / frame); frames != want {
		t.Errorf("a %v crossfade at 120 Hz took %d frames, want %d", duration, frames, want)
	}
	if v.progress != 1 || v.prev != nil {
		t.Errorf("the crossfade ended at progress %v holding the old image %v", v.progress, v.prev)
	}
}

func TestAnInstantSwapTakesNoSteps(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kind   config.AnimationType
		motion anim.Motion
	}{
		{"no transition", config.AnimationNone, anim.MotionFull},
		{"no motion", config.AnimationFade, anim.MotionNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.kind, "DP-1")
			h.clock.SetMotion(tc.motion)
			h.plug("DP-1", 64, 36)
			h.settle()
			lastFor(h, 100*time.Millisecond)
			h.show("b.png")
			v := h.s.surfaces["DP-1"].view
			if h.transitioning() || v.progress != 1 || v.prev != nil {
				t.Errorf("the swap left a transition running %v at progress %v holding the old image %v", h.transitioning(), v.progress, v.prev)
			}
		})
	}
}
