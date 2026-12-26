package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

// motionScene is a column of 20px swatches over a 100x120 canvas, with
// a pinned animation clock the test steps.
type motionScene struct {
	clock *anim.Clock
	root  *Box
	data  []byte
	cv    *render.Canvas
	now   time.Time
}

func newMotionScene(t *testing.T) *motionScene {
	t.Helper()
	loadCSS(t, `.sw { min-width: 100px; min-height: 20px; background-color: #ff0000; } .new { background-color: #0000ff; } .moving { -lys-layout-motion: smooth; }`)
	s := &motionScene{root: NewBox(Column, 0, 0), now: time.Unix(1750000000, 0)}
	s.clock = anim.NewClock(func() time.Time { return s.now })
	t.Cleanup(Host(s.root, s.clock))
	s.data = make([]byte, render.Stride(100)*120)
	s.cv = render.New(s.data, render.Stride(100), 100, 120)
	return s
}

func swatch(classes ...string) *Box {
	b := NewBox(Column, 0, 0)
	b.AddClass(append([]string{"sw"}, classes...)...)
	return b
}

func (s *motionScene) frame() {
	SizeWithin(s.root, Size{W: 100, H: 120})
	s.root.Arrange(render.Rect{W: 100, H: 120})
	AttachAnimations(s.clock)
	CollectDamage(s.root)
	s.cv.Clear(s.cv.Rect(), 0)
	s.root.Paint(s.cv)
}

func (s *motionScene) step() {
	s.now = s.now.Add(anim.FrameInterval)
	s.clock.Tick(s.now)
}

func (s *motionScene) red(y int) bool {
	c := render.ColorFromBytes(s.data[y*render.Stride(100)+50*4:])
	return c.A() > 0 && c.R() > 200 && c.B() < 50
}

// A widget the layout moves springs from where it was shown while
// hit-testing at its destination at once; it lands exactly there (#201).
func TestLayoutMotionSpringsToTheNewRect(t *testing.T) {
	s := newMotionScene(t)
	mover := swatch("moving")
	s.root.Append(mover, false)
	s.frame()
	if !s.red(10) {
		t.Fatal("the swatch did not paint at its first rect")
	}
	s.root.InsertAt(0, swatch("new"), false)
	s.frame()
	if !s.red(10) || s.red(30) {
		t.Errorf("first frame after the move: red at old %v, new %v; want still shown at the old rect", s.red(10), s.red(30))
	}
	if s.root.HitTest(Point{X: 50, Y: 30}) != Widget(mover) {
		t.Error("the moving swatch does not hit-test at its destination")
	}
	for range 120 {
		s.step()
		s.frame()
	}
	if s.red(10) || !s.red(30) {
		t.Errorf("settled: red at old %v, new %v; want it at the new rect", s.red(10), s.red(30))
	}
}

// A widget inserted into a shown parent grows in from no height.
func TestLayoutMotionInsertionGrowsIn(t *testing.T) {
	s := newMotionScene(t)
	s.root.Append(swatch(), false)
	s.frame()
	s.root.Append(swatch("moving"), false)
	s.frame()
	if s.red(30) {
		t.Error("the inserted swatch showed whole on its first frame")
	}
	for range 120 {
		s.step()
		s.frame()
	}
	if !s.red(30) {
		t.Error("the inserted swatch never grew in")
	}
}

// Without a motion, or under reduced motion, a move lands at once; the
// stylesheet outranks the programmatic motion.
func TestLayoutMotionOffOrInstant(t *testing.T) {
	for name, tc := range map[string]struct {
		setup func(s *motionScene, w *Box)
	}{
		"no motion": {func(*motionScene, *Box) {}},
		"instant": {func(s *motionScene, w *Box) {
			w.AddClass("moving")
			s.clock.SetMotion(anim.MotionNone)
		}},
		"stylesheet none over programmatic": {func(_ *motionScene, w *Box) {
			w.SetLayoutMotion(LayoutMotionBouncy)
			w.SetInlineStyle("-lys-layout-motion: none;")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newMotionScene(t)
			w := swatch()
			tc.setup(s, w)
			s.root.Append(w, false)
			s.frame()
			s.root.InsertAt(0, swatch("new"), false)
			s.frame()
			if s.red(10) || !s.red(30) {
				t.Errorf("red at old %v, new %v; want it at the new rect at once", s.red(10), s.red(30))
			}
		})
	}
}

