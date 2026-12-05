package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// The bar layout's zones were as wide as their chips, so CENTER, holding
// only the clock, ran its heading into its + with 6px between, while
// LEFT and RIGHT kept wide gaps; and the display tabs stood 30px tall
// beside their 36px +. The zones share one width, so each heading has
// the same room before its +, and the tabs are as tall as the + beside
// them.
func TestTheBarLayoutsZonesShareOneWidthAndItsTabsTheirPlusHeight(t *testing.T) {
	win := laidOutPage(t, "", "bar", sweepW)
	c := treetest.First[*layoutEditor](t, win.page)
	zones := treetest.WithClass(c, "layout-zone")
	if len(zones) != zoneCount {
		t.Fatalf("the layout shows %d zones", len(zones))
	}
	var widths []int
	for _, z := range zones {
		widths = append(widths, z.(widget.Boundser).Bounds().W)
	}
	for i := 1; i < len(zones); i++ {
		if widths[i] != widths[0] {
			t.Errorf("the zones are %v wide", widths)
			break
		}
	}
	add := treetest.Button(t, c, locale.T().Get("settings-layout-add")).Bounds()
	if tabs := c.tabs.Bounds(); tabs.H != add.H {
		t.Errorf("the display tabs are %dpx tall beside a %dpx +", tabs.H, add.H)
	}
}

// A group's chip kept the chip's pill radius, half its height, so the
// default status group, five modules tall, drew as a circle with its
// members and its + sticking out of the curve, and nothing said what the
// group was. A group is a card: its corner is painted as its side is, and
// the status group is captioned while a named group keeps its name entry.
func TestTheBarLayoutsGroupsAreCaptionedCards(t *testing.T) {
	win := laidOutPage(t, "bar:\n  layout:\n    - monitor: '*'\n      left: [{name: sys, modules: [cpu, ram]}]\n      right: [battery, bluetooth, network, audio, notifications]\n", "bar", sweepW)
	c := treetest.First[*layoutEditor](t, win.page)
	groups := treetest.WithClass(c, layoutGroupClass)
	if len(groups) != 2 {
		t.Fatalf("the layout shows %d groups, want the named one and the status one", len(groups))
	}
	named, status := groups[0].(*widget.Chip), groups[1].(*widget.Chip)
	if got := treetest.WithClass(status, "layout-group-title"); len(got) != 1 || got[0].(*widget.Label).Text() != locale.T().Get("settings-layout-status-group") {
		t.Errorf("the status group's title is %v", got)
	}
	if got := treetest.All[*widget.Entry](status); len(got) != 0 {
		t.Errorf("the status group, which has no name, shows %d name entries", len(got))
	}
	if got := treetest.WithClass(named, "layout-group-title"); len(got) != 0 {
		t.Errorf("the named group shows the status caption %v", got)
	}
	if got := treetest.First[*widget.Entry](t, named).Text(); got != "sys" {
		t.Errorf("the named group's entry reads %q", got)
	}
	r := status.Bounds()
	if r.H <= r.W/2 {
		t.Fatalf("the status group is %dx%d, too short to tell a card from a pill", r.W, r.H)
	}
	zone := treetest.WithClass(c, "layout-zone")[zoneRight]
	at := zone.(widget.Boundser).Bounds()
	side := paintedAt(zone, at, r.X+2, r.Y+r.H/2)
	if corner := paintedAt(zone, at, r.X+4, r.Y+4); corner != side {
		t.Errorf("the status group's corner is %v, its side %v: it is rounded like a pill", corner, side)
	}
}
