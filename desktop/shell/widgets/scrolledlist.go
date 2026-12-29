package widgets

import "github.com/stubbedev/lys/ui/widget"

// ScrolledList is area, which shows list, under the list's scrollbar. The rows
// have the same room on both sides of them.
func ScrolledList(list *widget.List, area widget.Widget) *widget.Overlay {
	list.AddClass("scrolled-list")
	return widget.NewOverlay().
		Append(area).
		AppendAligned(widget.NewScrollbar(list, widget.Column), widget.AlignEnd, widget.AlignFill)
}
