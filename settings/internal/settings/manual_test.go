package settings

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/pause"
	"github.com/stubbedev/lys/secrets/vault"
	"github.com/stubbedev/lys/settings/internal/accounts"
)

const manualAddress = "sam@example.org"

func manualAgents(t *testing.T, k *kit) {
	if err := k.store.set("agents.approvals", string(config.AgentApprovalsNever)); err != nil {
		t.Fatal(err)
	}
	withModels(t, k)
	k.agents = func() (agentsControl, error) { return someProjects(), nil }
	k.host.env = atHome
}

// manualAccounts has two accounts of which all is well.
func manualAccounts(_ *testing.T, k *kit) {
	home := accountsapi.Account{
		ID: "home", Name: "Home", Identity: accountsapi.Identity{Name: "Sam Rivers", Address: manualAddress}, Services: accountsapi.Services(),
	}
	club := accountsapi.Account{
		ID: "club", Name: "Hiking Club", Identity: accountsapi.Identity{Name: "Sam Rivers", Address: "sam@club.example"},
		Services: []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceCalendar},
	}
	r := (&accountsRig{k: k, pickers: &fakePickers{}}).on(&fakeOnlineAccounts{all: []accountsapi.Account{home, club}})
	for _, a := range r.ctl.all {
		for i, s := range a.Services {
			r.said(s, a.ID, accountsapi.StateConnected, "", time.Duration(i*5)*time.Minute+time.Second)
		}
	}
}

func manualUsers(t *testing.T, k *kit) {
	bus := dbustest.Start(t)
	enrolled := []string{"right-index-finger"}
	serveFprint(t, bus, true, &enrolled, new(atomic.Bool))
	k.systemBus = func() (*dbus.Conn, error) { return dbus.Connect(bus.Address) }
	serveAccounts(k, fakeAccount{name: "sam", full: "Sam Rivers", uid: uint32(os.Getuid()), kind: accounts.Admin},
		fakeAccount{name: "noor", full: "Noor Haddad", uid: 50001}, fakeAccount{name: "eli", full: "Eli Park", uid: 50002})
}

func manualMCP(t *testing.T, k *kit) {
	for path, v := range map[string]any{
		mcpDenyGroups: []any{"secret", "vault"}, mcpDenyTools: []any{"app_run", "vpn_connect"},
		mcpFilesPaths: []any{"~/.ssh", "~/Documents/taxes"},
	} {
		if err := k.store.set(path, v); err != nil {
			t.Fatal(err)
		}
	}
}

func manualBattery(t *testing.T, k *kit) {
	battery := laptop()
	battery.state.profiles.Profiles = append(battery.state.profiles.Profiles, powerprofiles.ProfilePerformance)
	battery.state.lysPower, battery.state.charge = true, charge.State{Limit: charge.Limit80, Reason: charge.ReasonHolding}
	k.power = func() (powerControl, error) { return battery, nil }
	backup := usrUnit(t, me(), "syncthing.service")
	k.pausing = func() (pauseControl, error) {
		return &fakePausing{
			st:    pause.State{Picks: []pause.Unit{backup}, Entries: []pause.Entry{{Unit: backup, Status: pause.StatusPaused}}},
			cands: []pauseCandidate{{unit: backup, description: "Syncthing"}},
		}, nil
	}
}

func manualVault(_ *testing.T, k *kit) {
	open := &fakeVault{
		st:        vault.Status{State: vault.StateUnlocked, Email: manualAddress, Items: 128, LastSync: k.clock.Now().Add(-4 * time.Minute)},
		folderSet: []string{"Desktop", "Home"},
	}
	k.vault = func() (vaultControl, error) { return open, nil }
}

func TestTheManualShowsTheWindow(t *testing.T) {
	treetest.BundledIcons(t)
	for _, page := range []struct {
		name, id string
		set      func(*testing.T, *kit)
	}{
		{"settings-agents", agentsPageID, manualAgents},
		{"settings-accounts", onlineAccountsID, manualAccounts},
		{"settings-users", usersID, manualUsers},
		{"settings-mcp", mcpPageID, manualMCP},
		{"settings-battery", powerPageID, manualBattery},
		{"settings-bitwarden", "bitwarden", manualVault},
	} {
		t.Run(page.id, func(t *testing.T) {
			windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
				k := testKit(t, "")
				k.face = treetest.ShippedFaces(t)(false, false)
				var s config.StylingConfig
				style(&s)
				for path, v := range map[string]any{"styling.appearance": string(s.Appearance), "styling.palette_base_theme": s.PaletteBaseTheme} {
					if err := k.store.set(path, v); err != nil {
						t.Fatal(err)
					}
				}
				page.set(t, k)
				size := treetest.ReportSize{W: windowWidth, H: windowHeight, Num: windowtest.ManualScale}
				d, win := frameWindowOf(t, k, treetest.DrawRaster, size, page.id)
				win.openPage(page.id)
				settle(t, d)
				windowtest.Goldens(nil).Keep(t, windowtest.Shown(t, d.Frames, render.Rect{W: windowWidth, H: windowHeight}), name(page.name))
			})
		})
	}
}
