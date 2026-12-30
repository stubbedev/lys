package widgets

import (
	"slices"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// FileDrop takes, in a pane, the files and links dropped on it, and marks the pane with
// Class while they are over it.
type FileDrop struct {
	Mark  interface{ SetClass(name string, on bool) }
	Class string
	// Dropped takes files, nil where only links are taken.
	Dropped func(paths []string, at widget.Point)
	// Linked takes links with their titles, nil where only files are taken.
	Linked func(links []transfer.Link, at widget.Point)
}

func (d FileDrop) takes() []string {
	var kinds []string
	if d.Linked != nil {
		kinds = append(kinds, mediatype.TitledLink)
	}
	if d.Dropped != nil {
		kinds = append(kinds, mediatype.URIList)
	}
	return kinds
}

// DragEnter implements widget.DragEnterer.
func (d FileDrop) DragEnter(mimes []string, _ widget.Point) string {
	kind := transfer.Pick(d.takes(), func(kind string) bool { return slices.Contains(mimes, kind) })
	if kind != "" {
		d.Mark.SetClass(d.Class, true)
	}
	return kind
}

// DragLeave implements widget.DragLeaver.
func (d FileDrop) DragLeave() { d.Mark.SetClass(d.Class, false) }

// Drop implements widget.Dropper.
func (d FileDrop) Drop(kind string, data []byte, at widget.Point) {
	d.DragLeave()
	var paths []string
	var links []transfer.Link
	if kind == mediatype.TitledLink {
		paths, links = transfer.SplitFiles(transfer.ParseLinks(data))
	} else {
		paths = transfer.FilePaths(transfer.ParseURIList(data))
	}
	if len(paths) > 0 && d.Dropped != nil {
		d.Dropped(paths, at)
	}
	if len(links) > 0 {
		d.Linked(links, at)
	}
}
