package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestAWheelTickIntoAScrollAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	show := buildShowcase(t)
	SizeWithin(show.root, Size{W: showW, H: showH})
	show.root.Arrange(render.Rect{X: 0, Y: 0, W: showW, H: showH})
	r := &Router{Root: show.root}
	r.Move(Point{X: 450, Y: 350})
	if allocs := testing.AllocsPerRun(100, func() { r.Axis(0, 40, 0) }); allocs != 0 {
		t.Errorf("a wheel tick into a scroll allocates %v times, want 0", allocs)
	}
}

func TestASearchKeystrokeLaunchesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	s := NewSearchEntry(searchFace(t), 14, "find")
	hostSearch(t, s)
	if allocs := testing.AllocsPerRun(100, s.fireChanged); allocs != 0 {
		t.Errorf("a keystroke's search settle allocates %v times, want 0", allocs)
	}
}
