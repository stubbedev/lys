package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// clipLeaf is a solid page that notes the device clip of each paint.
type clipLeaf struct {
	solidLeaf
	clips []render.Rect
}

func (c *clipLeaf) Paint(cv *render.Canvas) {
	clip := cv.PushClipDevice(cv.Rect())
	cv.PopClip(clip)
	c.clips = append(c.clips, clip)
	c.solidLeaf.Paint(cv)
}

// layeredStack is stackAt over clipLeaf pages, with the frame its
// window draws: the damage drained, then the stack painted.
func layeredStack(t *testing.T, c *animClock) (s *Stack, a, b *clipLeaf, frame func() shot) {
	t.Helper()
	s = NewStack()
	c.host(t, s)
	a = &clipLeaf{sz: Size{W: 40, H: 20}, col: render.RGB(255, 0, 0)}
	b = &clipLeaf{sz: Size{W: 40, H: 20}, col: render.RGB(0, 0, 255)}
	s.Add("a", a)
	s.Add("b", b)
	s.SetTransition(StackCrossfade, 100*time.Millisecond)
	SizeWithin(s, Size{W: 80, H: 60})
	s.Arrange(render.Rect{X: 20, Y: 20, W: 40, H: 20})
	var damage DamageCollector
	frame = func() shot {
		damage.CollectFrame(s)
		return paintStack(s)
	}
	frame()
	return s, a, b, frame
}

// switchTo shows name and draws the switch to its end.
func switchTo(t *testing.T, c *animClock, s *Stack, name string, frame func() shot) {
	t.Helper()
	s.Show(name)
	for range 100 {
		if !s.Switching() {
			return
		}
		advance(c, 20*time.Millisecond)
		frame()
	}
	t.Fatalf("the switch to %q runs on after a hundred frames", name)
}

func TestAStackRepaintsOnlyWhatAPageOwedIntoItsLayer(t *testing.T) {
	c := pinAnimClock(t)
	s, _, b, frame := layeredStack(t, c)
	s.Show("b")
	advance(c, 10*time.Millisecond)
	frame()
	painted := len(b.clips)
	owed := render.Rect{X: 30, Y: 25, W: 6, H: 4}
	b.InvalidateRect(owed)
	advance(c, 10*time.Millisecond)
	frame()
	if got := b.clips[painted:]; len(got) != 1 || got[0] != owed {
		t.Errorf("a page owing %v painted into its layer under %v, want only that rect once", owed, got)
	}
	advance(c, 10*time.Millisecond)
	frame()
	if extra := len(b.clips) - painted - 1; extra != 0 {
		t.Errorf("a page owing nothing painted %d times again", extra)
	}
}

func TestAStackSwitchEndsOnTheLayerItKept(t *testing.T) {
	c := pinAnimClock(t)
	s, _, b, frame := layeredStack(t, c)
	s.Show("b")
	advance(c, 10*time.Millisecond)
	frame()
	painted := b.paints
	c.drive()
	end := frame()
	if s.Switching() || b.paints != painted {
		t.Errorf("the frame the switch ends on painted the page %d times again, want its layer composited", b.paints-painted)
	}
	if blueAt(end, 30, 30) != 255 || redAt(end, 30, 30) != 0 {
		t.Error("the frame the switch ends on does not show the page")
	}
	b.Invalidate()
	frame()
	if b.paints != painted+1 {
		t.Errorf("a change at rest painted the page %d times, want once, directly", b.paints-painted)
	}
}

func TestTheLeavingPageComesFromTheLayerKeptAtRest(t *testing.T) {
	c := pinAnimClock(t)
	s, a, b, frame := layeredStack(t, c)
	switchTo(t, c, s, "b", frame)
	owed := render.Rect{X: 22, Y: 22, W: 5, H: 5}
	b.InvalidateRect(owed)
	frame()
	painted, aPainted := len(b.clips), a.paints
	s.Show("a")
	advance(c, 10*time.Millisecond)
	frame()
	if got := b.clips[painted:]; len(got) != 1 || got[0] != owed {
		t.Errorf("the leaving page painted under %v, want only what it owed at rest, %v", got, owed)
	}
	if a.paints != aPainted+1 {
		t.Errorf("the coming page painted %d times, want once into its layer", a.paints-aPainted)
	}
}

