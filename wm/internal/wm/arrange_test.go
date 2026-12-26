package wm

import (
	"image"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func dragState(t testing.TB) State {
	t.Helper()
	s, err := State{}.AddOutput("o", left, left)
	if err != nil {
		t.Fatal(err)
	}
	auto := Autotile{}
	for id := WindowID(1); id <= 8; id++ {
		if s, err = s.MapWindow(id, auto); err != nil {
			t.Fatal(err)
		}
	}
	if s, err = s.MapFloating(9, image.Rect(10, 10, 110, 110)); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestADragLeavesTheStateItStartedFromAlone(t *testing.T) {
	s := dragState(t)
	before := s.Arrange(Spacing{})
	want := make([]Placement, len(before.Windows))
	copy(want, before.Windows)
	moved, err := s.SetFloatingRect(9, image.Rect(50, 50, 150, 150))
	if err != nil {
		t.Fatal(err)
	}
	resized, err := moved.ResizeTiled(3, Right, 40)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Arrange(Spacing{}); !reflect.DeepEqual(got.Windows, want) {
		t.Errorf("the old state now arranges as %v, want %v", got.Windows, want)
	}
	if reflect.DeepEqual(moved.Arrange(Spacing{}).Windows, want) {
		t.Error("the floating move changed nothing")
	}
	if reflect.DeepEqual(resized.Arrange(Spacing{}).Windows, moved.Arrange(Spacing{}).Windows) {
		t.Error("the resize changed nothing")
	}
	again, err := s.ResizeTiled(3, Right, 40)
	if err != nil {
		t.Fatal(err)
	}
	if got, gotAgain := moved.Arrange(Spacing{}).Windows[3].Rect, again.Arrange(Spacing{}).Windows[3].Rect; got == gotAgain {
		t.Errorf("two states resized apart share their tree: %v", got)
	}
}

func TestAReusedArrangerArrangesLikeAFreshArrangement(t *testing.T) {
	s := dragState(t)
	tabbed := s.clone()
	tree, err := tabbed.workspaces[0].Tree.Wrap(3, Tabbed, false)
	if err != nil {
		t.Fatal(err)
	}
	tree, err = tree.Wrap(4, Tabbed, false)
	if err != nil {
		t.Fatal(err)
	}
	tabbed.workspaces[0].Tree = tree
	var x Arranger
	sp := Spacing{TabBar: 20, Gaps: Gaps{Inner: 6, Outer: Insets{Top: 4, Right: 4, Bottom: 4, Left: 4}}}
	for _, st := range []State{s, tabbed, s, tabbed} {
		st.ArrangeInto(&x, sp)
		want := st.Arrange(sp)
		if !reflect.DeepEqual(x.Windows, want.Windows) || len(x.TabBars) != len(want.TabBars) || len(x.TabBars) > 0 && !reflect.DeepEqual(x.TabBars, want.TabBars) {
			t.Fatalf("reused: %v %v, want %v %v", x.Windows, x.TabBars, want.Windows, want.TabBars)
		}
	}
}

func TestDragStepsAllocateLittle(t *testing.T) {
	s := dragState(t)
	var x Arranger
	sp := Spacing{}
	s.ArrangeInto(&x, sp)
	if n := testbuild.AllocsPerRun(100, func() { s.ArrangeInto(&x, sp) }); n != 0 {
		t.Errorf("arranging into a reused arranger allocates %.0f times", n)
	}
	if n := testbuild.AllocsPerRun(100, func() {
		if _, err := s.SetFloatingRect(9, image.Rect(50, 50, 150, 150)); err != nil {
			t.Error(err)
		}
	}); n > 2 {
		t.Errorf("a floating move allocates %.0f times, want the workspace list and its floating list", n)
	}
	if n := testbuild.AllocsPerRun(100, func() {
		if _, err := s.ResizeTiled(3, Right, 4); err != nil {
			t.Error(err)
		}
	}); n > 3 {
		t.Errorf("a tiled resize allocates %.0f times, want the workspace list and a group per level", n)
	}
}

func BenchmarkFloatingDragStep(b *testing.B) {
	s := dragState(b)
	var x Arranger
	b.ReportAllocs()
	for b.Loop() {
		next, err := s.SetFloatingRect(9, image.Rect(50, 50, 150, 150))
		if err != nil {
			b.Fatal(err)
		}
		next.ArrangeInto(&x, Spacing{})
	}
}

func BenchmarkTiledDragStep(b *testing.B) {
	s := dragState(b)
	var x Arranger
	b.ReportAllocs()
	for b.Loop() {
		next, err := s.ResizeTiled(3, Right, 4)
		if err != nil {
			b.Fatal(err)
		}
		next.ArrangeInto(&x, Spacing{})
	}
}

func floatingRect(t *testing.T, s State, id WindowID) image.Rectangle {
	t.Helper()
	r, ok := s.FloatingRect(id)
	if !ok {
		t.Fatalf("window %d is not floating", id)
	}
	return r
}

// A drag's first step copies the state, which keeps its rect; every
// later step on the state the drag returned moves and resizes the
// window in place, allocating nothing.
func TestAFloatDragStepsInPlaceAfterItsFirst(t *testing.T) {
	s := dragState(t)
	start := floatingRect(t, s, 9)
	var d FloatDrag
	cur, err := d.Move(s, 9, image.Rect(50, 50, 150, 150))
	if err != nil {
		t.Fatal(err)
	}
	step := 0
	if n := testbuild.AllocsPerRun(100, func() {
		step++
		var err error
		if step%2 == 0 {
			cur, err = d.Move(cur, 9, image.Rect(50+step, 50, 150+step, 150))
		} else {
			cur, err = d.Resize(cur, 9, EdgeDrag{image.Rect(50, 50, 150, 150), image.Pt(step, step), EdgeRight | EdgeBottom})
		}
		if err != nil {
			t.Error(err)
		}
	}); n != 0 {
		t.Errorf("a drag step after the first allocates %.0f times", n)
	}
	if got := floatingRect(t, s, 9); got != start {
		t.Errorf("the state the drag started from moved its window to %v, want %v", got, start)
	}
	cur, err = d.Resize(cur, 9, EdgeDrag{image.Rect(50, 50, 150, 150), image.Pt(20, 10), EdgeRight | EdgeBottom})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := floatingRect(t, cur, 9), image.Rect(50, 50, 170, 160); got != want {
		t.Errorf("a resize step put the window at %v, want %v", got, want)
	}
}

// A step on a state the drag did not return copies again: the state
// the drag returned before keeps its rect, and the new one follows what
// changed in between.
func TestAFloatDragCopiesAStateItDidNotReturn(t *testing.T) {
	s := dragState(t)
	var d FloatDrag
	moved, err := d.Move(s, 9, image.Rect(50, 50, 150, 150))
	if err != nil {
		t.Fatal(err)
	}
	limited, err := moved.SetLimits(9, Limits{Max: image.Pt(60, 60)})
	if err != nil {
		t.Fatal(err)
	}
	next, err := d.Move(limited, 9, image.Rect(70, 70, 170, 170))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := floatingRect(t, moved, 9), image.Rect(50, 50, 150, 150); got != want {
		t.Errorf("the drag wrote %v into a state it no longer holds, want it left at %v", got, want)
	}
	if got := floatingRect(t, next, 9); got.Dx() > 60 || got.Dy() > 60 || got.Min != image.Pt(70, 70) {
		t.Errorf("the step on the limited state put the window at %v, want at (70,70) within 60x60", got)
	}
	if _, err := d.Move(limited, 1, image.Rect(0, 0, 10, 10)); err == nil {
		t.Error("moving a tiled window as a floating one did not fail")
	}
}
