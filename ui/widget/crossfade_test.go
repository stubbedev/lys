package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
)

var (
	fadeRed  = render.RGB(255, 0, 0)
	fadeBlue = render.RGB(0, 0, 255)
)

// fadeScene is a crossfade over a solid 40x20 leaf at (20, 20), red,
// painted as a window paints its frames: onto one canvas of the given
// device scale, which keeps what the frames before left.
type fadeScene struct {
	f    *Crossfade
	leaf *solidLeaf
	data []byte
	num  int
}

func newFadeScene(t *testing.T, c *animClock) *fadeScene {
	t.Helper()
	leaf := &solidLeaf{sz: Size{W: 40, H: 20}, col: fadeRed}
	f := NewCrossfade(leaf)
	c.host(t, f)
	SizeWithin(f, Size{W: 80, H: 60})
	f.Arrange(render.Rect{X: 20, Y: 20, W: 40, H: 20})
	s := &fadeScene{f: f, leaf: leaf, data: make([]byte, render.Stride(160)*120), num: 1}
	s.paint()
	return s
}

func (s *fadeScene) paint() {
	cv := render.NewScaled(s.data, render.Stride(160), 80*s.num, 60*s.num, render.DeviceScale{Num: s.num, Denom: 1})
	cv.Clear(cv.Rect(), revealBG)
	s.f.Paint(cv)
}

// at is the device pixel (x, y).
func (s *fadeScene) at(x, y int) render.Color {
	return render.ColorFromBytes(s.data[y*render.Stride(160)+x*4:])
}

// A fade starts on the frame kept and ends on the child as it
// paints now, the two mixed along the way.
func TestACrossfadeDissolvesTheFrameItKeptIntoTheChild(t *testing.T) {
	c := pinAnimClock(t)
	s := newFadeScene(t, c)
	s.f.Keep()
	s.paint()
	s.leaf.col = fadeBlue
	s.f.Fade(100 * time.Millisecond)
	if !s.f.Fading() {
		t.Fatal("a fade over a painted frame is not under way")
	}
	s.paint()
	if got := s.at(40, 30); got != fadeRed {
		t.Errorf("the fade's first frame shows %v, want the frame it fades from, %v", got, fadeRed)
	}
	advance(c, 30*time.Millisecond)
	s.paint()
	if got := s.at(40, 30); got.R() == 0 || got.B() == 0 {
		t.Errorf("mid-fade shows %v, want red and blue mixed", got)
	}
	advance(c, 100*time.Millisecond)
	s.paint()
	if got := s.at(40, 30); got != fadeBlue || s.f.Fading() {
		t.Errorf("after the fade it shows %v, fading %v; want the child, %v, at rest", got, s.f.Fading(), fadeBlue)
	}
}

// Nothing fades without a frame kept, for no time, or with fades off:
// the child shows as it paints at once, and no kept frame stays behind.
func TestACrossfadeWithNothingToFadeSwitchesAtOnce(t *testing.T) {
	unpainted := NewCrossfade(&solidLeaf{sz: Size{W: 40, H: 20}, col: fadeRed})
	unpainted.Keep()
	unpainted.Fade(100 * time.Millisecond)
	if unpainted.Fading() || unpainted.keeping {
		t.Error("a crossfade that never painted keeps a frame or fades")
	}
	for _, c := range []struct {
		name string
		keep bool
		fade func(*Crossfade)
	}{
		{"nothing kept", false, func(f *Crossfade) { f.Fade(100 * time.Millisecond) }},
		{"no time", true, func(f *Crossfade) { f.Fade(0) }},
		{"fades off", true, func(f *Crossfade) {
			f.AnimationClock().SetMotion(anim.MotionNone)
			f.Fade(100 * time.Millisecond)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			clock := pinAnimClock(t)
			s := newFadeScene(t, clock)
			if c.keep {
				s.f.Keep()
				s.paint()
			}
			s.leaf.col = fadeBlue
			c.fade(s.f)
			s.paint()
			if got := s.at(40, 30); got != fadeBlue || s.f.Fading() || s.f.kept.layer != nil {
				t.Errorf("it shows %v, fading %v, a frame kept %v; want the child, %v, at once", got, s.f.Fading(), s.f.kept.layer != nil, fadeBlue)
			}
		})
	}
}

// A crossfade that shrinks as its child changes fades the frame it
// kept about its centre, clipped to its new bounds.
func TestACrossfadeFadesAboutItsCentre(t *testing.T) {
	c := pinAnimClock(t)
	s := newFadeScene(t, c)
	s.f.Keep()
	s.paint()
	s.leaf.col = fadeBlue
	s.f.Fade(100 * time.Millisecond)
	s.f.Arrange(render.Rect{X: 30, Y: 25, W: 20, H: 10})
	s.paint()
	if got := s.at(30, 25); got != fadeRed {
		t.Errorf("the shrunk crossfade's corner shows %v, want the kept frame's middle, %v", got, fadeRed)
	}
	if got := s.at(25, 22); got != revealBG {
		t.Errorf("past the shrunk crossfade it shows %v, want what lies under it, %v", got, revealBG)
	}
}

// A fade asked for mid-fade starts from what shows then, the two frames
// mixed, rather than going back to the first.
func TestACrossfadeAskedAgainStartsFromWhatShows(t *testing.T) {
	c := pinAnimClock(t)
	s := newFadeScene(t, c)
	s.f.Keep()
	s.paint()
	s.leaf.col = fadeBlue
	s.f.Fade(100 * time.Millisecond)
	s.paint()
	advance(c, 30*time.Millisecond)
	s.paint()
	mixed := s.at(40, 30)
	s.f.Keep()
	s.paint()
	s.leaf.col = render.RGB(0, 255, 0)
	s.f.Fade(100 * time.Millisecond)
	s.paint()
	if got := s.at(40, 30); got != mixed {
		t.Errorf("the second fade starts from %v, want what showed, %v", got, mixed)
	}
}

