package buffer

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

// A window adds its damage to a region every frame: two bands crossing
// at a corner cover their pixels, cut apart without a heap allocation.
func TestAddingACrossingBandAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	top := render.Rect{W: 1000, H: 20}
	side := render.Rect{W: 20, H: 800}
	var g Region
	allocs := testbuild.AllocsPerRun(100, func() {
		g.Clear()
		g.Add(top)
		g.Add(side)
	})
	if allocs != 0 {
		t.Errorf("adding two crossing bands allocates %v times, want none", allocs)
	}
	if got, want := g.Area(), top.W*top.H+side.W*(side.H-top.H); got != want {
		t.Errorf("the two bands' region covers %d px, want their %d", got, want)
	}
}
