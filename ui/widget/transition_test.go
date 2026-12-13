package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"

	"github.com/stubbedev/lys/ui/anim"
)

// A `transition` covering background-color animates the change: the
// color moves over the duration (the paint reads the interpolated
// value from the cache) and settles exactly on the target.
func TestBackgroundTransition(t *testing.T) {
	c := pinAnimClock(t)
	loadCSS(t, `button { background-color: #000000; transition: background-color 200ms; } button:hover { background-color: #ffffff; }`)
	b := NewButton(NewSpacer(0, 0), 0, 0)
	c.arrangeTree(t, b, 100, 40)
	if got := b.style(b).Background; got != render.RGB(0, 0, 0) {
		t.Fatalf("resting background %#08x, want black", uint32(got))
	}

	b.SetHovered(true)
	_ = b.style(b) // the frame's style pass launches the tween
	c.step()
	mid := b.style(b).Background
	if mid == render.RGB(0, 0, 0) || mid == render.RGB(255, 255, 255) {
		t.Fatalf("hover background %#08x mid-flight, want it moving between the ends", uint32(mid))
	}
	for c.step() {
	}
	if got := b.style(b).Background; got != render.RGB(255, 255, 255) {
		t.Fatalf("settled hover background %#08x, want white", uint32(got))
	}

	b.SetHovered(false)
	_ = b.style(b)
	for c.step() {
	}
	if got := b.style(b).Background; got != render.RGB(0, 0, 0) {
		t.Fatalf("settled rest background %#08x, want black", uint32(got))
	}
}

// A change without a transition applies at once, and so does every
// change while animations are off (the reduced-motion switch).
func TestBackgroundTransitionOff(t *testing.T) {
	c := pinAnimClock(t)
	loadCSS(t, `button { background-color: #000000; } button:hover { background-color: #ffffff; }`)
	b := NewButton(NewSpacer(0, 0), 0, 0)
	c.arrangeTree(t, b, 100, 40)
	b.SetHovered(true)
	if got := b.style(b).Background; got != render.RGB(255, 255, 255) {
		t.Fatalf("unstyled hover background %#08x, want white at once", uint32(got))
	}

	loadCSS(t, `button { background-color: #000000; transition: background-color 200ms; } button:hover { background-color: #ffffff; }`)
	restore := anim.SetInstant(true)
	defer restore()
	b.SetHovered(false)
	if got := b.style(b).Background; got != render.RGB(0, 0, 0) {
		t.Fatalf("instant-mode rest background %#08x, want black at once", uint32(got))
	}
}

// hoverDamage hovers a button styled by css and steps the clock until
// the transition settles, counting the frames that damaged it, and
// returns the background it settles on.
func hoverDamage(t *testing.T, css string) (damaged int, settled render.Color) {
	t.Helper()
	c := pinAnimClock(t)
	loadCSS(t, css)
	b := NewButton(NewSpacer(0, 0), 0, 0)
	c.frame(t, b, 100, 40)
	CollectDamage(b)
	b.SetHovered(true)
	_ = b.style(b)
	CollectDamage(b)
	for c.step() {
		if _, any := CollectDamage(b); any {
			damaged++
		}
	}
	return damaged, b.style(b).Background
}

func TestADelayedTransitionDamagesNothingThroughItsDelay(t *testing.T) {
	damaged, settled := hoverDamage(t, `button { background-color: #000000; transition: background-color 100ms linear 500ms; } button:hover { background-color: #ffffff; }`)
	if settled != render.RGB(255, 255, 255) {
		t.Fatalf("settled background %#08x, want white", uint32(settled))
	}
	if damaged > 8 {
		t.Errorf("a 100ms transition after a 500ms delay damaged %d frames, want only its 100ms of motion", damaged)
	}
}

func TestASteppedTransitionDamagesOnlyItsSteps(t *testing.T) {
	damaged, settled := hoverDamage(t, `button { background-color: #000000; transition: background-color 1s steps(2); } button:hover { background-color: #ffffff; }`)
	if settled != render.RGB(255, 255, 255) {
		t.Fatalf("settled background %#08x, want white", uint32(settled))
	}
	if damaged == 0 || damaged > 3 {
		t.Errorf("a steps(2) transition damaged %d frames, want only its steps", damaged)
	}
}

func TestASmoothTransitionDamagesEveryFrame(t *testing.T) {
	damaged, settled := hoverDamage(t, `button { background-color: #000000; transition: background-color 200ms linear; } button:hover { background-color: #ffffff; }`)
	if settled != render.RGB(255, 255, 255) {
		t.Fatalf("settled background %#08x, want white", uint32(settled))
	}
	if damaged < 11 {
		t.Errorf("a 200ms linear transition damaged %d frames, want every frame of its motion", damaged)
	}
}

func TestAllocBudgetTransitionedHoverToggle(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	c := pinAnimClock(t)
	loadCSS(t, `button { background-color: #000000; transition: background-color 200ms; } button:hover { background-color: #ffffff; }`)
	b := NewButton(NewSpacer(0, 0), 0, 0)
	c.frame(t, b, 100, 40)
	on := false
	toggle := func() {
		on = !on
		b.SetHovered(on)
		_ = b.style(b)
	}
	toggle()
	toggle()
	const budget = 5
	if allocs := testing.AllocsPerRun(50, toggle); allocs > budget {
		t.Errorf("a transitioned hover toggle allocates %v allocs/op, budget %d", allocs, budget)
	}
}

func TestANegativeDelayStartsTheTransitionPartway(t *testing.T) {
	c := pinAnimClock(t)
	loadCSS(t, `button { background-color: #000000; transition: background-color 200ms linear -100ms; } button:hover { background-color: #ffffff; }`)
	b := NewButton(NewSpacer(0, 0), 0, 0)
	c.frame(t, b, 100, 40)
	b.SetHovered(true)
	if got := b.style(b).Background; got.R() < 120 || got.R() > 136 {
		t.Fatalf("background %#08x as the transition starts, want it halfway", uint32(got))
	}
	ticks := 0
	for c.step() {
		ticks++
	}
	if got := b.style(b).Background; got != render.RGB(255, 255, 255) || ticks > 8 {
		t.Errorf("settled on %#08x after %d ticks, want white after the remaining 100ms", uint32(got), ticks)
	}
}
