package client

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
)

const manualWidth = 1360

func TestTheManualShowsTheWindow(t *testing.T) {
	treetest.BundledIcons(t)
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		hs := newHarnessWith(t, released(t), setup{style: style, faces: treetest.ShippedFaces(t)}).start()
		win := newFrames(t, hs, manualWidth, windowHeight)
		win.scale(t, windowtest.ManualScale)
		win.shot(t, name("calendar"))
		hs.opensRelease(t)
		for range framesToArrive {
			win.frame(t)
		}
		win.shot(t, name("calendar-todos"))
	})
}
