package widget

import "github.com/stubbedev/lys/lib/render"

// visibleRows is the half-open range of a stack of n rows, lineH tall
// from top, that cv's clip reaches, each row inking over past its box:
// the rows a paint draws, so a frame clipped to one row paints that row
// whatever the document's length.
func visibleRows(cv *render.Canvas, top, lineH, n, over int) (first, last int) {
	if lineH <= 0 {
		return 0, n
	}
	clip := cv.UnmapRect(cv.Clip())
	first = min(max(floorDiv(clip.Y-over-top, lineH), 0), n)
	last = min(max(-floorDiv(top-clip.Y-clip.H-over, lineH), first), n)
	return first, last
}
