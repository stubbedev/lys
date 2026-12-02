package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
)

// liftGrowth is how far a lift carries content h tall past each edge.
func liftGrowth(h int) int { return int((LiftScale - 1) / 2 * float64(h)) }

// arrangedRevealer is a 200x100 solid child in a revealer arranged at
// the origin, reserving reserved.
func arrangedRevealer(t *testing.T, reserved ...RevealTransition) *Revealer {
	t.Helper()
	r := NewRevealer(&solidLeaf{sz: Size{W: 200, H: 100}, col: revealFill})
	r.ReserveTransitions(reserved...)
	SizeWithin(r, Size{W: 200, H: 100})
	r.Arrange(render.Rect{W: 200, H: 100})
	return r
}

// A revealer's reach covers every frame of the transitions it reserves:
// a lift it will exit with grows past its bounds before the exit
// starts; a fade reaches no further than the child at rest.
func TestPaintReachCoversReservedTransitions(t *testing.T) {
	lifted := PaintReach(arrangedRevealer(t, RevealFade, RevealLift))
	if want := liftGrowth(100); lifted.Top < want || lifted.Bottom < want || lifted.Left < liftGrowth(200) {
		t.Errorf("a revealer reserving a lift reaches %+v, want at least %dpx above and below", lifted, want)
	}
	if faded := PaintReach(arrangedRevealer(t, RevealFade)); !faded.Zero() {
		t.Errorf("a revealer that only fades reaches %+v past its bounds, want nothing", faded)
	}
	if slid := PaintReach(arrangedRevealer(t, RevealSlideUp)); !slid.Zero() {
		t.Errorf("a slide, clipped to its slot, reaches %+v, want nothing", slid)
	}
}

// What a widget paints outside its bounds counts - an elevation's
// shadow ring - unless a clip between it and the root cuts it.
func TestPaintReachSeesInkInsideClips(t *testing.T) {
	defer SetTheme(DarkTheme())
	blur := DarkTheme().ShadowBlur
	card := NewElevation(&solidLeaf{sz: Size{W: 80, H: 40}})
	box := NewBox(Column, 0, 0)
	box.Append(card, false)
	SizeWithin(box, Size{W: 80, H: 40})
	box.Arrange(render.Rect{W: 80, H: 40})
	if got := PaintReach(box); got.Bottom <= blur {
		t.Errorf("an elevation's shadow reaches %+v, want past its %dpx blur below", got, blur)
	}
	scroll := NewScroll(box)
	SizeWithin(scroll, Size{W: 80, H: 40})
	scroll.Arrange(render.Rect{W: 80, H: 40})
	if got := PaintReach(scroll); !got.Zero() {
		t.Errorf("a shadow inside a scroll reaches %+v past it, want the scroll's clip to hold it", got)
	}
}

// A morph's reach is its motion's: a lift grows content about its
// center, a growth past rest (a spring's overshoot) grows it away from
// its origin edge, and a growth that never passes rest stays inside.
func TestMorphOutsetFollowsTheMotion(t *testing.T) {
	size := Size{W: 200, H: 100}
	if got := MorphOutset(size, render.Insets{}, 0.5, 0, 1, anim.VisualLift); got.Top < liftGrowth(100) || got.Bottom < liftGrowth(100) {
		t.Errorf("a lift reaches %+v, want at least %dpx above and below", got, liftGrowth(100))
	}
	if got := MorphOutset(size, render.Insets{}, 0.5, 0, 1, anim.VisualGrow, anim.VisualFade); !got.Zero() {
		t.Errorf("a growth to rest reaches %+v, want nothing", got)
	}
	over := MorphOutset(size, render.Insets{}, 0.5, 0, 1.2, anim.VisualGrow)
	if over.Top != 0 || over.Bottom == 0 {
		t.Errorf("a growth overshooting from the top edge reaches %+v, want below only", over)
	}
	ink := render.Insets{Bottom: 12}
	if got := MorphOutset(size, ink, 0.5, 0, 1, anim.VisualFade); got != ink {
		t.Errorf("a fade reaches %+v, want the content's own ink %+v", got, ink)
	}
}
