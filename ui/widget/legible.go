package widget

import (
	"math"

	"github.com/stubbedev/lys/lib/render"
)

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
func readsAt(c render.Color, grounds ...render.Color) float64 {
	worst := math.Inf(1)
	for _, ground := range grounds {
		worst = min(worst, contrastRatio(c, ground))
	}
	return worst
}

// bestOn is black or white, whichever reads better over grounds.
func bestOn(grounds ...render.Color) render.Color {
	black, white := render.RGB(0, 0, 0), render.RGB(0xFF, 0xFF, 0xFF)
	if readsAt(black, grounds...) > readsAt(white, grounds...) {
		return black
	}
	return white
}

// legible is the colour nearest from on the way to sure that has the contrast
// least over grounds: sure itself where nothing before it does.
func legible(least float64, from, sure render.Color, grounds ...render.Color) render.Color {
	const steps = 10
	for i := range steps {
		if c := mix(from, sure, float64(i)/steps); readsAt(c, grounds...) >= least {
			return c
		}
	}
	return sure
}

// markOver is the colour nearest c, on the way to the text, that a mark stands
// out by on every surface of t.
func (t *Theme) markOver(c Color) Color {
	surfaces := [...]Color{t.Bg, t.Surface, t.CardColor(), t.PopoverColor(), t.MutedColor(), t.SidebarColor()}
	for i, s := range surfaces {
		surfaces[i] = flattened(s, t.Bg)
	}
	return legible(markContrast, flattened(c, t.Bg), flattened(t.Text, t.Bg), surfaces[:]...)
}

// inkOn is an ink on the ground it is read on.
type inkOn struct{ ink, ground render.Color }

// inksHeld bounds the inks a legibleInks remembers.
const inksHeld = 256

// legibleInks remembers what legible makes of the inks a view paints with.
type legibleInks map[inkOn]render.Color

func (l legibleInks) on(ink, ground render.Color) render.Color {
	k := inkOn{ink, ground}
	c, ok := l[k]
	if !ok {
		if len(l) >= inksHeld {
			clear(l)
		}
		c = legible(wcagAA, ink, bestOn(ground), ground)
		l[k] = c
	}
	return c
}
