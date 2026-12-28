package widget

import "github.com/stubbedev/lys/lib/render"

// legibleSteps is how many steps a color that cannot be read goes toward
// black or white in.
const legibleSteps = 16

// legible is ink as it can be read on ground, both opaque: itself where it
// contrasts enough (wcagAA), else darkened or lightened no further than it
// takes.
func legible(ink, ground render.Color) render.Color {
	end := render.RGB(0, 0, 0)
	if white := render.RGB(0xff, 0xff, 0xff); contrastRatio(white, ground) > contrastRatio(end, ground) {
		end = white
	}
	for i := range legibleSteps {
		if c := mixOpaque(ink, end, float64(i)/legibleSteps); contrastRatio(c, ground) >= wcagAA {
			return c
		}
	}
	return end
}

// mixOpaque is the opaque color share of the way from a to b.
func mixOpaque(a, b render.Color, share float64) render.Color {
	mix := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*share + 0.5) }
	return render.RGB(mix(a.R(), b.R()), mix(a.G(), b.G()), mix(a.B(), b.B()))
}

// over is the opaque color tint makes of ground.
func over(tint, ground render.Color) render.Color {
	s := tint.Straight()
	return mixOpaque(ground, render.RGB(s[0], s[1], s[2]), float64(s[3])/0xff)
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
		c = legible(ink, ground)
		l[k] = c
	}
	return c
}
