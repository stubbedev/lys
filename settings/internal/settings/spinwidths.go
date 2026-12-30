package settings

import (
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/ui/widget"
)

// spinWidths makes the spins of one page one width: every spin as wide
// as the widest its value range makes one, and every unit after a spin
// as wide as the widest unit, so the spins of a page end on the control
// edge with their arrows on one x whatever their unit.
type spinWidths struct {
	spins []*widget.SpinButton
	// own is each spin's own least width, what its value range makes
	// it: the width it gives way to where its row is too narrow for the
	// page's.
	own map[*widget.SpinButton]int
	// chars is the width every spin of the page takes.
	chars int
	units *widget.SizeGroup
	// readings are the page's sliders' readings, one width, so every
	// slider of the page ends its track at one x whether a label or a
	// number field reads it.
	readings *widget.SizeGroup
}

// spinWidestChars caps the width a value range gives a spin, so one
// field of an unbounded range does not widen every spin of its page; a
// longer value pans in its field. An optional spin's placeholder, what
// it reads while it holds no value, is never capped: it shows whole.
const spinWidestChars = 6

func newSpinWidths() *spinWidths {
	return &spinWidths{
		own:      map[*widget.SpinButton]int{},
		units:    widget.NewSizeGroup(widget.SizeGroupHorizontal),
		readings: widget.NewSizeGroup(widget.SizeGroupHorizontal),
	}
}

// addSpin sizes s and the page's spins to the widest of them, each
// giving way down to its own width.
func (g *spinWidths) addSpin(s *widget.SpinButton) {
	if _, ok := g.own[s]; ok {
		return
	}
	least, _ := s.WidthChars()
	g.own[s] = max(min(least, spinWidestChars), utf8.RuneCountInString(s.Placeholder()))
	g.spins = append(g.spins, s)
	g.chars = max(g.chars, g.own[s])
	for _, o := range g.spins {
		g.hold(o)
	}
}

// follow sizes s to the page's spins without widening them: s takes
// their width, giving way down to its own, or its own where they are
// narrower or the page has none.
func (g *spinWidths) follow(s *widget.SpinButton) {
	if _, ok := g.own[s]; ok {
		return
	}
	least, _ := s.WidthChars()
	g.own[s] = max(min(least, spinWidestChars), utf8.RuneCountInString(s.Placeholder()))
	g.spins = append(g.spins, s)
	g.hold(s)
}

// hold gives s, one of the page's spins, the page's width again after
// something of its own (new digits) refitted it; a follower wider than
// the page's spins gives way to their width.
func (g *spinWidths) hold(s *widget.SpinButton) {
	chars := g.chars
	if chars == 0 {
		chars = g.own[s]
	}
	s.SetWidthChars(min(g.own[s], chars), chars)
}

// unit is a unit after a spin, as wide as the page's widest.
func (g *spinWidths) unit(label *widget.Label) widget.Widget { return g.units.Add(label) }

// spinField is a spin a row or a form holds as its control.
type spinField interface{ spinButton() *widget.SpinButton }

// spinOf joins ctl, when it is a spin, to the page's spin widths while a
// page is being built: a row's or a form's spin.
func (k *kit) spinOf(ctl widget.Widget) {
	if s, ok := partAt[spinField](ctl); ok {
		k.joinSpin(s.spinButton())
	}
}

// joinSpin joins s to the page's spin widths while a page is being
// built: a spin inside a compound editor, as wide as the page's others.
func (k *kit) joinSpin(s *widget.SpinButton) {
	if k.spins != nil {
		k.spins.addSpin(s)
	}
}

// followSpin sizes s to the page's spins without widening them while a
// page is being built: a spin a page's spins should not grow for, a
// Custom… choice's number of any range.
func (k *kit) followSpin(s *widget.SpinButton) {
	if k.spins != nil {
		k.spins.follow(s)
	}
}

// sliderLeastTrack is what a slider's track shortens to in a window too narrow
// for its length beside what else its row holds.
const sliderLeastTrack = 150

// readOf joins d's reading to the page's reading width while a page is
// being built.
func (k *kit) readOf(d *widgets.DebouncedSlider) *widgets.DebouncedSlider {
	d.Knob.SetLeastLength(sliderLeastTrack)
	if k.spins != nil {
		d.PlaceReading(k.spins.readings.Add)
	}
	return d
}

// buildingOn has widgets built until the returned restore join spins, the
// widths of the page they are built on after the page itself was: a
// card added or rebuilt later lines up with the page's fields.
func (k *kit) buildingOn(spins *spinWidths) (restore func()) {
	prev := k.spins
	k.spins = spins
	return func() { k.spins = prev }
}
