package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"

	"github.com/stubbedev/lys/ui/anim"
)

// gestureProbe is a leaf that records and claims gestures of one kind.
type gestureProbe struct {
	node
	kind GestureKind
	got  []Gesture
}

func (g *gestureProbe) Measure(axis Axis, forSize int) Sizes {
	return FixedSizes(Size{W: 100, H: 100}.Along(axis))
}
func (g *gestureProbe) HitTest(p Point) Widget { return g.HitLeaf(g, p) }
func (g *gestureProbe) Paint(*render.Canvas)   {}
func (g *gestureProbe) Gesture(e Gesture) bool {
	if e.Kind != g.kind {
		return false
	}
	g.got = append(g.got, e)
	return true
}

// touchFixture lays root out at 200x200 behind a tracker.
func touchFixture(root Widget, owner anim.Owner) *TouchTracker {
	SizeWithin(root, Size{W: 200, H: 200})
	root.Arrange(render.Rect{W: 200, H: 200})
	return &TouchTracker{Router: &Router{Root: root}, Owner: owner}
}

// A tap clicks, a drag past the slop moves without long-pressing, and
// a cancelled contact never clicks.
func TestTouchTapAndCancel(t *testing.T) {
	face := goldenFace(t)
	b := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Tap", DarkTheme().Text), 8, 4)
	clicks := 0
	b.OnClick = func() { clicks++ }
	tr := touchFixture(b, anim.NewClock(time.Now))
	tr.Down(1, Point{X: 10, Y: 10}, NoInputTime)
	tr.Up(1, NoInputTime)
	if clicks != 1 {
		t.Fatalf("a tap clicked %d times", clicks)
	}
	tr.Down(2, Point{X: 10, Y: 10}, NoInputTime)
	tr.Cancel()
	tr.Up(2, NoInputTime)
	if clicks != 1 {
		t.Error("a cancelled contact clicked")
	}
}

// Two taps pair into a double click by their contacts' own event
// times, as two clicks do: within the double-click window they pair,
// past it or without timestamps each tap clicks.
func TestTouchDoubleTapPairsByEventTime(t *testing.T) {
	const first = InputTime(10 * time.Second)
	cases := []struct {
		name            string
		at1, at2        InputTime
		clicks, doubles int
	}{
		{"within the window by event time", first, first + InputTime(100*time.Millisecond), 1, 1},
		{"past the window by event time", first, first + InputTime(time.Second), 2, 0},
		{"without timestamps", NoInputTime, NoInputTime, 2, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &doubleStub{inputStub: inputStub{nat: Size{W: 20, H: 20}}}
			tr := touchFixture(a, anim.NewClock(time.Now))
			p := Point{X: 5, Y: 5}
			tr.Down(1, p, c.at1)
			tr.Up(1, c.at1)
			tr.Down(2, p, c.at2)
			tr.Up(2, c.at2)
			if a.clicks != c.clicks || a.doubles != c.doubles {
				t.Errorf("clicks = %d, doubles = %d, want %d and %d", a.clicks, a.doubles, c.clicks, c.doubles)
			}
		})
	}
}

// Holding still past the delay offers a long press; a claimer cancels
// the click, a moved contact never long-presses.
func TestTouchLongPress(t *testing.T) {
	c := pinAnimClock(t)
	probe := &gestureProbe{kind: GestureLongPress}
	tr := touchFixture(probe, c.clock)
	tr.Down(1, Point{X: 50, Y: 50}, NoInputTime)
	c.set(c.now().Add(longPressDelay + time.Millisecond))
	c.drive()
	tr.Up(1, NoInputTime)
	if len(probe.got) != 1 || probe.got[0].At != (Point{X: 50, Y: 50}) {
		t.Fatalf("long presses = %+v", probe.got)
	}
	tr.Down(2, Point{X: 50, Y: 50}, NoInputTime)
	tr.Motion(2, Point{X: 80, Y: 50})
	c.drive()
	tr.Up(2, NoInputTime)
	if len(probe.got) != 1 {
		t.Error("a moving contact long-pressed")
	}
}

// Two contacts pinch for a claimer: scale and rotation relative to the
// start, the gesture ending with the first lift.
func TestTouchPinch(t *testing.T) {
	probe := &gestureProbe{kind: GesturePinch}
	tr := touchFixture(probe, anim.NewClock(time.Now))
	tr.Down(1, Point{X: 40, Y: 50}, NoInputTime)
	tr.Down(2, Point{X: 60, Y: 50}, NoInputTime)
	tr.Motion(2, Point{X: 80, Y: 50})
	tr.Up(1, NoInputTime)
	tr.Up(2, NoInputTime)
	g := probe.got
	if len(g) != 3 || g[0].Phase != GestureBegin || g[2].Phase != GestureEnd {
		t.Fatalf("pinch events: %+v", g)
	}
	if g[1].Scale != 2 || g[1].Rotation != 0 || g[1].At != (Point{X: 60, Y: 50}) {
		t.Errorf("pinch update: %+v", g[1])
	}
}

// Without a pinch claimer two fingers scroll: content follows the
// fingers, and the lift hands the gesture to the kinetic glide.
func TestTouchTwoFingerScroll(t *testing.T) {
	c := pinAnimClock(t)
	s := NewScroll(NewSpacer(200, 2000))
	tr := touchFixture(s, c.clock)
	s.SetOffset(0, 500)
	tr.Down(1, Point{X: 80, Y: 100}, NoInputTime)
	tr.Down(2, Point{X: 120, Y: 100}, NoInputTime)
	tr.Motion(1, Point{X: 80, Y: 140})
	tr.Motion(2, Point{X: 120, Y: 140})
	if _, y := s.Offset(); y >= 500 {
		t.Errorf("dragging down scrolled to %d, want toward the top", y)
	}
	tr.Up(1, NoInputTime)
	if tr.Router.pixelTarget != nil {
		t.Error("the scroll gesture did not end on the lift")
	}
}

// A touchpad swipe pans a carousel and snaps.
func TestCarouselSwipe(t *testing.T) {
	face := goldenFace(t)
	car := NewCarousel(TextFace{Font: face, Px: 14})
	for range 3 {
		car.Append(NewSpacer(200, 100))
	}
	r := &Router{Root: car}
	SizeWithin(car, Size{W: 200, H: 100})
	car.Arrange(render.Rect{W: 200, H: 100})
	at := Point{X: 100, Y: 50}
	r.Gesture(Gesture{Kind: GestureSwipe, Phase: GestureBegin, At: at, Fingers: 3})
	r.Gesture(Gesture{Kind: GestureSwipe, Phase: GestureUpdate, At: at, DX: -150})
	r.Gesture(Gesture{Kind: GestureSwipe, Phase: GestureEnd, At: at})
	if car.Page() != 1 {
		t.Errorf("swiped to page %d, want 1", car.Page())
	}
}

func TestATouchDownAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	c := pinAnimClock(t)
	b := NewButton(NewLabel(TextFace{Font: goldenFace(t), Px: 14}, "Tap", DarkTheme().Text), 8, 4)
	c.host(t, b)
	tr := touchFixture(b, c.clock)
	tap := func() {
		tr.Down(1, Point{X: 10, Y: 10}, NoInputTime)
		tr.Up(1, NoInputTime)
	}
	tap()
	if allocs := testing.AllocsPerRun(100, tap); allocs != 0 {
		t.Errorf("a touch down and up allocates %v times, want 0", allocs)
	}
	tr.Down(1, Point{X: 10, Y: 10}, NoInputTime)
	if !c.scheduled() {
		t.Error("a touch down armed no long press")
	}
}
