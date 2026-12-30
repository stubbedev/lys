package client

import (
	"testing"

	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
)

func TestTheManualShowsTheWindow(t *testing.T) {
	treetest.BundledIcons(t)
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		hs := newHarness(t, servicetest.ForTheManual, setup{style: style, faces: treetest.ShippedFaces(t), memory: Remembered{Session: servicetest.Knots}})
		win := hs.StillFrames(hs.c.Root(), windowWidth, windowHeight)
		win.SetScale(windowtest.ManualScale)
		hs.shows(servicetest.Knots)
		hs.Do(hs.c.page.takeKeyboard)
		win.Draw()
		hs.Do(func() { hs.c.page.talk.lines.View.End() })
		win.Draw()
		win.Within("the window", hs.c.Root())
		win.Shot(nil, name("agents"))
	})
}
