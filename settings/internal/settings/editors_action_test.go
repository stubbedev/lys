package settings

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/linetest"
	"github.com/stubbedev/lys/desktop/boundcommand"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/formercommand"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func everyActionChoice() []actionChoice {
	var out []actionChoice
	for _, m := range config.BuiltinModules {
		out = append(out, actionChoices(m)...)
	}
	return out
}

func TestEveryActionPresetIsAMessage(t *testing.T) {
	tr := locale.T()
	for _, ch := range everyActionChoice() {
		if !tr.Has(ch.key) {
			t.Errorf("the preset %q has no message %q", ch.command, ch.key)
		}
	}
}

func TestKeybindModeOffersToLeaveTheMode(t *testing.T) {
	commands := map[string]bool{}
	for _, ch := range actionChoices(config.ModuleKeybindMode) {
		commands[ch.command] = true
	}
	for _, want := range []string{boundcommand.LeaveSubmap, "hyprctl dispatch submap reset"} {
		if !commands[want] {
			t.Errorf("keybind-mode does not offer %q", want)
		}
	}
	if slices.ContainsFunc(actionChoices(config.ModuleKeyboardInput), func(ch actionChoice) bool { return strings.Contains(ch.command, "submap") }) {
		t.Error("another module offers to leave a mode")
	}
}

func TestTheAudioAndMicrophoneOfferTheirOwnDevicesActions(t *testing.T) {
	for module, own := range map[config.BarModule][]string{
		config.ModuleAudio:      {boundcommand.SpeakerMute, boundcommand.SpeakerVolumeUp, boundcommand.SpeakerVolumeDown, "dropdown:audio"},
		config.ModuleMicrophone: {boundcommand.MicMute, boundcommand.MicVolumeUp, boundcommand.MicVolumeDown, "dropdown:audio"},
	} {
		var offered []string
		for _, ch := range actionChoices(module) {
			offered = append(offered, ch.command)
		}
		if !slices.Equal(offered, own) {
			t.Errorf("%s offers %q, want %q", module, offered, own)
		}
	}
}

func TestTheActionMenuReadsItsPresetsInTheLanguage(t *testing.T) {
	k := testKit(t, "")
	c := newActionEditor(k, slotAt[string](k.store, "modules.media.left-click"), actionChoices(config.ModuleMedia))
	items := c.pick.pick.Items()
	tr := locale.T()
	want := []string{tr.Get("settings-action-media-play-pause"), tr.Get("settings-action-none"), tr.Get("settings-action-custom")}
	for _, w := range want {
		if !slices.Contains(items, w) {
			t.Errorf("the menu %q lacks %q", items, w)
		}
	}
	for _, it := range items {
		if strings.HasPrefix(it, "settings-") {
			t.Errorf("the menu shows the message id %q", it)
		}
	}
}

func TestACustomClickCommandCanBeRunOnce(t *testing.T) {
	k := testKit(t, "")
	c := newActionEditor(k, slotAt[string](k.store, "modules.media.left-click"), actionChoices(config.ModuleMedia))
	pickChoice(c.pick.pick, c.customIndex())
	if !c.entry.Visible() {
		t.Fatal("the custom command is not shown")
	}
	tr := locale.T()
	for command, want := range map[string]string{
		"echo clicked": tr.Get("settings-custom-run-output", i18n.Str("output", "clicked")),
		"true":         tr.Get("settings-command-run-empty"),
	} {
		c.entry.SetText(command)
		if v := k.store.value("modules.media.left-click"); v != command {
			t.Fatalf("typing %q stored %v", command, v)
		}
		c.run.run()
		if got := c.run.output.Text(); got != want || !c.run.output.Visible() || c.run.problem.root.Visible() {
			t.Errorf("%q shows %q, shown %v, problem %q", command, got, c.run.output.Visible(), c.run.problem.Text())
		}
	}
	c.entry.SetText("exit 4")
	c.run.run()
	if c.run.output.Visible() || !failedWith(c.run.problem, tr.Get("settings-custom-run-failed"), `run "exit 4": exit status 4`) {
		t.Errorf("a failed command shows output %v, says %q over %q", c.run.output.Visible(), c.run.problem.Text(), c.run.problem.detail.Text())
	}
}

func powerCommand(t *testing.T, k *kit, path string) *actionEditor {
	t.Helper()
	c, ok := partAt[*actionEditor](fieldControl(k, k.store, pageRow(t, "power", path)).widget())
	if !ok {
		t.Fatalf("%s is not a command menu", path)
	}
	return c
}

