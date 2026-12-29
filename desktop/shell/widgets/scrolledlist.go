package widgets

import "github.com/stubbedev/lys/ui/widget"

// ScrolledList is area, which shows list, beside the list's scrollbar.
func ScrolledList(list *widget.List, area widget.Widget) *widget.Box {
	box := widget.NewBox(widget.Row, 0, 0)
	box.Append(area, true)
	box.Append(widget.NewScrollbar(list, widget.Column), false)
	return box
}
