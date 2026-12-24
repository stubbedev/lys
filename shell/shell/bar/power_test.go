package bar

import (
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/shell/powermenu"
	"github.com/stubbedev/lys/ui/app"
)

func TestLoadFileAppliesPower(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	good := "modules:\n  power:\n    lock-command: swaylock\n    shutdown-command: \"\"\n    reboot-command: \"\"\n    logout-command: loginctl kill-session\n"
	if err := osWrite(path, good); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if c.Power.LockCommand != config.ShellPowerCommand("swaylock") || !c.Power.ShutdownCommand.IsNone() || c.Power.LogoutCommand != config.ShellPowerCommand("loginctl kill-session") {
		t.Errorf("power = %+v", c.Power)
	}
	if c.Power.Icon().Name != symbolic.Power || !c.Power.Icon().Show {
		t.Errorf("icon = %+v", c.Power.Icon())
	}
	// The schema default left-click is the native :menu.
	if c.Power.Clicks().LeftClick.String() != ":menu" {
		t.Errorf("left-click = %q", c.Power.Clicks().LeftClick.String())
	}
}

func TestNewPowerRequiresAnIcon(t *testing.T) {
	cfg := config.Defaults()
	cfg.Power.IconName = ""
	ctx := newTestContext(t, cfg)
	if _, err := createOnHeadlessLoop(config.ModulePower, ctx); err == nil {
		t.Fatal("icon-show off: want an error, got a module")
	}
}

// TestPowerMenuVerbOpensTheMenu pins the :menu verb: it opens the
// native power menu, and with none it does nothing (no dropdown).
func TestPowerMenuVerbOpensTheMenu(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	opened := 0
	ctx.PowerMenu = powermenu.New(powermenu.Deps{
		Config: func() *config.Config { return cfg },
		Open: func(cfg app.LayerConfig) (powermenu.Window, error) {
			opened++
			return treetest.NewLayer(cfg, render.Rect{W: 1600, H: 1000}), nil
		},
		Run:  func(powermenu.Action, config.PowerCommand) {},
		Font: ctx.Font,
	})
	mod, err := createOnHeadlessLoop(config.ModulePower, ctx)
	if err != nil {
		t.Fatal(err)
	}
	menu := config.ClickAction{Kind: config.ClickShell, Command: ":menu"}
	mod.(interface{ RunAction(config.ClickAction) }).RunAction(menu)
	if opened != 1 || !ctx.PowerMenu.Open() {
		t.Errorf(":menu opened %d menus", opened)
	}
	ctx.PowerMenu = nil
	mod, _ = createOnHeadlessLoop(config.ModulePower, ctx)
	mod.(interface{ RunAction(config.ClickAction) }).RunAction(menu) // no menu: nothing
}
