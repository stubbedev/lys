package settings

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// A colour list put its swatch inside the dropdown on a named colour's
// row and beside it, before the dropdown, on a custom colour's, so the
// dropdowns of one card started at two x. Every colour's dropdown starts
// at one x with the colour's swatch in its face, a custom one's colour
// button following it on its right.
func TestEveryColourDropdownStartsAtOneXWithItsSwatchInside(t *testing.T) {
	k := testKit(t, "modules:\n  clock:\n    icon-color: \"#123456\"\n    label-color: red\n")
	custom := fieldControl(k, k.store, field("modules.clock.icon-color")).(*swatchPicker)
	named := fieldControl(k, k.store, field("modules.clock.label-color")).(*swatchPicker)
	col := gapBox(widget.Column)
	col.Append(custom, false)
	col.Append(named, false)
	themed(k, col)
	if c, n := custom.drop.Bounds().X, named.drop.Bounds().X; c != n {
		t.Errorf("a custom colour's dropdown starts at x=%d, a named one's at %d", c, n)
	}
	if b, d := custom.swatch.Bounds(), custom.drop.Bounds(); b.X < d.X+d.W {
		t.Errorf("the colour button at x=%d stands before the dropdown ending at %d", b.X, d.X+d.W)
	}
	for _, p := range []*swatchPicker{custom, named} {
		if !p.shown[p.drop.Selected()].swatch {
			t.Errorf("the dropdown reading %q shows no swatch in its face", p.drop.Selection())
		}
	}
}

// A colour row's dropdown moved 44px to the left while its custom
// colour's button showed, the picker ending on the control edge at its
// own width. A colour row's picker keeps the button's room while the
// button is hidden, as a row's reset keeps its slot: its dropdown
// starts at one x whatever is chosen, and the button ends on the
// control edge.
func TestAColourRowsDropdownStaysPutWhenItsSwatchShows(t *testing.T) {
	k := testKit(t, "modules:\n  clock:\n    icon-color: \"#123456\"\n    label-color: red\n")
	custom := fieldControl(k, k.store, field("modules.clock.icon-color")).(*swatchPicker)
	named := fieldControl(k, k.store, field("modules.clock.label-color")).(*swatchPicker)
	group := widget.NewItemGroup(
		k.keyRow(belowLineKey).withControl(custom),
		k.keyRow(belowLineKey).withControl(named),
	)
	root := themed(k, group)
	if !shown(custom.swatch) || shown(named.swatch) {
		t.Fatalf("the custom colour's button shows %v, the named one's %v", shown(custom.swatch), shown(named.swatch))
	}
	before := custom.drop.Bounds()
	if n := named.drop.Bounds().X; before.X != n {
		t.Errorf("the custom colour's dropdown starts at x=%d, the named one's at %d", before.X, n)
	}
	edge := named.Bounds().X + named.Bounds().W
	if s := custom.swatch.Bounds(); s.X+s.W != edge {
		t.Errorf("the custom colour's button ends at x=%d, the control edge at %d", s.X+s.W, edge)
	}
	if err := custom.slot.set("red"); err != nil {
		t.Fatal(err)
	}
	custom.refresh()
	root.Arrange(render.Rect{W: 800, H: 600})
	if shown(custom.swatch) {
		t.Fatal("a named colour still shows the colour button")
	}
	if after := custom.drop.Bounds(); after != before {
		t.Errorf("choosing a named colour moved the dropdown from %v to %v", before, after)
	}
}
