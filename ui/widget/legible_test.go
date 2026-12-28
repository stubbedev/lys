package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vt"
)

func TestLegible(t *testing.T) {
	white, black := render.RGB(0xff, 0xff, 0xff), render.RGB(0, 0, 0)
	for _, ground := range []render.Color{white, black, render.RGB(0x80, 0x80, 0x80), render.RGB(0xdf, 0xf5, 0xe9)} {
		for _, ink := range []render.Color{white, black, render.RGB(0xf9, 0xf0, 0x6b), render.RGB(0x26, 0xa2, 0x69), ground} {
			got := legible(ink, ground)
			if contrastRatio(got, ground) < wcagAA {
				t.Errorf("%08x on %08x stays at %.1f:1", ink, ground, contrastRatio(got, ground))
			}
			if contrastRatio(ink, ground) >= wcagAA && got != ink {
				t.Errorf("%08x on %08x could be read and became %08x", ink, ground, got)
			}
		}
	}
}

func TestADiffsColorsAreLegibleOnItsTints(t *testing.T) {
	was := Current()
	t.Cleanup(func() { SetTheme(was) })
	for _, th := range []*Theme{DarkTheme(), LightTheme(), HighContrastTheme()} {
		SetTheme(th)
		r := newDiffRig(t, false, 600)
		b := r.blocks[1]
		for side := range b.parts {
			c := b.colorsOf(DiffSide(side)) //nolint:gosec // one of two
			line := over(c.line, th.Bg)
			b.ground = over(c.word, line)
			for _, rgb := range append(terminalDark[:], terminalLight[:]...) {
				ink := b.legibleInk(render.RGB(rgb[0], rgb[1], rgb[2]))
				if on, onWord := contrastRatio(ink, line), contrastRatio(ink, b.ground); min(on, onWord) < wcagAA {
					t.Errorf("dark %v: %x is %.1f:1 on a changed line and %.1f:1 on a changed word", th.IsDark(), rgb, on, onWord)
				}
			}
		}
	}
}

func TestATerminalsColorsAreLegibleOnItsGround(t *testing.T) {
	was := Current()
	t.Cleanup(func() { SetTheme(was) })
	for _, th := range []*Theme{DarkTheme(), LightTheme()} {
		SetTheme(th)
		g := NewTerminalView(TextFace{Font: monoTestFace(t), Px: 14}, TerminalConfig{}).grid
		g.refreshColors()
		for i := range uint8(16) {
			if pen := g.penFor(vt.Style{Foreground: vt.Indexed(i)}, g.colorsOf()); contrastRatio(pen.ink, g.ground()) < wcagAA {
				t.Errorf("dark %v: color %d is %.1f:1 on the ground", th.IsDark(), i, contrastRatio(pen.ink, g.ground()))
			}
		}
		own := g.colorsOf()[15]
		onBlue := g.penFor(vt.Style{Foreground: vt.Indexed(15), Background: vt.Indexed(4)}, g.colorsOf())
		if onBlue.ink != render.RGB(own[0], own[1], own[2]) {
			t.Errorf("dark %v: white on blue is drawn %08x, want it as the palette has it", th.IsDark(), onBlue.ink)
		}
	}
}
