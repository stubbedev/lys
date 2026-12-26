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
	custom := mustPartAt[*swatchPicker](fieldControl(k, k.store, field("modules.clock.icon-color")).widget())
	named := mustPartAt[*swatchPicker](fieldControl(k, k.store, field("modules.clock.label-color")).widget())
	col := gapBox(widget.Column)
	col.Append(custom.widget(), false)
	col.Append(named.widget(), false)
	themed(k, col)
	if c, n := custom.drop.Bounds().X, named.drop.Bounds().X; c != n {
		t.Errorf("a custom colour's dropdown starts at x=%d, a named one's at %d", c, n)
	}
	if b, d := custom.swatch.root.Bounds(), custom.drop.Bounds(); b.X < d.X+d.W {
		t.Errorf("the colour button at x=%d stands before the dropdown ending at %d", b.X, d.X+d.W)
	}
	for _, p := range []*swatchPicker{custom, named} {
		if !p.shown[p.drop.Selected()].swatch {
			t.Errorf("the dropdown reading %q shows no swatch in its face", p.drop.Selection())
		}
	}
}

// A colour row's dropdown moved 44px to the left while its custom
// colour's button showed, then, holding the button's room, ended 44px
// short of the control edge in every row. A row and a form take the
// button as the line's own action, ahead of the dropdown: the dropdown
// ends on the control edge, as every field does, and never moves as the
// button comes and goes.
func TestAColourLinesDropdownEndsOnTheControlEdge(t *testing.T) {
	k := testKit(t, "modules:\n  clock:\n    icon-color: \"#123456\"\n    label-color: red\n    border-color: \"#654321\"\n")
	custom := mustPartAt[*swatchPicker](fieldControl(k, k.store, field("modules.clock.icon-color")).widget())
	named := mustPartAt[*swatchPicker](fieldControl(k, k.store, field("modules.clock.label-color")).widget())
	entry := k.entry()
	group := widget.NewItemGroup(
		k.keyRow(belowLineKey).withControl(custom.widget()),
		k.keyRow(belowLineKey).withControl(named.widget()),
		k.keyRow(belowLineKey).withControl(entry),
	)
	grid := k.formGrid()
	formed := mustPartAt[*swatchPicker](fieldControl(k, k.store, field("modules.clock.border-color")).widget())
	formEntry := k.entry()
	form := gapBox(widget.Column)
	form.Append(grid.row(grid.label("Border"), formed.widget(), false), false)
	form.Append(grid.row(grid.label("Name"), formEntry, false), false)
	box := gapBox(widget.Column)
	box.Append(group, false)
	box.Append(form, false)
	root := themed(k, box)
	end := func(b render.Rect) int { return b.X + b.W }
	edge, formEdge := end(entry.Bounds()), end(formEntry.Bounds())
	for _, p := range []*swatchPicker{custom, named} {
		if got := end(p.drop.Bounds()); got != edge {
			t.Errorf("a row's colour dropdown ends at x=%d, the control edge at %d", got, edge)
		}
	}
	if got := end(formed.drop.Bounds()); got != formEdge {
		t.Errorf("a form's colour dropdown ends at x=%d, its fields at %d", got, formEdge)
	}
	for _, p := range []*swatchPicker{custom, formed} {
		if !shown(p.swatch.widget()) {
			t.Fatal("a custom colour shows no colour button")
		}
		if s := p.swatch.root.Bounds(); end(s) > p.drop.Bounds().X {
			t.Errorf("the colour button at %v does not stand ahead of the dropdown at %v", s, p.drop.Bounds())
		}
	}
	before := custom.drop.Bounds()
	if err := custom.slot.set("red"); err != nil {
		t.Fatal(err)
	}
	custom.refresh()
	root.Arrange(render.Rect{W: 800, H: 600})
	if shown(custom.swatch.widget()) {
		t.Fatal("a named colour still shows the colour button")
	}
	if after := custom.drop.Bounds(); after != before {
		t.Errorf("choosing a named colour moved the dropdown from %v to %v", before, after)
	}
}
