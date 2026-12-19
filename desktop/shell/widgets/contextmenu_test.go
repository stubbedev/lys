package widgets

import (
	"testing"

	"github.com/stubbedev/lys/shell/shell/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestContextMenuBuildsItsEntriesAsItOpens(t *testing.T) {
	font := testFont(t)
	applies := false
	ran := 0
	target := widget.NewButton(widget.NewLabel(widget.TextFace{Font: font, Px: 14}, "row", 0), 4, 4)
	menu := NewContextMenu(font, target, func() []widget.MenuItem {
		return []widget.MenuItem{{Label: "Run", OnClick: func() { ran++ }, Disabled: !applies}}
	})
	size := widget.Size{W: 200, H: 40}

	if e := menutest.Entry(t, menutest.RightClick(t, inRow(menu), target, size), "Run"); e.Enabled() {
		t.Error("the entry is enabled while its action does not apply")
	}
	applies = true
	items := menutest.MenuKey(t, inRow(menu), target, size)
	menutest.Choose(t, items, "Run")
	if ran != 1 {
		t.Errorf("choosing the entry ran its action %d times, want 1", ran)
	}
}

func TestContextMenuWithoutEntriesOpensNothing(t *testing.T) {
	font := testFont(t)
	target := widget.NewButton(widget.NewLabel(widget.TextFace{Font: font, Px: 14}, "row", 0), 4, 4)
	menu := NewContextMenu(font, target, func() []widget.MenuItem { return nil })
	if items := menutest.RightClick(t, inRow(menu), target, widget.Size{W: 200, H: 40}); items != nil {
		t.Errorf("a menu without entries opened %q", menutest.Labels(items))
	}
}

func inRow(w widget.Widget) *widget.Box { return widget.NewBox(widget.Row, 0, 0).Append(w, false) }
