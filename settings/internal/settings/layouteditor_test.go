package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// The bar layout's zones were as wide as their chips, so CENTER, holding
// only the clock, ran its heading into its + with 6px between, while
// LEFT and RIGHT kept wide gaps; and the display tabs stood 30px tall
// beside their 36px +. The zones share one width, so each heading has
// the same room before its +, and the tabs are as tall as the + beside
// them.
func TestTheBarLayoutsZonesShareOneWidthAndItsTabsTheirPlusHeight(t *testing.T) {
	win := laidOutPage(t, "", "bar", sweepW)
	c := firstPart[*layoutEditor](t, win.page)
	zones := treetest.WithClass(c.widget(), "layout-zone")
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
	add := treetest.Button(t, c.widget(), locale.T().Get("settings-layout-add")).Bounds()
	if tabs := c.tabs.Bounds(); tabs.H != add.H {
		t.Errorf("the display tabs are %dpx tall beside a %dpx +", tabs.H, add.H)
	}
}

// A group's chip kept the chip's pill radius, half its height, so the
// default status group, five modules tall, drew as a circle with its
// members and its + sticking out of the curve, and nothing said what the
// group was. A group is a card headed by its name entry and the button
// dissolving it; status modules listed on their own are chips of their
// own, no card.
func TestTheBarLayoutsGroupsAreHeadedCards(t *testing.T) {
	win := laidOutPage(t, "bar:\n  layout:\n    - monitor: '*'\n      left: [{name: sys, modules: [cpu, ram]}, battery, network]\n      right: [{name: status, modules: [battery, bluetooth, network, audio, notifications]}]\n", "bar", sweepW)
	c := firstPart[*layoutEditor](t, win.page)
	groups := treetest.WithClass(c.widget(), layoutGroupClass)
	if len(groups) != 2 {
		t.Fatalf("the layout shows %d groups, want the two it names", len(groups))
	}
	for i, want := range []string{"sys", "status"} {
		group := groups[i].(*widget.Chip)
		if got := treetest.First[*widget.Entry](t, group).Text(); got != want {
			t.Errorf("group %d's entry reads %q, want %q", i, got, want)
		}
		if len(treetest.WithClass(group, "layout-ungroup")) != 1 {
			t.Errorf("group %q offers no ungroup", want)
		}
	}
	status := groups[1].(*widget.Chip)
	r := status.Bounds()
	if r.H <= r.W/2 {
		t.Fatalf("the status group is %dx%d, too short to tell a card from a pill", r.W, r.H)
	}
	zone := treetest.WithClass(c.widget(), "layout-zone")[zoneRight]
	at := zone.(widget.Boundser).Bounds()
	side := paintedAt(zone, at, r.X+2, r.Y+r.H/2)
	if corner := paintedAt(zone, at, r.X+4, r.Y+4); corner != side {
		t.Errorf("the status group's corner is %v, its side %v: it is rounded like a pill", corner, side)
	}
}

// The layout's Show switch stood between Start from and the remove
// button with nothing saying what it showed, to a screen reader or under
// the pointer, and a visible label pushed the header past a narrow
// window. It is named and read by a label before it, as Display and
// Start from read theirs; a header too narrow for its parts side by
// side stacks them, each label over its control.
func TestTheBarLayoutsShowSwitchIsNamedAndLabelled(t *testing.T) {
	win := laidOutPage(t, "", "bar", sweepW)
	c := firstPart[*layoutEditor](t, win.page)
	want := locale.T().Get("settings-layout-show-label")
	switches := treetest.All[*widget.Switch](c.header)
	if len(switches) != 1 {
		t.Fatalf("the layout header holds %d switches", len(switches))
	}
	show := switches[0]
	if show.AccessibleName() != want {
		t.Errorf("the Show switch is named %q, want %q", show.AccessibleName(), want)
	}
	label := treetest.LabelReading(t, c.header, want)
	l, sw := label.Bounds(), show.Bounds()
	if l.X+l.W > sw.X || l.Y+l.H/2 < sw.Y || l.Y+l.H/2 > sw.Y+sw.H {
		t.Errorf("the label at %v does not read the switch at %v from before it on its line", l, sw)
	}
	header := c.header.Bounds()
	narrow := c.header.Measure(widget.Row, widget.Unknown).Min
	if narrow >= header.W {
		t.Fatalf("the header needs %dpx at least, as much as it has (%d)", narrow, header.W)
	}
	layOutAt(c.header, narrow)
	if l, sw := label.Bounds(), show.Bounds(); l.Y+l.H > sw.Y {
		t.Errorf("stacked in %dpx, the label at %v stands beside the switch at %v, not over it", narrow, l, sw)
	}
}

// A group card's dismiss stood centred on the whole card, beside its
// members, under its name. It stands on the card's title line, centred
// on the name entry, at the card's end.
func TestABarLayoutGroupsDismissStandsOnItsTitleLine(t *testing.T) {
	win := laidOutPage(t, "bar:\n  layout:\n    - monitor: '*'\n      right: [{name: status, modules: [battery, bluetooth, network, audio, notifications]}]\n", "bar", sweepW)
	c := firstPart[*layoutEditor](t, win.page)
	group := treetest.WithClass(c.widget(), layoutGroupClass)[0].(*widget.Chip)
	name := treetest.First[*widget.Entry](t, group).Bounds()
	dismiss := treetest.Button(t, group, chipRemoveName(locale.T())("status")).Bounds()
	members := boundsOf(treetest.WithClass(group, "layout-group-members")[0])
	if got, want := dismiss.Y+dismiss.H/2, name.Y+name.H/2; got < want-1 || got > want+1 {
		t.Errorf("the dismiss %v centres at y %d, the name entry %v at %d", dismiss, got, name, want)
	}
	if dismiss.X+dismiss.W != members.X+members.W {
		t.Errorf("the dismiss %v ends at x %d, the card's members %v at %d", dismiss, dismiss.X+dismiss.W, members, members.X+members.W)
	}
}
