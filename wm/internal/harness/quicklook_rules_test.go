package harness

import (
	"errors"
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/config"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

const steamRules = `rules:
- app_id: ^steam$
  float: true
- app_id: ^steam$
  tile: true
  title: ^Steam$
- app_id: ^steam$
  size: 400x900
  tile: true
  title: ^Friends List$
- app_id: ^steam_app_
  tearing: true
`

func withUserRules(t *testing.T, yaml string) func(*compositor.Config) {
	t.Helper()
	parsed, err := config.Parse("config.yaml", []byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Warnings) != 0 || len(parsed.Rules) == 0 {
		t.Fatalf("the user rules parsed to %d rules with warnings %v", len(parsed.Rules), parsed.Warnings)
	}
	return func(cfg *compositor.Config) { cfg.Rules = parsed.Rules }
}

func appQuickLook(c *testclient.Client, title string) *testclient.Window {
	return c.WindowWith(title, fill(quickLookColor), func(w *testclient.Window) error {
		return errors.Join(w.Toplevel.SetAppID(wmipc.QuickLookAppID), w.Toplevel.SetMinSize(32, 32))
	})
}

func tiled(title string) func(*headless.Backend, *compositor.Compositor) bool {
	return func(_ *headless.Backend, c *compositor.Compositor) bool {
		for _, w := range c.Snapshot().Windows {
			if w.Title == title {
				return !w.Floating && w.Rect.Width > 0
			}
		}
		return false
	}
}

func openOverTiledFiles(t *testing.T, h *Harness) *testclient.Client {
	t.Helper()
	c := testclient.Connect(t, h.Socket())
	files := c.Window("files", testclient.Fill(0, 0, 0xff))
	c.DispatchUntil("the file manager to map", files.Mapped)
	h.Eventually("the file manager tiled", tiled("files"))
	launcher := launcherOverlay(c)
	c.DispatchUntil("the launcher to map", launcher.Mapped)
	h.Eventually("the launcher over the file manager", showing(60, 30, launcherColor))
	look := appQuickLook(c, "look")
	c.DispatchUntil("Quick Look to map", look.Mapped)
	return c
}

func TestQuickLookFloatsCentredAboveTheLauncherBesideUnrelatedUserRules(t *testing.T) {
	t.Parallel()
	h := StartWith(t, withUserRules(t, steamRules), small)
	openOverTiledFiles(t, h)
	h.Eventually("Quick Look floating, centred on the output", floatingAt("look", image.Rect(48, 18, 112, 82)))
	h.Eventually("Quick Look drawn over the launcher", showing(60, 30, quickLookColor))
	h.Eventually("the file manager still tiled", tiled("files"))
}

func TestAUserRuleAfterTheBuiltInOneTilesQuickLookUnderTheLauncher(t *testing.T) {
	t.Parallel()
	h := StartWith(t, withUserRules(t, steamRules+"- app_id: ^dev\\.stubbe\\.lys\\.QuickLook$\n  tile: true\n"), small)
	openOverTiledFiles(t, h)
	h.Eventually("Quick Look tiled by the user's rule", tiled("look"))
	h.Eventually("the launcher over the tiled Quick Look", showing(60, 30, launcherColor))
}
