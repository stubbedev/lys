package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
)

func TestAWheelTickIntoAScrollAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	show := buildShowcase(t)
	SizeWithin(show.root, Size{W: showW, H: showH})
	show.root.Arrange(render.Rect{X: 0, Y: 0, W: showW, H: showH})
	r := &Router{Root: show.root}
	r.Move(Point{X: 450, Y: 350})
	if allocs := testbuild.AllocsPerRun(100, func() { r.Axis(0, 40, 0) }); allocs != 0 {
		t.Errorf("a wheel tick into a scroll allocates %v times, want 0", allocs)
	}
}

func TestASearchKeystrokeLaunchesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	s := NewSearchEntry(TextFace{Font: searchFace(t), Px: 14}, "find")
	hostSearch(t, s)
	if allocs := testbuild.AllocsPerRun(100, s.fireChanged); allocs != 0 {
		t.Errorf("a keystroke's search settle allocates %v times, want 0", allocs)
	}
}

func TestATimerRestartedWhileUnhostedWaitsAsOneLaunch(t *testing.T) {
	c := pinAnimClock(t)
	w := newStub(10, 10)
	fired := 0
	var tm anim.Timer
	tm.Bind(w, func() { fired++ })
	for range 5 {
		tm.Restart(time.Second)
		tm.Stop()
	}
	tm.Restart(time.Second)
	if n := len(nodeOf(w).rare.awaiting); n != 1 {
		t.Errorf("an unhosted widget holds %d launches of one timer, want 1", n)
	}
	c.host(t, w)
	AttachAnimations(c.clock)
	c.drive()
	if fired != 1 {
		t.Errorf("the timer fired %d times once hosted, want 1", fired)
	}
}
