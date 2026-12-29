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
			got := legible(wcagAA, ink, bestOn(ground), ground)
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
			c := b.colorsOf(DiffSide(side))
			line := flattened(c.line, th.Bg)
			b.ground = flattened(c.word, line)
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

// The outline of a check and the ring of a chosen command stand out by 3:1 from
// every surface, whatever border and accent the theme has.
func TestMarksStandOutFromEverySurface(t *testing.T) {
	t.Cleanup(func() { SetTheme(nil) })
	for _, base := range []*Theme{DarkTheme(), LightTheme(), HighContrastTheme()} {
		for i, own := range append(colorSweep()[2:], 0) {
			if own != 0 && i%13 != 0 {
				continue
			}
			th := *base
			if own != 0 {
				th.Accent, th.Input = own, own
			}
			SetTheme(&th)
			outline := func(on bool) Color {
				c := NewCheckButton(on)
				arrangeTree(t, c, 40, 40)
				data, b := paintTree(c, 40, 40), c.check.Bounds()
				for x := b.X; x < b.X+b.W; x++ {
					if at := pixel(data, render.Stride(40), x, b.Y+b.H/2); at.A() == 0xFF {
						return at
					}
				}
				t.Fatalf("a check, checked %v, paints no box", on)
				return 0
			}
			list := NewCommandList(TextFace{Font: goldenFace(t), Px: 14}, CommandGroup{Items: []CommandItem{{Label: "One"}, {Label: "Two"}}})
			arrangeTree(t, list, 200, 120)
			ring := func(r *commandRow) Color {
				shadows := r.style(r).Shadow.List()
				if len(shadows) == 0 || !shadows[0].Inset {
					return 0
				}
				return toRenderShadow(shadows[0]).Color
			}
			if ring(list.rows[1]) != 0 {
				t.Error("a command that is not chosen has a ring")
			}
			for what, c := range map[string]Color{"an unchecked box": outline(false), "a checked box": outline(true), "the chosen command": ring(list.rows[0])} {
				for _, ground := range []Color{th.Bg, th.Surface, th.CardColor(), th.PopoverColor(), th.MutedColor(), th.SidebarColor()} {
					if got := contrastRatio(c, flattened(ground, th.Bg)); got < markContrast {
						t.Errorf("dark %v, %s: %s stands out from %s at %.2f", th.IsDark(), render.FormatHex(own), what, render.FormatHex(ground), got)
					}
				}
			}
		}
	}
}
