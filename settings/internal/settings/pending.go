package settings

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// pagePlace is a place in a page a part of it lands in the first time the
// layout reaches it: the page's content lays out the view and a little
// past it, so the frame that shows the page builds only what that view
// meets, the rest over the frames after it, from the top down, as the
// columns holding it back lay it out. It measures empty before the page
// lays it out, so a column holds it back by its reach as a child it
// knows, not one it has never seen.
type pagePlace struct {
	*widget.Box
	build func(box *widget.Box)
}

func newPlace(build func(box *widget.Box)) *pagePlace {
	place := &pagePlace{Box: widget.NewBox(widget.Column, 0, 0), build: build}
	place.Box.Measure(widget.Column, widget.Unknown)
	return place
}

// waiting reports whether the layout has yet to reach the place.
func (p *pagePlace) waiting() bool { return p.build != nil }

func (p *pagePlace) Measure(axis widget.Axis, forSize int) widget.Sizes {
	p.fill()
	return p.Box.Measure(axis, forSize)
}

func (p *pagePlace) Arrange(r render.Rect) {
	p.fill()
	p.Box.Arrange(r)
}

// fill builds what the place holds, once, linked under it before
// anything measures it.
func (p *pagePlace) fill() {
	build := p.build
	if build == nil {
		return
	}
	p.build = nil
	p.InvalidateLayout()
	build(p.Box)
	widget.LinkBelow(p)
}

// place holds a part of the page out of the tree until the layout
// reaches it, building it then with the page's spin widths, as a part
// built after the page joins them.
func (p *settingsPage) place(build func(box *widget.Box)) *pagePlace {
	place := newPlace(func(box *widget.Box) {
		defer p.k.buildingOn(p.spins)()
		defer buildingPage(p.k, p)()
		build(box)
		p.unbuilt--
		p.finish()
	})
	p.places = append(p.places, place)
	p.unbuilt++
	return place
}

// land builds the places the layout has yet to reach, through the one
// holding the target i, so a reveal of a row below the view finds it.
func (p *settingsPage) land(i int) {
	for _, place := range p.places {
		if len(p.targets) > i {
			return
		}
		if place.waiting() {
			place.fill()
		}
	}
}

// landAll builds every place at once, a page laid out in one pass.
func (p *settingsPage) landAll() {
	for _, place := range p.places {
		place.fill()
	}
}

// finish links the rows that follow other fields and shows the sections
// once every part of the page is built.
func (p *settingsPage) finish() {
	if p.unbuilt > 0 {
		return
	}
	p.governDependents()
	p.showSections()
}
