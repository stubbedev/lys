package tui

import (
	"image/color"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
)

var light = terminal{
	paper:  color.RGBA{0xef, 0xf1, 0xf5, 0xff},
	ink:    color.RGBA{0x4c, 0x4f, 0x69, 0xff},
	colors: map[ansi.BasicColor]color.RGBA{lipgloss.Green: {0x40, 0xa0, 0x2b, 0xff}, lipgloss.Red: {0xd2, 0x0f, 0x39, 0xff}, lipgloss.Blue: {0x1e, 0x66, 0xf5, 0xff}, lipgloss.BrightBlack: {0x6c, 0x6f, 0x85, 0xff}},
}

func TestTheManualShowsTheWindow(t *testing.T) {
	const cols, rows = 100, 34
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		var s config.StylingConfig
		style(&s)
		in := dark
		if s.Appearance == config.AppearanceLight {
			in = light
		}
		in.scale = 2
		runAs(t, func(c *Config) { c.Dir = servicetest.Weather }, servicetest.ForTheManual, cols, rows, func(h *harness) {
			h.press(onward)
			windowtest.Goldens(nil).Keep(t, in.drawn(t, h.c.View(), cols, rows), name("agents-terminal"))
		})
	})
}
