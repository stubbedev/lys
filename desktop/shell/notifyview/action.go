package notifyview

import (
	"slices"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Action is a button of a notification: the id it answers with, its label,
// the purpose that styles it (PurposeClass), and its icon and choices.
type Action struct {
	ID      string
	Label   string
	Purpose string
	fdnotify.ActionLook
}

// Buttons are what the buttons of a notification do.
type Buttons struct {
	// Press is the press of the button, or of the choice, that has id.
	Press func(id string)
	// Choosing hears the menu of a button's choices open and close.
	Choosing func(on bool)
}

// ActionButton is a's small outline button. One with choices opens a menu of
// them.
func ActionButton(face widget.TextFace, a Action, does Buttons) *widget.Button {
	b := widget.NewButton(actionFace(face, a), 0, 0)
	b.AddClass(css.Outline, css.Small)
	if class := PurposeClass(a.Purpose); class != "" {
		b.AddClass(class)
	}
	b.OnClick = func() { does.Press(a.ID) }
	if len(a.Choices) > 0 {
		b.OnClick = func() {
			does.Choosing(true)
			widget.OpenMenu(b, b, face, ChoiceItems(a, does.Press), widget.MenuOptions{Gap: widget.PopoverGap(), OnClosed: func() { does.Choosing(false) }})
		}
	}
	return b
}

// ActionRows lays out the buttons of actions, ActionsPerRow to a row that they
// split evenly. Those of a row with icons or choices have the room of what they
// hold, and go on below where the card is too narrow. Their classes start with
// class.
func ActionRows(face widget.TextFace, actions []Action, does Buttons, class string) *widget.Box {
	gap := widget.Current().Spacing / 2
	box := widget.NewBox(widget.Column, gap, 0)
	box.AddClass(class + "-actions")
	for chunk := range slices.Chunk(actions, ActionsPerRow) {
		buttons := make([]widget.Widget, len(chunk))
		for i, a := range chunk {
			b := ActionButton(face, a, does)
			b.AddClass(class + "-action-btn")
			buttons[i] = b
		}
		row := evenRow(buttons, gap)
		if slices.ContainsFunc(chunk, Action.looked) {
			row = roomyRow(buttons, gap)
		}
		row.AddClass(class + "-action-row")
		box.Append(row, false)
	}
	return box
}

type actionRow interface {
	widget.Widget
	AddClass(names ...string)
}

func evenRow(buttons []widget.Widget, gap int) actionRow {
	row := widget.NewBox(widget.Row, gap, 0)
	row.SetHomogeneous(true)
	for _, b := range buttons {
		row.Append(b, true)
	}
	return row
}

func roomyRow(buttons []widget.Widget, gap int) actionRow {
	row := widget.NewWrapBox(gap, gap, widget.JustifyFill)
	for _, b := range buttons {
		row.Append(b)
	}
	return row
}

// looked reports a button with more than its label.
func (a Action) looked() bool { return a.Icon != "" || len(a.Choices) > 0 }

func actionFace(face widget.TextFace, a Action) widget.Widget {
	if !a.looked() {
		label := widget.NewLabel(face, a.Label, 0)
		label.SetAlignment(render.AlignCenter)
		return label
	}
	row := widget.NewBox(widget.Row, widget.Current().Spacing/2, 0)
	row.AppendAligned(widget.NewButtonContent(face, a.Icon, a.Label), false, widget.AlignCenter)
	if len(a.Choices) > 0 {
		row.AppendAligned(widget.NewThemeIcon(symbolic.ChevronDown, int(face.Px)), false, widget.AlignCenter)
	}
	return widget.NewCenterBox(nil, row, nil)
}

// ChoiceItems are the choices of a, each pressed by its key.
func ChoiceItems(a Action, press func(id string)) []widget.MenuItem {
	items := make([]widget.MenuItem, len(a.Choices))
	for i, c := range a.Choices {
		items[i] = widget.MenuItem{Label: c.Label, OnClick: func() { press(c.Key) }}
	}
	return items
}