// A removed widget with a layout motion paints its way out: shown
// where it was on the first frame after the removal, taking no input
// and no layout space, collapsing until it is gone and released; one
// without a motion leaves at once (#225).
func TestLayoutMotionRemovalPaintsOut(t *testing.T) {
	s := newMotionScene(t)
	leaving := swatch("moving")
	s.root.Append(leaving, false)
	s.root.Append(swatch("new"), false)
	s.frame()
	if !s.red(10) {
		t.Fatal("the swatch did not paint")
	}
	s.root.Remove(leaving)
	s.frame()
	if !s.red(10) {
		t.Error("the removed swatch vanished on the first frame instead of painting out")
	}
	if s.root.HitTest(Point{X: 50, Y: 5}) == Widget(leaving) || len(s.root.Children()) != 1 {
		t.Error("the departing swatch still takes input or counts as a child")
	}
	for range 120 {
		s.step()
		s.frame()
	}
	if s.red(10) || leaving.Parent() != nil || len(s.root.departing) != 0 {
		t.Errorf("settled: red %v, parent %v, departing %d; want gone and released", s.red(10), leaving.Parent(), len(s.root.departing))
	}

	still := swatch()
	s.root.InsertAt(0, still, false)
	s.frame()
	s.root.Remove(still)
	if still.Parent() != nil {
		t.Error("a removed widget without a motion kept its parent")
	}
}

// A departing widget appended elsewhere stops painting out and links
// to its new parent at once.
func TestLayoutMotionRemovalThenReappend(t *testing.T) {
	s := newMotionScene(t)
	w := swatch("moving")
	s.root.Append(w, false)
	s.frame()
	s.root.Remove(w)
	other := NewBox(Column, 0, 0)
	other.Append(w, false)
	SizeWithin(other, Size{W: 100, H: 100})
	if w.Parent() != Widget(other) || len(s.root.departing) != 0 {
		t.Errorf("after re-appending: parent %v, departing %d; want the new box and no departure", w.Parent(), len(s.root.departing))
	}
}

// A card springing to a new size keeps its shadow on the edge it is
// shown at: the card painted at its destination, clipped to the shown
// rect without its ink, lost the shadow until the spring settled, so a
// resizing dropdown's shadow seemed to trail behind it.
func TestLayoutMotionShadowTracksTheShownEdge(t *testing.T) {
	s := newMotionScene(t)
	loadCSS(t, `.card { min-width: 60px; background-color: #ff0000; box-shadow: 0px 0px 0px 6px #00ff00; -lys-layout-motion: smooth; }`)
	card := NewBox(Column, 0, 0)
	card.AddClass("card")
	card.SetSizeRequest(60, 20)
	s.root.AppendAligned(card, false, AlignCenter)
	s.root.SetPadding(render.UniformInsets(10))
	s.frame()
	card.SetSizeRequest(60, 90)
	s.frame()
	for range 3 {
		s.step()
		s.frame()
	}
	c := ShownRect(card)
	if c == card.Bounds() {
		t.Fatal("the card is not mid-motion")
	}
	green := func(x, y int) bool {
		p := render.ColorFromBytes(s.data[y*render.Stride(100)+x*4:])
		return p.G() > 200 && p.R() < 50
	}
	if !green(c.X+c.W/2, c.Y+c.H+3) || !green(c.X-3, c.Y+c.H/2) {
		t.Errorf("mid-motion at %v the shadow is not around the shown edge", c)
	}
	if green(c.X+c.W/2, c.Y+c.H-3) {
		t.Error("the shadow shows inside the shown card")
	}
	for range 120 {
		s.step()
		s.frame()
	}
	s.frame()
	dmg := DamageGeneration()
	s.frame()
	if ShownRect(card) != card.Bounds() || DamageGeneration() != dmg {
		t.Errorf("settled at %v of %v, damage %d→%d; want the destination and an idle frame", ShownRect(card), card.Bounds(), dmg, DamageGeneration())
	}
}

// redTop is the first row the scene paints red down its middle, -1
// when none.
func (s *motionScene) redTop() int {
	for y := range 120 {
		if s.red(y) {
			return y
		}
	}
	return -1
}

// springing reports whether w's layout motion is under way.
func springing(w Widget) bool {
	n := nodeOf(w)
	mo := n.motion()
	return mo != nil && mo.spring.Running()
}

// A scroll step carries a widget with a layout motion along with the
// rest of the content, shown where it is laid out on the step's frame,
// with no spring started; a move within its parent there still springs.
func TestLayoutMotionRidesAScrollStepAndSpringsOnlyWithinItsParent(t *testing.T) {
	s := newMotionScene(t)
	content := NewBox(Column, 0, 0)
	mover := swatch("moving")
	for i := range 8 {
		if i == 2 {
			content.Append(mover, false)
			continue
		}
		content.Append(swatch(), false)
	}
	sc := NewScroll(content)
	s.root.Append(sc, true)
	s.frame()
	if !s.red(50) {
		t.Fatal("the swatch did not paint at its first rect")
	}
	for i, y := range []int{10, 20, 35} {
		sc.SetOffset(0, y)
		s.frame()
		if springing(mover) || ShownRect(mover) != mover.Bounds() {
			t.Fatalf("scroll step %d: shown at %v of %v, springing %v; want it carried to its laid-out rect at once", i, ShownRect(mover), mover.Bounds(), springing(mover))
		}
		s.step()
	}
	content.InsertAt(0, swatch("new"), false)
	s.frame()
	if !springing(mover) || ShownRect(mover) == mover.Bounds() {
		t.Errorf("a sibling inserted above it left it shown at %v of %v, springing %v; want it springing down", ShownRect(mover), mover.Bounds(), springing(mover))
	}
}

