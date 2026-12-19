package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/shell/shell/menutest"
	"github.com/stubbedev/lys/shell/shell/powermenu"
	"github.com/stubbedev/lys/ui/widget"
)

func TestUserSessionRowContextMenu(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfg := config.Defaults()
	cfg.Dashboard.UserSession.Actions = []config.SessionAction{config.SessionActionLock, config.SessionActionPowerOff}
	ctx := newTestContext(t, cfg)
	ctx.Account = func() (useraccount.Account, error) { return useraccount.Account{Name: "alice", Home: home}, nil }
	var ran []powermenu.Action
	ctx.PowerMenu = powermenu.New(powermenu.Deps{
		Config: func() *config.Config { return cfg },
		Run:    func(a powermenu.Action, _ config.PowerCommand) { ran = append(ran, a) },
		Font:   ctx.Font,
	})
	card := userSessionSection(ctx)
	row := findByClass(card, "dashboard-user-session").(*widget.Item)
	items := menutest.RightClick(t, card, row, widget.Size{W: 380, H: 80})
	lock, off := sessionPowerAction(config.SessionActionLock), sessionPowerAction(config.SessionActionPowerOff)
	if got, want := menutest.Labels(items), []string{lock.Label(), off.Label()}; !slices.Equal(got, want) {
		t.Fatalf("the session menu = %q, want %q", got, want)
	}
	menutest.Choose(t, items, lock.Label())
	if !slices.Equal(ran, []powermenu.Action{lock}) {
		t.Errorf("choosing Lock ran %v", ran)
	}
}
