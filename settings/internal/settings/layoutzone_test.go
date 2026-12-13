package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// A zone's add button stood 33px in from the zone's edge, and 77px in
// on a zone offering to gather its status modules, the gather button
// following it. The add buttons end on every zone's edge, gather
// standing ahead of them after the zone's name.
func TestAZonesAddButtonsEndOnItsEdgeWhetherItGathersOrNot(t *testing.T) {
	win := laidOutPage(t, groupLayoutYAML, "bar", sweepW)
	c := treetest.First[*layoutEditor](t, win.page)
	add := locale.T().Get("settings-layout-add-group")
	gathers, inset, first := 0, 0, true
	for _, v := range c.zones {
		var addGroup *widget.Button
		for _, b := range treetest.All[*widget.Button](v.head) {
			if widget.Describe(b).Name == add {
				addGroup = b
			}
		}
		if addGroup == nil {
			t.Fatalf("zone %d has no add group button", v.at.zone)
		}
		head, b := v.head.Bounds(), addGroup.Bounds()
		if in := head.X + head.W - (b.X + b.W); first {
			inset, first = in, false
		} else if in != inset {
			t.Errorf("zone %d (gathering %v) ends its add buttons %dpx in from its edge, another zone %dpx", v.at.zone, v.gather != nil, in, inset)
		}
		if v.gather != nil {
			gathers++
			if g := v.gather.Bounds(); g.X > b.X {
				t.Errorf("zone %d's gather button at x=%d stands after its add buttons at %d", v.at.zone, g.X, b.X)
			}
		}
	}
	if gathers != 1 {
		t.Fatalf("%d zones offer to gather, want the right one", gathers)
	}
}
