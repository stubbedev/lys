package widget

import "github.com/stubbedev/lys/lib/render"

// eventLook is what about an event its colours follow besides its
// calendar's colour.
type eventLook struct {
	state          EventState
	past, selected bool
}

// eventInk is an event's colours over a view's background.
type eventInk struct {
	// fill is the event's box and stripe the hatching over it, zero where
	// there is none.
	fill, stripe render.Color
	// bar marks the calendar: the leading edge, a dot, a check circle.
	bar render.Color
	// title and detail are the text's, detail the quieter.
	title, detail render.Color
}

// How strongly an event's box takes its calendar's colour, by whether the
// theme is dark, and how much of that a past event and the ground between
// a tentative one's stripes keep.
const (
	eventFillDark  = 0.3
	eventFillLight = 0.18
	pastStrength   = 0.45
	hatchStrength  = 0.45
	pastBar        = 0.55
	busyFill       = 0.16
	quietText      = 0.35
)

// eventInkOf is the colours of an event of a calendar coloured color on
// th's background, its text readable (wcagAA) whatever color is.
func eventInkOf(th *Theme, color render.Color, look eventLook) eventInk {
	base := render.RGB(th.Bg.R(), th.Bg.G(), th.Bg.B())
	tint := flattened(color, base)
	if color == 0 || look.state == EventBusy {
		tint = flattened(th.TextMuted, base)
	}
	if look.selected {
		return selectedInk(tint)
	}
	strength := eventFillLight
	if th.IsDark() {
		strength = eventFillDark
	}
	if look.state == EventBusy {
		strength = busyFill
	}
	bar := tint
	if look.past {
		strength *= pastStrength
		bar = mix(base, tint, pastBar)
	}
	ink := eventInk{fill: mix(base, tint, strength), bar: bar}
	grounds := [2]render.Color{ink.fill, ink.fill}
	switch look.state {
	case EventTentative:
		ink.stripe = ink.fill
		ink.fill = mix(base, tint, float64(strength*hatchStrength))
		grounds[1] = ink.fill
	case EventDeclined:
		ink.fill, grounds = base, [2]render.Color{base, base}
	}
	text := flattened(th.Text, base)
	if readsAt(text, grounds) < wcagAA {
		text = bestOn(grounds)
	}
	if readsAt(text, grounds) < wcagAA {
		ink.stripe, grounds[0] = ink.fill, ink.fill
		text = bestOn(grounds)
	}
	quiet := look.past || look.state == EventBusy || look.state == EventDeclined
	ink.detail = legible(mix(text, tint, quietText), text, grounds)
	if ink.title = legible(mix(text, tint, float64(quietText/2)), text, grounds); quiet {
		ink.title = legible(mix(ink.fill, text, 0.5), text, grounds)
		ink.detail = ink.title
	}
	return ink
}

// nearlyWhite is the contrast from which white text is worth deepening
// the colour under it for.
const nearlyWhite = 3

// selectedInk fills an event with its colour whole: under white text, the
// colour deepened as far as that takes to read, or under black where the
// colour is too light for white.
func selectedInk(tint render.Color) eventInk {
	const steps = 20
	black, white := render.RGB(0, 0, 0), render.RGB(0xFF, 0xFF, 0xFF)
	if contrastRatio(white, tint) < nearlyWhite {
		return eventInk{fill: tint, bar: black, title: black, detail: black}
	}
	fill := tint
	for i := 1; contrastRatio(white, fill) < wcagAA; i++ {
		fill = mix(tint, black, float64(i)/steps)
	}
	return eventInk{fill: fill, bar: white, title: white, detail: white}
}

// flattened is c as it shows over the opaque base.
func flattened(c, base render.Color) render.Color {
	if c.A() == 0xFF {
		return c
	}
	rest := uint32(0xFF - c.A())
	over := func(top, below uint8) uint8 { return uint8(min(0xFF, uint32(top)+uint32(below)*rest/0xFF)) }
	return render.RGB(over(c.R(), base.R()), over(c.G(), base.G()), over(c.B(), base.B()))
}

// readsAt is the contrast of c over whichever of grounds it reads worst on.
func readsAt(c render.Color, grounds [2]render.Color) float64 {
	return min(contrastRatio(c, grounds[0]), contrastRatio(c, grounds[1]))
}

// bestOn is black or white, whichever reads better over grounds.
func bestOn(grounds [2]render.Color) render.Color {
	black, white := render.RGB(0, 0, 0), render.RGB(0xFF, 0xFF, 0xFF)
	if readsAt(black, grounds) > readsAt(white, grounds) {
		return black
	}
	return white
}

// legible is the colour nearest from on the way to sure that reads over
// grounds: sure itself where nothing before it does.
func legible(from, sure render.Color, grounds [2]render.Color) render.Color {
	const steps = 10
	for i := range steps {
		if c := mix(from, sure, float64(i)/steps); readsAt(c, grounds) >= wcagAA {
			return c
		}
	}
	return sure
}
