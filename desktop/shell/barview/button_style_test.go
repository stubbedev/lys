package barview

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// A button's numeric label takes its width floor on its first measure,
// once its container links the button, and styles once under its
// ancestors (#577): measuring it while the button was built styled the
// label and its revealers alone and again once linked. A class added to
// the label afterwards still restyles it, so the count is the work, not
// a blanket zero.
func TestANumericButtonsLabelIsStyledOnceUnderItsButton(t *testing.T) {
	b := NewButton(config.Defaults(), treetest.Font(t), nil, "5%")
	if got := widget.RestyleCount(b); got != 0 {
		t.Errorf("a new button's numeric label styled %d widgets before linking, want none", got)
	}
	root := widget.NewBox(widget.Row, 0, 0)
	root.Append(b, false)
	widget.SizeWithin(root, widget.Size{W: 300, H: 40})
	root.Arrange(render.Rect{W: 300, H: 40})
	if got := widget.RestyleCount(b); got == 0 {
		t.Error("the button's first layout styled nothing, want its label styled under it")
	}
	if got := widget.RestyledAgainCount(b); got != 0 {
		t.Errorf("the button's first layout styled %d widgets again, want each once", got)
	}
	if floor := b.LabelFloor(); floor <= 0 {
		t.Errorf("the numeric label floor is %d, want its first measure's width", floor)
	}
	before := widget.RestyleCount(b)
	b.Label().AddClass("changed")
	b.Label().Measure(widget.Row, widget.Unknown)
	if got := widget.RestyleCount(b); got <= before {
		t.Errorf("a class added to the label restyled the button's %d widgets, want past %d", got, before)
	}
}
