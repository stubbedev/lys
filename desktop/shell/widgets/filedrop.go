package widgets

import (
	"slices"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// FileDrop takes, in a pane, the files dropped on it, and marks the pane with
// Class while they are over it.
type FileDrop struct {
	Mark    interface{ SetClass(name string, on bool) }
	Class   string
	Dropped func(paths []string, at widget.Point)
}

// DragEnter implements widget.DragEnterer.
func (d FileDrop) DragEnter(mimes []string, _ widget.Point) string {
	if !slices.Contains(mimes, mediatype.URIList) {
		return ""
	}
	d.Mark.SetClass(d.Class, true)
	return mediatype.URIList
}

// DragLeave implements widget.DragLeaver.
func (d FileDrop) DragLeave() { d.Mark.SetClass(d.Class, false) }

// Drop implements widget.Dropper.
func (d FileDrop) Drop(_ string, data []byte, at widget.Point) {
	d.DragLeave()
	if paths := transfer.FilePaths(transfer.ParseURIList(data)); len(paths) > 0 {
		d.Dropped(paths, at)
	}
}
