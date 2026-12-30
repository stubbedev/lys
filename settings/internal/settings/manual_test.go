package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/render"
)

func TestTheManualShowsTheWindow(t *testing.T) {
	treetest.BundledIcons(t)
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		k := testKit(t, "")
		k.face = treetest.ShippedFaces(t)(false, false)
		var s config.StylingConfig
		style(&s)
		for path, v := range map[string]any{
			"styling.appearance": string(s.Appearance), "styling.palette_base_theme": s.PaletteBaseTheme,
			"agents.approvals": string(config.AgentApprovalsNever),
		} {
			if err := k.store.set(path, v); err != nil {
				t.Fatal(err)
			}
		}
		withModels(t, k)
		k.agents = func() (agentsControl, error) { return someProjects(), nil }
		k.host.env = atHome
		size := treetest.ReportSize{W: windowWidth, H: windowHeight, Num: windowtest.ManualScale}
		d, win := frameWindowOf(t, k, treetest.DrawRaster, size, agentsPageID)
		win.openPage(agentsPageID)
		settle(t, d)
		windowtest.Goldens(nil).Keep(t, windowtest.Shown(t, d.Frames, render.Rect{W: windowWidth, H: windowHeight}), name("settings-agents"))
	})
}
