package widget

import (
	"testing"
	"time"
)

// blinkWakes runs css's animation on a box for two seconds of the
// clock and counts the wakes the clock asked for and the frames that
// damaged the box, and reports the opacity the box held last in the
// first and in the second half of the second second.
func blinkWakes(t *testing.T, css string) (wakes, damaged int, early, late float64) {
	t.Helper()
	c := pinAnimClock(t)
	loadCSS(t, css)
	b := NewBox(Column, 0, 0)
	b.SetSizeRequest(20, 20)
	c.frame(t, b, 50, 50)
	CollectDamage(b)
	start := c.now()
	early, late = -1, -1
	for c.step() {
		at := c.now().Sub(start)
		if at > 2*time.Second {
			break
		}
		wakes++
		if _, any := CollectDamage(b); any {
			damaged++
		}
		switch {
		case at >= time.Second && at < 1500*time.Millisecond:
			early = b.style(b).Opacity
		case at >= 1500*time.Millisecond && at < 2*time.Second:
			late = b.style(b).Opacity
		}
	}
	return wakes, damaged, early, late
}

func TestABlinkingAnimationWakesOnlyAroundItsSteps(t *testing.T) {
	wakes, damaged, early, late := blinkWakes(t, `@keyframes blink { 0%, 50% { opacity: 1; } 51%, 100% { opacity: 0.3; } }
		box { animation: blink 1s linear infinite; }`)
	t.Logf("two seconds of a blink: %d wakes, %d damaged frames", wakes, damaged)
	if early != 1 || late < 0.29 || late > 0.31 {
		t.Errorf("opacity %v in the first half and %v in the second, want the plateaus' 1 and 0.3", early, late)
	}
	if wakes > 40 {
		t.Errorf("two seconds of a blink woke the clock %d times, want only around its two steps a second", wakes)
	}
	if damaged > wakes || damaged == 0 {
		t.Errorf("%d of %d wakes damaged the box, want the steps' frames only", damaged, wakes)
	}
}

func TestAMovingAnimationStillTicksEveryFrame(t *testing.T) {
	wakes, damaged, _, _ := blinkWakes(t, `@keyframes fade { from { opacity: 1; } to { opacity: 0.3; } }
		box { animation: fade 1s linear infinite; }`)
	if wakes < 100 || damaged < wakes-2 {
		t.Errorf("two seconds of a fade woke the clock %d times and damaged %d frames, want every frame", wakes, damaged)
	}
}

func TestAHeldAnimationValueDamagesNothing(t *testing.T) {
	_, damaged, _, _ := blinkWakes(t, `@keyframes still { from { opacity: 0.6; } to { opacity: 0.6; } }
		box { animation: still 300ms linear infinite; }`)
	if damaged != 0 {
		t.Errorf("an animation holding one value damaged %d frames", damaged)
	}
}
