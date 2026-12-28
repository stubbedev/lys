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
				ink := eventInkOf(th, color, look)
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
			key := fmt.Sprint(eventInkOf(th, blue, look))
			if other, ok := seen[key]; ok {
				t.Errorf("%+v looks as %+v does", look, other)
			}
			seen[key] = look
		}
	}
}
