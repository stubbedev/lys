package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// sizeScene is a column over an 400x400 canvas on a pinned clock, the
// test stepping its frames.
type sizeScene struct {
	*motionScene
}

func newSizeScene(t *testing.T) sizeScene {
	t.Helper()
	s := newMotionScene(t)
	s.data = make([]byte, render.Stride(400)*400)
	s.cv = render.New(s.data, render.Stride(400), 400, 400)
	return sizeScene{s}
}

func (s sizeScene) frame() {
	SizeWithin(s.root, Size{W: 400, H: 400})
	s.root.Arrange(render.Rect{W: 400, H: 400})
	AttachAnimations(&s.clock)
	CollectDamage(s.root)
	s.cv.Clear(s.cv.Rect(), 0)
	s.root.Paint(s.cv)
}

// run steps frames until the clock rests, at most limit, calling each
// after its frame, and reports how many it drew.
func (s sizeScene) run(t *testing.T, limit int, each func(frame int)) int {
	t.Helper()
	for i := range limit {
		if !s.clock.Active() {
			return i
		}
		s.step()
		s.frame()
		each(i)
	}
	t.Fatalf("the clock still runs after %d frames", limit)
	return limit
}

func switchingStack(interpolate bool) *Stack {
	s := NewStack().Add("short", NewSpacer(200, 80)).Add("tall", NewSpacer(320, 300))
	s.SetHomogeneous(false)
	s.SetInterpolateSize(interpolate)
	s.SetTransition(StackCrossfade, 200*time.Millisecond)
	return s
}

// SizeTransitioning names the transitions that move a measured size,
// while they run and inside the tree asked about: an interpolating
// stack's switch, a collapsing revealer's slide and a CSS transition
// of a longhand that lays out; not a switch that jumps, a fade, a
// color transition, nor another tree's transition.
func TestSizeTransitioningIsTheTransitionsThatMoveASize(t *testing.T) {
	s := newSizeScene(t)
	loadCSS(t, `.grows { min-width: 10px; min-height: 10px; transition: min-width 200ms, color 200ms; } .grows.wide { min-width: 100px; }
		.tints { min-width: 10px; min-height: 10px; color: #000000; transition: color 200ms; } .tints.lit { color: #ffffff; }`)
	sized, jumps := switchingStack(true), switchingStack(false)
	slides, fades := NewRevealer(NewSpacer(40, 20)), NewRevealer(NewSpacer(40, 20))
	slides.SetTransition(RevealSlideDown)
	slides.SetCollapse(true)
	fades.SetTransition(RevealFade)
	grows, tints := NewBox(Row, 0, 0), NewBox(Row, 0, 0)
	grows.AddClass("grows")
	tints.AddClass("tints")
	outside := NewBox(Column, 0, 0)
	for _, w := range []Widget{sized, jumps, slides, fades, grows, tints} {
		holder := NewBox(Column, 0, 0)
		holder.Append(w, false)
		s.root.Append(holder, false)
	}
	other := switchingStack(true)
	outside.Append(other, false)
	s.frame()
	t.Cleanup(Host(outside, &s.clock))
	frameOn(t, &s.clock, outside, 400, 400)

	cases := []struct {
		name   string
		w      Widget
		start  func()
		moving bool
	}{
		{"an interpolating switch", sized, func() { sized.Show("tall") }, true},
		{"a switch that jumps", jumps, func() { jumps.Show("tall") }, false},
		{"a collapsing slide", slides, func() { slides.SetRevealed(true) }, true},
		{"a fade", fades, func() { fades.SetRevealed(true) }, false},
		{"a min-width transition", grows, func() { grows.AddClass("wide") }, true},
		{"a color transition", tints, func() { tints.AddClass("lit") }, false},
	}
	for _, c := range cases {
		c.start()
		s.frame()
		var seen, root, others bool
		s.run(t, 120, func(int) {
			seen = seen || SizeTransitioning(c.w)
			root = root || SizeTransitioning(s.root)
			others = others || SizeTransitioning(outside)
		})
		if seen != c.moving || root != c.moving {
			t.Errorf("%s: SizeTransitioning of the widget %v, of its root %v mid-flight, want %v", c.name, seen, root, c.moving)
		}
		if others {
			t.Errorf("%s: a tree it is not in reports a size transition", c.name)
		}
		if SizeTransitioning(s.root) {
			t.Errorf("%s: still reported once it landed", c.name)
		}
	}
	if n := nodeOf(grows); n.transitioning() || n.animatesStyle() {
		t.Error("a CSS transition that landed still counts as running, so its node and its children stop sharing styles")
	}
}

