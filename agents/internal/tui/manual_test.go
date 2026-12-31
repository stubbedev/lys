package tui

import (
	"testing"

	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
)

func TestTheManualShowsTheClient(t *testing.T) {
	from := at(100, 40).open(servicetest.Knots)
	from.dir, from.theme = servicetest.Weather, "catppuccin-mocha"
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		var s config.StylingConfig
		style(&s)
		if s.Appearance == config.AppearanceLight {
			t.Skip("the client has dark themes alone")
		}
		in := dark
		in.scale = 2
		run(t, servicetest.ForTheManual, from, func(c *client) {
			windowtest.Goldens(nil).Keep(t, in.drawn(t, c.ui.View(), from.cols, from.rows), name("agents-terminal"))
		})
	})
}