// A widget with a layout motion inside a parent that springs moves with
// the parent's spring, starting none of its own; and an ancestor moved
// by a resize, a centred column following the window's width, carries
// it without a spring.
func TestLayoutMotionRidesAnAncestorsMove(t *testing.T) {
	t.Run("a springing parent", func(t *testing.T) {
		s := newMotionScene(t)
		outer := NewBox(Column, 0, 0)
		outer.AddClass("moving")
		inner := swatch("moving")
		outer.Append(inner, false)
		s.root.Append(outer, false)
		s.frame()
		s.root.InsertAt(0, swatch("new"), false)
		s.frame()
		if !springing(outer) {
			t.Fatal("the parent does not spring after a sibling went in above it")
		}
		for i := range 30 {
			s.step()
			s.frame()
			if springing(inner) {
				t.Fatalf("frame %d of the parent's spring started the child's own", i)
			}
			if got, want := s.redTop(), ShownRect(outer).Y; got != want {
				t.Fatalf("frame %d: the child paints from y %d, its springing parent is shown at %d; want it carried along", i, got, want)
			}
		}
	})
	t.Run("a resize", func(t *testing.T) {
		s := newMotionScene(t)
		column := NewBox(Column, 0, 0)
		mover := NewBox(Column, 0, 0)
		mover.AddClass("moving")
		mover.SetSizeRequest(40, 20)
		column.Append(mover, false)
		s.root.AppendAligned(column, false, AlignCenter)
		s.frame()
		before := mover.Bounds()
		s.root.Arrange(render.Rect{W: 80, H: 120})
		AttachAnimations(s.clock)
		CollectDamage(s.root)
		if mover.Bounds().X == before.X {
			t.Fatal("the resize did not move the centred column")
		}
		s.cv.Clear(s.cv.Rect(), 0)
		s.root.Paint(s.cv)
		if springing(mover) || ShownRect(mover) != mover.Bounds() {
			t.Errorf("after the resize it is shown at %v of %v, springing %v; want it carried with its column", ShownRect(mover), mover.Bounds(), springing(mover))
		}
	})
}

// centredIn keeps a widget in the middle of a slot at every size.
type centredIn struct{ slot render.Rect }

func (c *centredIn) PlaceShown(size Size) render.Rect {
	return render.Rect{X: c.slot.X + (c.slot.W-size.W)/2, Y: c.slot.Y, W: size.W, H: size.H}
}

// A placed widget springs its size alone: every frame it stands where its
// placer puts that size, also as the slot moves under the motion, which
// moves nothing at rest.
func TestAPlacedWidgetSpringsItsSizeAlone(t *testing.T) {
	s := newMotionScene(t)
	w := swatch("moving")
	placer := &centredIn{slot: render.Rect{W: 100, H: 100}}
	SetLayoutPlacer(w, placer)
	s.root.Append(w, false)
	show := func(width int) {
		s.root.Arrange(render.Rect{W: 100, H: 120})
		w.Arrange(placer.PlaceShown(Size{W: width, H: 40}))
		Rearrange(w)
		AttachAnimations(s.clock)
		CollectDamage(s.root)
		w.moving(w)
	}
	show(90)
	if springing(w) || ShownRect(w) != w.Bounds() {
		t.Fatalf("its first frame shows it at %v of %v, springing %v", ShownRect(w), w.Bounds(), springing(w))
	}
	placer.slot.X += 6
	show(90)
	if springing(w) || ShownRect(w) != w.Bounds() {
		t.Errorf("moved at rest it shows at %v of %v, springing %v; want it carried", ShownRect(w), w.Bounds(), springing(w))
	}
	between := 0
	show(30)
	for range 60 {
		s.step()
		placer.slot.X ^= 1
		show(30)
		got := ShownRect(w)
		if want := placer.PlaceShown(Size{W: got.W, H: got.H}); got != want {
			t.Fatalf("mid-motion it shows at %v, want %v", got, want)
		}
		if got.W > 30 && got.W < 90 {
			between++
		}
	}
	if between == 0 || ShownRect(w) != w.Bounds() {
		t.Errorf("%d frames between the sizes, resting at %v of %v", between, ShownRect(w), w.Bounds())
	}
	UnsetLayoutPlacer(w, &centredIn{})
	if layoutPlacerOf(w) == nil {
		t.Error("another placer ended this one's placing")
	}
	UnsetLayoutPlacer(w, placer)
	if layoutPlacerOf(w) != nil {
		t.Error("the placer still places after it ended")
	}
}

func layoutPlacerOf(w Widget) LayoutPlacer { return nodeOf(w).layoutPlacer() }