var powerCommandBuiltins = map[string]config.PowerBuiltin{
	"lock":     config.PowerBuiltinLock,
	"logout":   config.PowerBuiltinLogout,
	"suspend":  config.PowerBuiltinSuspend,
	"reboot":   config.PowerBuiltinReboot,
	"shutdown": config.PowerBuiltinPowerOff,
}

func TestAPowerButtonsCommandOffersItsBuiltinByName(t *testing.T) {
	tr := locale.T()
	for _, a := range powerMenuActions {
		b := powerCommandBuiltins[a]
		path := "modules.power." + a + "-command"
		c := powerCommand(t, testKit(t, ""), path)
		want := []string{tr.Get("settings-command-builtin-" + b.String()), tr.Get("settings-action-custom")}
		if items := c.pick.pick.Items(); !slices.Equal(items, want) {
			t.Errorf("%s offers %q, want %q", path, items, want)
		}
		if c.pick.pick.Selected() != 0 || c.entry.Visible() {
			t.Errorf("%s's default %s shows as %d, custom %v", path, b, c.pick.pick.Selected(), c.entry.Visible())
		}
		for _, item := range c.pick.pick.Items() {
			if strings.HasPrefix(item, ":") || strings.Contains(item, "loginctl") || strings.Contains(item, "systemctl") {
				t.Errorf("%s offers %q, not a name", path, item)
			}
		}
	}
}

func TestChoosingAPowerBuiltinStoresItsToken(t *testing.T) {
	for _, a := range powerMenuActions {
		b := powerCommandBuiltins[a]
		path := "modules.power." + a + "-command"
		k := testKit(t, "modules:\n  power:\n    "+a+"-command: my-"+a+"\n")
		c := powerCommand(t, k, path)
		c.pick.pick.OnSelect(0)
		want := config.BuiltinPowerCommand(b).String()
		if v := k.store.value(path); v != want {
			t.Errorf("%s stored %v, want %q", path, v, want)
		}
		if got, err := config.ParsePowerCommand(want); err != nil || got != config.BuiltinPowerCommand(b) {
			t.Errorf("%s's token %q reads back as %v, %v", path, want, got, err)
		}
	}
}

func TestAUserPowerCommandRoundTrips(t *testing.T) {
	const path = "modules.power.logout-command"
	k := testKit(t, "modules:\n  power:\n    logout-command: my-logout --now\n")
	c := powerCommand(t, k, path)
	if c.pick.pick.Selected() != c.customIndex() || c.entry.Text() != "my-logout --now" {
		t.Fatalf("a user's command shows as %d with %q", c.pick.pick.Selected(), c.entry.Text())
	}
	c.pick.pick.OnSelect(0)
	if v := k.store.value(path); v != ":logout" {
		t.Fatalf("the built-in stored %v", v)
	}
	c.pick.pick.OnSelect(c.customIndex())
	c.entry.SetText("my-logout --again")
	if v := k.store.value(path); v != "my-logout --again" || !c.entry.Visible() {
		t.Fatalf("custom stored %v, shown %v", v, c.entry.Visible())
	}
}

func TestAPowerButtonsCommandOffersNoNoneAndNoTryingIt(t *testing.T) {
	k := testKit(t, "modules:\n  power:\n    shutdown-command: my-poweroff\n")
	c := powerCommand(t, k, "modules.power.shutdown-command")
	if slices.Contains(c.pick.pick.Items(), locale.T().Get("settings-action-none")) {
		t.Fatalf("a session command offers None: %q", c.pick.pick.Items())
	}
	if c.run != nil {
		t.Fatal("a session command offers to run it")
	}
	if c.pick.pick.Selected() != c.customIndex() || c.entry.Text() != "my-poweroff" {
		t.Fatalf("a custom command shows as %d with %q", c.pick.pick.Selected(), c.entry.Text())
	}
	if slices.Contains(c.pick.pick.Items(), locale.T().Get("settings-command-builtin-reboot")) {
		t.Fatalf("shut down offers a reboot: %q", c.pick.pick.Items())
	}
}

func monitorHost(t *testing.T) host {
	t.Helper()
	data := t.TempDir()
	h := fakeHost(t, map[string]string{xdg.DataHomeEnv: data, xdg.DataDirsEnv: t.TempDir()})
	put(t, filepath.Join(data, "applications/missioncenter.desktop"), "[Desktop Entry]\nName=Mission Center\nExec=missioncenter\nCategories=GTK;System;Monitor;\n")
	put(t, filepath.Join(data, "applications/htop.desktop"), "[Desktop Entry]\nName=Htop\nExec=htop\nTerminal=true\nCategories=System;Monitor;ConsoleOnly;\n")
	put(t, filepath.Join(data, "applications/nemo.desktop"), "[Desktop Entry]\nName=Nemo\nExec=nemo %U\nCategories=System;FileManager;\n")
	put(t, filepath.Join(data, "applications/gnome-system-monitor.desktop"), "[Desktop Entry]\nName=System Monitor\nExec=gnome-system-monitor\nCategories=GNOME;GTK;System;Monitor;\n")
	return h
}

