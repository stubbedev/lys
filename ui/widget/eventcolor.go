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
// ground, which th's text is for, its own text readable (wcagAA) whatever
// color is.
func eventInkOf(th *Theme, ground, color render.Color, look eventLook) eventInk {
	base := render.RGB(ground.R(), ground.G(), ground.B())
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
	if readsAt(text, grounds[:]...) < wcagAA {
		text = bestOn(grounds[:]...)
	}
	if readsAt(text, grounds[:]...) < wcagAA {
		ink.stripe, grounds[0] = ink.fill, ink.fill
		text = bestOn(grounds[:]...)
	}
	quiet := look.past || look.state == EventBusy || look.state == EventDeclined
	ink.detail = legible(wcagAA, mix(text, tint, quietText), text, grounds[:]...)
	if ink.title = legible(wcagAA, mix(text, tint, float64(quietText/2)), text, grounds[:]...); quiet {
		ink.title = legible(wcagAA, mix(ink.fill, text, 0.5), text, grounds[:]...)
		ink.detail = ink.title
	}
	return ink
}

// markContrast is the least WCAG has a mark or large text stand out by, and
// so the contrast from which white text is worth deepening the colour under it
// for.
const markContrast = 3

// selectedInk fills an event with its colour whole: under white text, the
// colour deepened as far as that takes to read, or under black where the
// colour is too light for white.
func selectedInk(tint render.Color) eventInk {
	black, white := render.RGB(0, 0, 0), render.RGB(0xFF, 0xFF, 0xFF)
	if contrastRatio(white, tint) < markContrast {
		return eventInk{fill: tint, bar: black, title: black, detail: black}
	}
	return eventInk{fill: underWhite(tint, wcagAA), bar: white, title: white, detail: white}
}

// underWhite is c, deepened as far as white takes to stand out from it by
// least.
func underWhite(c render.Color, least float64) render.Color {
	const steps = 20
	black, white := render.RGB(0, 0, 0), render.RGB(0xFF, 0xFF, 0xFF)
	fill := c
	for i := 1; contrastRatio(white, fill) < least; i++ {
		fill = mix(c, black, float64(i)/steps)
	}
	return fill
}