// A card's layout motion follows a size transition inside it frame by
// frame and lands with it, rather than spring after each of its steps
// and trail it; a size that jumps still springs.
func TestALayoutMotionFollowsASizeTransitionInside(t *testing.T) {
	for _, interpolate := range []bool{true, false} {
		s := newSizeScene(t)
		card := NewBox(Column, 0, 0)
		card.SetLayoutMotion(LayoutMotionSmooth)
		stack := switchingStack(interpolate)
		card.Append(stack, false)
		s.root.Append(card, false)
		s.frame()
		s.frame()
		stack.Show("tall")
		s.frame()
		trailed, last := 0, 0
		frames := s.run(t, 240, func(i int) {
			if ShownRect(card) != card.Bounds() {
				trailed++
				last = i
			}
		})
		if got := ShownRect(card); got.H != 300 || got != card.Bounds() {
			t.Fatalf("interpolate %v: the card rests shown at %v, laid out at %v, want 300 tall", interpolate, got, card.Bounds())
		}
		switch {
		case interpolate && trailed != 0:
			t.Errorf("the card trailed the interpolating stack on %d of %d frames, the last at frame %d", trailed, frames, last)
		case interpolate && frames > 26:
			t.Errorf("the switch drew %d frames, want the 200ms tween's 24 and the frame it lands on", frames)
		case !interpolate && trailed == 0:
			t.Error("a card whose size jumped showed its new size at once, want its spring")
		}
	}
}

// A collapsing slide moves its slot from the first frame of a reveal
// and of a hide: its slot eases out over each transition.
func TestACollapsingSlideMovesFromItsFirstFrame(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := collapsingAt(t, c, RevealSlideDown)
	r.SetDuration(150 * time.Millisecond)
	for _, reveal := range []bool{true, false} {
		before := relayout(r).H
		r.SetRevealed(reveal)
		c.step()
		first := relayout(r).H
		if moved := first - before; reveal && moved < 2 || !reveal && moved > -2 {
			t.Errorf("reveal %v: the first frame moved the slot %d -> %d px, want it well under way", reveal, before, first)
		}
		c.drive()
	}
	if h := relayout(r).H; h != 0 {
		t.Errorf("a hidden slide measures %d tall", h)
	}
}

// A transform transition eases its motion over time from where the one
// before left it, exits and reversals alike: a bouncing exit shrinks
// from its first frame instead of playing the entrance's overshoot
// backward, and a reveal reversed midway turns back from where it
// showed the child, without a jump.
func TestARevealersMotionEasesFromWhereItWas(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealBounce)
	r.SetDuration(0)
	r.SetRevealed(true)
	r.SetDuration(200 * time.Millisecond)
	b := r.bounds
	scale := func() float64 {
		m, _, _ := r.transform(b)
		return float64(m.MapBounds(b).W) / float64(b.W)
	}
	r.SetRevealed(false)
	last := scale()
	for c.step() {
		s := scale()
		if s > last+0.01 {
			t.Fatalf("the bouncing exit grew from %.3f to %.3f", last, s)
		}
		last = s
	}

	r.SetTransition(RevealZoom)
	r.SetRevealed(true)
	advance(c, 60*time.Millisecond)
	at := scale()
	r.SetRevealed(false)
	if got := scale(); got != at {
		t.Errorf("the reversal jumped the zoom from %.3f to %.3f", at, got)
	}
	c.step()
	if got := scale(); got > at {
		t.Errorf("reversed, the zoom went on growing from %.3f to %.3f", at, got)
	}
}