func TestTheSystemMonitorsAreTheWindowedMonitorApps(t *testing.T) {
	got := monitorHost(t).systemMonitors()
	if !slices.Equal(values(got), []string{"missioncenter", "gnome-system-monitor"}) {
		t.Fatalf("system monitors %+v, want Mission Center and System Monitor without htop or Nemo", got)
	}
	if got := fakeHost(t, map[string]string{xdg.DataHomeEnv: t.TempDir(), xdg.DataDirsEnv: t.TempDir()}).systemMonitors(); len(got) != 0 {
		t.Errorf("with no apps installed the system monitors are %+v", got)
	}
}

func TestTheMemoryModuleOffersToOpenEachSystemMonitor(t *testing.T) {
	h := monitorHost(t)
	presets := hostActionChoices(h, config.ModuleRAM)
	labels := make([]string, len(presets))
	for i, p := range presets {
		labels[i] = p.label()
	}
	want := locale.T().Get("settings-action-open-monitor", i18n.Str("app", "Mission Center"))
	if len(presets) != 2 || !slices.Contains(labels, want) {
		t.Fatalf("the memory module's host presets are %q, want one per monitor with %q", labels, want)
	}
	if got := hostActionChoices(h, config.ModuleCPU); got != nil {
		t.Errorf("the CPU module got host presets %+v", got)
	}
	k := testKit(t, "")
	k.host = h
	m, ok := partAt[*mouseActions](fieldControl(k, k.store, pageRow(t, "ram", ramPath+".left-click")).widget())
	if !ok {
		t.Fatal("the RAM page has no mouse actions")
	}
	if !slices.ContainsFunc(m.choices, func(c actionChoice) bool { return c.command == "missioncenter" && c.label() == want }) {
		t.Errorf("the RAM page's click presets %+v miss %q", m.choices, want)
	}
}

// Every click a bar item does by default is one of its choices, read by
// name: a default never reads as a custom command.
func TestEveryDefaultClickIsANamedChoice(t *testing.T) {
	modules := config.DefaultsModules()
	for _, m := range config.BuiltinModules {
		clicks, ok := modules.ModuleClicks(m)
		if !ok {
			continue
		}
		var commands []string
		for _, c := range actionChoices(m) {
			commands = append(commands, c.command)
		}
		for _, a := range []config.ClickAction{clicks.LeftClick, clicks.RightClick, clicks.MiddleClick, clicks.ScrollUp, clicks.ScrollDown} {
			if s := a.String(); s != "" && !slices.Contains(commands, s) {
				t.Errorf("%s clicks %q by default, which is none of its choices %q", m, s, commands)
			}
		}
	}
}

// Each power command's menu took its own presets' width, so Log Out's,
// whose presets read longest, started 63px left of the others. The menus
// of one card share its control column.
func TestTheSessionCommandsShareTheControlColumn(t *testing.T) {
	k := testKit(t, "")
	group := widget.NewItemGroup()
	var menus []*actionEditor
	for _, a := range powerMenuActions {
		path := "modules.power." + a + "-command"
		c := mustPartAt[*actionEditor](fieldControl(k, k.store, field(path, sessionCommandRow(path))).widget())
		menus = append(menus, c)
		group.Append(k.row(a, "").withControl(c.widget()))
	}
	box := widget.NewBox(widget.Column, 0, 0)
	box.Append(group, false)
	styledLayOut(k, box, 1000)
	first := menus[0].root.Bounds()
	for i, m := range menus {
		if b := m.root.Bounds(); b.X != first.X || b.W != first.W {
			t.Errorf("%s's menu spans %d..%d, %s's %d..%d", powerMenuActions[i], b.X, b.X+b.W, powerMenuActions[0], first.X, first.X+first.W)
		}
	}
}

func TestLysctlTakesEveryActionOffered(t *testing.T) {
	var lines []string
	for _, module := range config.BuiltinModules {
		for _, choice := range actionChoices(module) {
			lines = append(lines, choice.command)
			if former, ok := formercommand.Find(choice.command); ok {
				t.Errorf("%s offers %q: %s", module, choice.command, former)
			}
		}
	}
	linetest.Require(t, lines)
}
