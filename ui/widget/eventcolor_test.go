package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func colorSweep() []render.Color {
	out := []render.Color{0, render.RGBA(0xFF, 0, 0, 0x40)}
	for r := 0; r <= 0xFF; r += 0x33 {
		for g := 0; g <= 0xFF; g += 0x33 {
			for b := 0; b <= 0xFF; b += 0x33 {
				out = append(out, render.RGB(uint8(r), uint8(g), uint8(b)))
			}
		}
	}
	return out
}

func everyLook() []eventLook {
	var out []eventLook
	for _, state := range []EventState{EventConfirmed, EventTentative, EventDeclined, EventBusy} {
		for _, past := range []bool{false, true} {
			for _, selected := range []bool{false, true} {
				out = append(out, eventLook{state, past, selected})
			}
		}
	}
	return out
}

func TestEventTextReadsOverAnyCalendarColour(t *testing.T) {
	for name, th := range map[string]*Theme{
		"dark": DarkTheme(), "light": LightTheme(), "high contrast": HighContrastTheme(),
		"middling": DarkTheme().WithBg(render.RGB(0x80, 0x80, 0x80)), "glass": DarkTheme().WithBg(render.RGBA(0x0A, 0x0A, 0x0A, 0xE0)),
	} {
		for _, color := range colorSweep() {
			for _, look := range everyLook() {
				ink := eventInkOf(th, th.Bg, color, look)
				for on, ground := range map[string]render.Color{"fill": ink.fill, "stripe": ink.stripe} {
					if ground == 0 {
						continue
					}
					for what, text := range map[string]render.Color{"title": ink.title, "detail": ink.detail} {
						if got := contrastRatio(text, ground); got < wcagAA {
							t.Fatalf("%s, %s, %+v: the %s over the %s reads at %.2f, want %v", name, render.FormatHex(color), look, what, on, got, wcagAA)
						}
					}
				}
			}
		}
	}
}

func TestAnEventsLooksDiffer(t *testing.T) {
	for _, th := range []*Theme{DarkTheme(), LightTheme()} {
		blue := render.RGB(0x14, 0x47, 0xE6)
		seen := map[string]eventLook{}
		for _, look := range everyLook() {
			if look.selected && (look.past || look.state != EventConfirmed) {
				continue
			}
			key := fmt.Sprint(eventInkOf(th, th.Bg, blue, look))
			if other, ok := seen[key]; ok {
				t.Errorf("%+v looks as %+v does", look, other)
			}
			seen[key] = look
		}
	}
}

// A view on a surface of its own mixes its events with that, or they fade into
// it where it is darker than the window behind.
func TestAnEventStandsOutFromTheSurfaceOfItsView(t *testing.T) {
	th := LightTheme()
	surface := render.RGB(0xEB, 0xDB, 0xB2)
	for _, color := range []render.Color{0, render.RGB(0x71, 0x71, 0x7B), render.RGB(0x2B, 0x7F, 0xFF), render.RGB(0x00, 0xA6, 0xA6)} {
		ink := eventInkOf(th, surface, color, eventLook{})
		if got := contrastRatio(ink.fill, surface); got < 1.1 {
			t.Errorf("%s stands out from the surface at %.2f", render.FormatHex(color), got)
		}
		if got := contrastRatio(ink.title, ink.fill); got < wcagAA {
			t.Errorf("%s: the title reads at %.2f", render.FormatHex(color), got)
		}
	}
}

func TestAViewsGroundIsItsOwnBackgroundOrTheWindows(t *testing.T) {
	ground := func() render.Color {
		g := newDiaryGrid(t, weekDiary(t), weekDays)
		arrangeTree(t, g, 700, 500)
		return g.ground()
	}
	loadCSS(t, "timegrid { background-color: transparent; }")
	if got, want := ground(), flattened(Current().Bg, Current().Bg); got != want {
		t.Errorf("without a background it is on %s, want the window's %s", render.FormatHex(got), render.FormatHex(want))
	}
	loadCSS(t, "timegrid { background-color: #ebdbb2; }")
	if got := ground(); got != render.RGB(0xEB, 0xDB, 0xB2) {
		t.Errorf("with one it is on %s", render.FormatHex(got))
	}
}