// A frame kept at another scale is not what the next frame would show
// of it: the fade ends and the child shows. Leaving the tree ends a
// fade too.
func TestACrossfadeEndsItsFadeWhenItsFrameGoesStale(t *testing.T) {
	c := pinAnimClock(t)
	s := newFadeScene(t, c)
	s.f.Keep()
	s.paint()
	s.leaf.col = fadeBlue
	s.f.Fade(100 * time.Millisecond)
	s.num = 2
	s.paint()
	if got := s.at(80, 60); got != fadeBlue || s.f.Fading() {
		t.Errorf("at a new scale it shows %v, fading %v; want the child, %v, at rest", got, s.f.Fading(), fadeBlue)
	}

	s = newFadeScene(t, c)
	s.f.Keep()
	s.paint()
	s.leaf.col = fadeBlue
	s.f.Fade(100 * time.Millisecond)
	Detach(s.f)
	if s.f.Fading() {
		t.Error("a crossfade that left the tree still fades")
	}
}

// A scroll under a crossfade at rest moves its pixels; under a fade,
// which paints the frame it fades from over the scroll, it repaints.
func TestAScrollInACrossfadeMovesOnlyWhileItRests(t *testing.T) {
	c := pinAnimClock(t)
	sc, _ := longScroll(t, 2000)
	f := NewCrossfade(sc)
	root := NewBox(Column, 0, 0).Append(f, true)
	c.host(t, root)
	r := render.Rect{W: 800, H: 600}
	buf := make([]byte, render.Stride(r.W)*r.H)
	var damage DamageCollector
	frame := func(y int) []ScrollMove {
		sc.SetOffset(0, y)
		SizeWithin(root, Size{W: r.W, H: r.H})
		root.Arrange(r)
		_, moves, _ := damage.CollectFrame(root)
		PaintRoot(render.New(buf, render.Stride(r.W), r.W, r.H), root)
		return moves
	}
	frame(0)
	if moves := frame(30); len(moves) != 1 || moves[0].DY != -30 {
		t.Errorf("a step under a crossfade at rest moved %+v, want the view moved up by 30", moves)
	}
	f.Keep()
	frame(30)
	f.Fade(100 * time.Millisecond)
	if moves := frame(60); len(moves) != 0 {
		t.Errorf("a step under a fading crossfade moved %+v, want the view repainted", moves)
	}
	advance(c, 200*time.Millisecond)
	frame(60)
	if moves := frame(90); len(moves) != 1 || moves[0].DY != -30 {
		t.Errorf("a step once the fade ended moved %+v, want the view moved up by 30", moves)
	}
}

// A reset crossfade forgets the frame it kept: the fade under way ends,
// and a fade asked for before it paints again fades from nothing.
func TestAResetCrossfadeFadesFromNothingItShowedBefore(t *testing.T) {
	c := pinAnimClock(t)
	s := newFadeScene(t, c)
	s.f.Keep()
	s.paint()
	s.leaf.col = fadeBlue
	s.f.Fade(100 * time.Millisecond)
	s.f.Reset()
	if s.f.Fading() {
		t.Error("a reset crossfade still fades")
	}
	s.f.Fade(100 * time.Millisecond)
	s.paint()
	if got := s.at(40, 30); got != fadeBlue || s.f.Fading() {
		t.Errorf("after a reset it shows %v, fading %v; want the child, %v, at once", got, s.f.Fading(), fadeBlue)
	}
}

// A crossfade copies its pixels only on the paint after Keep: at rest,
// and once a fade ended, it holds no frame.
func TestACrossfadeKeepsAFrameOnlyWhenAsked(t *testing.T) {
	c := pinAnimClock(t)
	s := newFadeScene(t, c)
	for range 3 {
		s.paint()
	}
	if s.f.kept.layer != nil || s.f.from.layer != nil {
		t.Fatal("a crossfade at rest holds a frame")
	}
	s.f.Keep()
	s.paint()
	if s.f.kept.layer == nil {
		t.Fatal("the paint after Keep kept no frame")
	}
	s.f.Fade(100 * time.Millisecond)
	advance(c, 200*time.Millisecond)
	s.paint()
	if s.f.kept.layer != nil || s.f.from.layer != nil {
		t.Error("a crossfade whose fade ended holds a frame")
	}
}

// WhenKept runs at once with no Keep pending, and otherwise on the tick
// after the paint that kept the frame, never before it; a reset runs
// what waits at once.
func TestWhatWaitsForAKeptFrameRunsOnceItIsKept(t *testing.T) {
	c := pinAnimClock(t)
	s := newFadeScene(t, c)
	ran := 0
	s.f.WhenKept(func() { ran++ })
	if ran != 1 {
		t.Fatalf("with no Keep pending WhenKept ran %d times, want at once", ran)
	}
	s.f.Keep()
	s.f.WhenKept(func() { ran++ })
	advance(c, 50*time.Millisecond)
	if ran != 1 {
		t.Fatalf("before the paint that keeps the frame what waits ran")
	}
	s.paint()
	advance(c, 20*time.Millisecond)
	if ran != 2 {
		t.Fatalf("after the frame was kept what waited ran %d times, want once", ran-1)
	}
	s.f.Keep()
	s.f.WhenKept(func() { ran++ })
	s.f.Reset()
	if ran != 3 {
		t.Error("a reset left what waited for a frame waiting")
	}
}
