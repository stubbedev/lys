package settings

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func trayItemsWith(t *testing.T, yaml string, l trayListing) (*kit, *trayItemsList) {
	t.Helper()
	k := testKit(t, yaml)
	k.trayItems = func() trayListing { return l }
	c, ok := partAt[*trayItemsList](fieldControl(k, k.store, pageRow(t, "systray", trayBlacklistPath)).widget())
	if !ok {
		t.Fatal("the systray page does not open on the running items")
	}
	return k, c
}

var discordAndSteam = trayListing{items: []trayItem{
	{id: "steam", title: "Steam", icon: "steam"},
	{id: "com.discord.Discord", title: "Discord", icon: "discord"},
}}

func TestTheRunningTrayItemsAreListedAndASwitchHidesOne(t *testing.T) {
	k, c := trayItemsWith(t, "", discordAndSteam)
	labels := treetest.Labels(c.widget())
	if d, s := slices.Index(labels, "Discord"), slices.Index(labels, "Steam"); d < 0 || s < d {
		t.Fatalf("the rows read %q, want Discord then Steam", labels)
	}
	switches := treetest.All[*widget.Switch](c.widget())
	if len(switches) != 2 || !switches[0].On() || !switches[1].On() {
		t.Fatalf("%d switches, want two on", len(switches))
	}
	switches[0].Toggle()
	if got := k.store.value(trayBlacklistPath); !slices.Equal(got.([]any), []any{"com.discord.Discord"}) {
		t.Fatalf("hiding Discord stored %v, want its exact id", got)
	}
	switches = treetest.All[*widget.Switch](c.widget())
	switches[0].Toggle()
	if got, _ := k.store.value(trayBlacklistPath).([]any); len(got) != 0 {
		t.Errorf("showing Discord again left %v", got)
	}
}

func TestATrayItemHiddenByAPatternSaysSoAndKeepsItsSwitch(t *testing.T) {
	k, c := trayItemsWith(t, "modules:\n  systray:\n    blacklist: ['*discord*']\n", discordAndSteam)
	sw := treetest.All[*widget.Switch](c.widget())[0]
	if sw.On() || sw.Enabled() {
		t.Fatalf("Discord under *discord*: switch on %v, enabled %v; want off and fixed", sw.On(), sw.Enabled())
	}
	if !slices.ContainsFunc(treetest.Labels(c.widget()), func(l string) bool { return strings.Contains(l, "*discord*") }) {
		t.Errorf("the row does not name the pattern: %q", treetest.Labels(c.widget()))
	}
	if steam := treetest.All[*widget.Switch](c.widget())[1]; !steam.On() || !steam.Enabled() {
		t.Error("Steam, which no pattern names, is not shown")
	}
	if got := k.store.value(trayBlacklistPath).([]any); !slices.Equal(got, []any{"*discord*"}) {
		t.Errorf("building the rows rewrote the blacklist: %v", got)
	}
}

func TestATrayItemsIconIsAnOverrideForItsExactID(t *testing.T) {
	k, c := trayItemsWith(t, "modules:\n  systray:\n    overrides:\n      - name: '*'\n        color: red\n", discordAndSteam)
	s := c.overrideIcon("steam")
	if err := s.set("ld-gamepad-symbolic"); err != nil {
		t.Fatal(err)
	}
	got := k.store.value(trayOverridesPath).([]any)
	if len(got) != 2 || got[0].(map[string]any)["name"] != "steam" || got[0].(map[string]any)["icon"] != "ld-gamepad-symbolic" {
		t.Fatalf("picking Steam's icon stored %v, want its own override ahead of the pattern", got)
	}
	if s.shown() != "ld-gamepad-symbolic" || c.overrideIcon("com.discord.Discord").shown() != "" {
		t.Error("the icons read back wrong")
	}
	s.unset()
	got = k.store.value(trayOverridesPath).([]any)
	if len(got) != 1 || got[0].(map[string]any)["name"] != "*" {
		t.Errorf("clearing Steam's icon left %v, want the pattern alone", got)
	}
}

func TestTheTrayItemsThatAnsweredStandBesideTheCountOfThoseThatDidNot(t *testing.T) {
	silent := func(names ...string) error {
		errs := make([]error, len(names))
		for i, name := range names {
			errs[i] = fmt.Errorf("read the tray item %s: context deadline exceeded", name)
		}
		return errors.Join(errs...)
	}
	for _, c := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{silent(":1.7"), "1 tray item did not answer"},
		{silent(":1.7", ":1.9"), "2 tray items did not answer"},
	} {
		_, list := trayItemsWith(t, "", trayListing{items: discordAndSteam.items, err: c.err})
		labels := treetest.Labels(list.widget())
		if !slices.Contains(labels, "Discord") || !slices.Contains(labels, "Steam") || len(treetest.All[*widget.Switch](list.widget())) != 2 {
			t.Errorf("with %v the rows read %q, want both items that answered and their switches", c.err, labels)
		}
		st := list.state
		if c.err == nil {
			if st.root.Visible() {
				t.Errorf("a tray whose items all answered says %q", st.root.Title())
			}
			continue
		}
		title := i18n.Unisolated(st.root.Title())
		if !st.root.Visible() || st.kind != stateError || title != c.want || !strings.Contains(st.detail.Text(), ":1.7") || st.detail.Visible() {
			t.Errorf("the state is %v %q over %q (open %v), want %q over the items by name", st.kind, title, st.detail.Text(), st.detail.Visible(), c.want)
		}
	}
}

func TestATrayThatCannotBeReadSaysWhy(t *testing.T) {
	_, c := trayItemsWith(t, "", trayListing{err: errors.New("read the items registered with org.kde.StatusNotifierWatcher: no owner")})
	tr := locale.T()
	if st := c.state; st.kind != stateUnavailable || st.root.Title() != tr.Get("settings-tray-items-unreadable") || !strings.Contains(st.detail.Text(), "no owner") || st.detail.Visible() {
		t.Errorf("an unreadable tray shows %v %q over %q (open %v)", st.kind, st.root.Title(), st.detail.Text(), st.detail.Visible())
	}
	if slices.Contains(treetest.Labels(c.widget()), tr.Get("settings-tray-items-none")) {
		t.Error("an unreadable tray says it holds nothing")
	}
}
