package widgets

import "github.com/stubbedev/lys/ui/widget"

// SmallRing is a ring of the size of an icon, empty at first.
func SmallRing() *widget.ProgressRing {
	r := widget.NewProgressRing(0)
	r.AddClass("small-ring")
	return r
}
