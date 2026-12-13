package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

// A passphrase preset's switch rows (Capitalize, Include a Number) stood
// 26px apart while its field rows stood 35px and more apart, a switch's
// row only as tall as the switch. Every row of a form whose control sits
// at its end stands as tall as the others.
func TestAFormsSwitchRowsStandAsTallAsItsFieldRows(t *testing.T) {
	k := testKit(t, "")
	grid := k.formGrid()
	field := grid.row(grid.label("Separator"), k.entry(), false)
	toggle := grid.row(grid.label("Capitalize"), widget.NewSwitch(true), false)
	form := gapBox(widget.Column)
	form.Append(field, false)
	form.Append(toggle, false)
	themed(k, form)
	if f, s := field.Bounds().H, toggle.Bounds().H; f != s || f == 0 {
		t.Errorf("a field's row is %dpx tall, a switch's %dpx", f, s)
	}
	sw := treetest.First[*widget.Switch](t, toggle).Bounds()
	if row := toggle.Bounds(); sw.Y+sw.H/2 < row.Y+row.H/2-1 || sw.Y+sw.H/2 > row.Y+row.H/2+1 {
		t.Errorf("the switch at y=%d..%d is off its %d..%d row's centre", sw.Y, sw.Y+sw.H, row.Y, row.Y+row.H)
	}
}

// A toast preset's Label entry and Icon button stood 58px tall, the
// height of the Try It block below them, which shared their height
// group. A control of several lines stands its own height; the form's
// one-line controls keep theirs.
func TestAFormsTallControlLeavesItsFieldsTheirHeight(t *testing.T) {
	k := testKit(t, "")
	grid := k.formGrid()
	entry := k.entry()
	field := grid.row(grid.label("Label"), entry, false)
	tall := gapBox(widget.Column)
	tall.Append(k.label("Try It"), false)
	tall.Append(k.label("lys-settings --toast"), false)
	tall.Append(k.label("a third line"), false)
	try := grid.row(grid.label("Try"), tall, false)
	form := gapBox(widget.Column)
	form.Append(field, false)
	form.Append(try, false)
	themed(k, form)
	own := entry.Measure(widget.Column, widget.Unknown).Nat
	if got := entry.Bounds().H; got != own {
		t.Errorf("the entry stands %dpx tall beside a %dpx control, its own height %dpx", got, tall.Bounds().H, own)
	}
	if tall.Bounds().H <= own {
		t.Fatalf("test premise: the tall control is %dpx, the entry %dpx", tall.Bounds().H, own)
	}
}