func TestAScrollMoveInAKeptPageReachesTheStack(t *testing.T) {
	c := pinAnimClock(t)
	s := NewStack()
	c.host(t, s)
	page, _ := longScroll(t, 100)
	s.Add("a", &solidLeaf{sz: Size{W: 40, H: 20}, col: render.RGB(255, 0, 0)})
	s.Add("b", page)
	s.SetTransition(StackCrossfade, 100*time.Millisecond)
	SizeWithin(s, Size{W: 80, H: 60})
	s.Arrange(render.Rect{X: 20, Y: 20, W: 40, H: 20})
	var damage DamageCollector
	frame := func() shot {
		s.Arrange(render.Rect{X: 20, Y: 20, W: 40, H: 20})
		damage.CollectFrame(s)
		return paintStack(s)
	}
	frame()
	switchTo(t, c, s, "b", frame)
	page.SetOffset(0, 10)
	s.Arrange(render.Rect{X: 20, Y: 20, W: 40, H: 20})
	_, moves, _ := damage.CollectFrame(s)
	if len(moves) != 1 {
		t.Fatalf("the scroll drained %d moves, want one", len(moves))
	}
	if got := s.kept[1].owed; moves[0].View.Union(got) != got {
		t.Errorf("the kept layer owes %v after a scroll of the view %v, want the view", got, moves[0].View)
	}
}

func TestAStackLetsItsKeptLayerGo(t *testing.T) {
	kept := func(s *Stack) bool { return s.layers != [2]*render.Layer{} }
	for _, tc := range []struct {
		name string
		drop func(s *Stack, parent *Box)
	}{
		{"its page leaving it", func(s *Stack, _ *Box) { s.Remove("b") }},
		{"its page replaced", func(s *Stack, _ *Box) { s.Add("b", &solidLeaf{sz: Size{W: 40, H: 20}}) }},
		{"it leaving the tree", func(s *Stack, parent *Box) { parent.Remove(s) }},
		{"its window closing", func(s *Stack, parent *Box) { Detach(parent) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := pinAnimClock(t)
			s, _, _, frame := layeredStack(t, c)
			switchTo(t, c, s, "b", frame)
			parent := NewBox(Column, 0, 0)
			parent.Append(s, false)
			if !kept(s) {
				t.Fatal("the stack keeps no layer of its page at rest")
			}
			tc.drop(s, parent)
			if kept(s) {
				t.Errorf("the stack keeps a layer after %s", tc.name)
			}
		})
	}
	t.Run("it switching at once", func(t *testing.T) {
		c := pinAnimClock(t)
		s, _, _, frame := layeredStack(t, c)
		switchTo(t, c, s, "b", frame)
		s.SetTransition(StackNone, 0)
		frame()
		if kept(s) {
			t.Error("a stack that no longer switches through layers keeps one")
		}
		s.Show("a")
		frame()
		if kept(s) {
			t.Error("a stack switching at once made a layer")
		}
	})
}

func TestAPageAddedOrDroppedOutOfSightRepaintsNothing(t *testing.T) {
	c := pinAnimClock(t)
	s, _, _, frame := layeredStack(t, c)
	var damage DamageCollector
	owes := func() []render.Rect {
		SizeWithin(s, Size{W: 80, H: 60})
		s.Arrange(render.Rect{X: 20, Y: 20, W: 40, H: 20})
		rects, _ := damage.Collect(s)
		return rects
	}
	frame()
	owes()
	s.Add("c", &solidLeaf{sz: Size{W: 40, H: 20}})
	if got := owes(); len(got) != 0 {
		t.Errorf("a page added out of sight owes %v", got)
	}
	s.Remove("c")
	if got := owes(); len(got) != 0 {
		t.Errorf("a page dropped out of sight owes %v", got)
	}
	s.Add("a", &solidLeaf{sz: Size{W: 40, H: 20}})
	if got := owes(); len(got) == 0 {
		t.Error("the page shown, replaced, owes nothing")
	}
	s.Remove("a")
	if got := owes(); len(got) == 0 {
		t.Error("the page shown, dropped, owes nothing")
	}
}

// What a page owes beyond the stack's bounds (a row far down it laid out
// again) is not owed by the layer, which holds only what the stack shows.
func TestAKeptLayerOwesOnlyWhatTheStackShows(t *testing.T) {
	c := pinAnimClock(t)
	s, _, b, frame := layeredStack(t, c)
	switchTo(t, c, s, "b", frame)
	b.InvalidateRect(render.Rect{X: 30, Y: 70, W: 5, H: 5})
	frame()
	if got := s.kept[1].owed; !got.Empty() {
		t.Errorf("damage below the stack left its layer owing %v", got)
	}
	inside := render.Rect{X: 30, Y: 25, W: 5, H: 5}
	b.InvalidateRect(inside)
	frame()
	if got := s.kept[1].owed; got != inside {
		t.Errorf("damage inside the stack left its layer owing %v, want %v", got, inside)
	}
}
