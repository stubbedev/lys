package settings

import (
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// formGrid lines a form's fields up: their labels share one column,
// and the fields (dropdowns, spins, entries) at the end of their row
// share another, so the controls of one form start and end at one x;
// every control of one line at its row's end (a field, a switch, a
// button) takes the height of the tallest of them, so a switch's row
// stands as tall as a field's, while a control of several lines (a
// button over its command) stands its own height, leaving the fields
// theirs.
type formGrid struct {
	k        *kit
	labels   *widget.SizeGroup
	controls *widget.SizeGroup
	heights  *widget.SizeGroup
}

func (k *kit) formGrid() formGrid {
	return formGrid{
		k:        k,
		labels:   widget.NewSizeGroup(widget.SizeGroupHorizontal),
		controls: widget.NewSizeGroup(widget.SizeGroupHorizontal),
		heights:  widget.NewSizeGroup(widget.SizeGroupVertical),
	}
}

// label is text in the grid's label column, with classes, styled as
// the title of the row the form is in.
func (g formGrid) label(text string, classes ...string) widget.Widget {
	return g.labels.Add(g.k.label(text, append([]string{itemTitle}, classes...)...))
}

// field is the row of a card's field over its control: beside its label, or
// the control alone across the row for one without.
func (g formGrid) field(f cardField, ctl control, labelClasses ...string) *reflow {
	if f.label == "" {
		return newReflow(0).add(alignedOf(ctl.widget()), true, widget.AlignFill)
	}
	return g.row(g.label(locale.T().Get(f.label), labelClasses...), ctl.widget(), f.fill)
}

// itemTitle is the class lys-ui's Item styles its title by.
const itemTitle = "title"

// row is a field: label (from label) then ctl, which takes the spare
// width with fill and otherwise sits at the row's end, in the field
// column when controlFit holds it there; the actions ctl has of its own
// stand ahead of it, as on a row's line, and more follow it. A row too
// narrow for them side by side stacks them, the label over the
// control.
func (g formGrid) row(label widget.Widget, ctl widget.Widget, fill bool, more ...widget.Widget) *reflow {
	row := newReflow(widget.Current().Spacing)
	row.add(alignedOf(label), !fill, widget.AlignCenter)
	if a, ok := partAt[interface{ rowActions() []widget.Widget }](ctl); ok {
		for _, w := range a.rowActions() {
			row.add(alignedOf(w), false, widget.AlignCenter)
		}
	}
	g.k.spinOf(ctl)
	if !fill {
		fit := controlFit(ctl)
		_, single := ctl.(interface{ Role() widget.Role })
		if fit == widget.ItemControlColumn {
			ctl = g.controls.Add(ctl)
		}
		if single || fit == widget.ItemControlColumn {
			ctl = g.heights.Add(ctl)
		}
	}
	row.add(alignedOf(ctl), fill, widget.AlignCenter)
	for _, w := range more {
		row.add(alignedOf(w), false, widget.AlignCenter)
	}
	return row
}
