package settings

import (
	"slices"

	"github.com/stubbedev/lys/desktop/boundcommand"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// actionChoice is ActionChoice: a preset command and its label's message
// with its arguments.
type actionChoice struct {
	key, command string
	args         []i18n.Arg
}

func (c actionChoice) label() string { return locale.T().Get(c.key, c.args...) }

// commandMenu is what an actionEditor offers beside its presets.
type commandMenu int

const (
	// clickMenu offers None, and a custom command that can be run once.
	clickMenu commandMenu = iota
	// sessionMenu offers neither: a session command always runs
	// something, and trying one would lock or end the session.
	sessionMenu
)

// actionEditor is ActionControl over a command string (a click action,
// which ClickAction and WorkspaceClickAction both encode as one, or a
// session command): the presets, None where the menu has it, and a
// custom command whose entry follows the menu and writes as it is
// typed.
type actionEditor struct {
	onBox
	k       *kit
	slot    slot[string]
	menu    commandMenu
	choices []actionChoice
	pick    *customDropdown
	entry   *widget.Entry
	run     *commandRun
	custom  bool
	// refused is whether the command typed last was not taken.
	refused bool
	syncing bool
}

func newActionEditor(k *kit, s slot[string], choices []actionChoice) *actionEditor {
	return newCommandMenu(k, s, choices, clickMenu)
}

func newCommandMenu(k *kit, s slot[string], choices []actionChoice, menu commandMenu) *actionEditor {
	c := &actionEditor{k: k, slot: s, menu: menu, choices: choices}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	t := locale.T()
	labels := make([]string, 0, len(choices)+1)
	for _, ch := range choices {
		labels = append(labels, ch.label())
	}
	if menu == clickMenu {
		labels = append(labels, t.Get("settings-action-none"))
	}
	c.entry = k.entry()
	c.entry.SetPlaceholder(t.Get("settings-action-placeholder"))
	c.entry.OnChanged = func(text string) {
		if c.custom && !c.syncing {
			c.refused = c.slot.set(text) != nil
			c.entry.SetClass(css.Error, c.refused)
		}
	}
	c.pick = newCustomDropdown(k, labels, t.Get("settings-action-custom"), c.entry)
	c.pick.OnSelect = c.selected
	c.root.Append(c.pick.widget(), false)
	if menu == clickMenu {
		c.run = newCommandRun(k, s, "settings-command-run-empty")
		c.root.Append(c.run.widget(), false)
	}
	command := c.command()
	c.custom = command != "" && c.choiceIndex(command) < 0
	c.refresh()
	return c
}

// fit stretches the menu over the card's control column, so the menus
// of one card start and end at one x whatever each shows.
func (c *actionEditor) fit() widget.ItemControlFit { return widget.ItemControlColumn }

func (c *actionEditor) command() string { return c.slot.shown() }

func (c *actionEditor) noneIndex() int {
	if c.menu != clickMenu {
		return -1
	}
	return len(c.choices)
}

func (c *actionEditor) customIndex() int { return c.pick.customIndex() }

func (c *actionEditor) choiceIndex(command string) int {
	return slices.IndexFunc(c.choices, func(ch actionChoice) bool { return ch.command == command })
}

// selected is ActionMsg::Selected: a preset or None writes it; Custom
// writes what the entry holds.
func (c *actionEditor) selected(i int) {
	c.custom = i == c.customIndex()
	switch {
	case i < len(c.choices):
		c.slot.commit(c, c.choices[i].command)
	case i == c.noneIndex():
		c.slot.commit(c, "")
	default:
		if text := c.entry.Text(); text != "" {
			c.slot.commit(c, text)
		}
	}
	c.showRun()
}

// refresh is ActionMsg::Refresh: a preset or empty command leaves
// custom mode, unless nothing is typed yet or what is was refused.
func (c *actionEditor) refresh() {
	command := c.command()
	untyped := command == "" && (c.entry.Text() == "" || c.refused)
	if (c.choiceIndex(command) >= 0 || command == "") && (!c.custom || !untyped) {
		c.custom = false
	}
	i := c.choiceIndex(command)
	switch {
	case i >= 0:
	case command == "" && !c.custom && c.menu == clickMenu:
		i = c.noneIndex()
	default:
		i = c.customIndex()
	}
	c.custom = i == c.customIndex()
	c.pick.show(i)
	if c.custom && c.entry.Text() != command {
		c.syncing = true
		c.entry.SetText(command)
		c.syncing = false
	}
	c.showRun()
}

// showRun shows the custom command's run while custom is chosen.
func (c *actionEditor) showRun() {
	if c.run != nil {
		c.run.root.SetVisible(c.custom)
	}
}

// workspaceChoices is workspace_choices: the focus actions the
// workspace modules add (WorkspaceClickAction).
func workspaceChoices() []actionChoice {
	return []actionChoice{
		{key: "settings-action-focus-workspace", command: config.WorkspaceClickAction{Kind: config.WorkspaceClickFocusThis}.String()},
		{key: "settings-action-focus-next", command: config.WorkspaceClickAction{Kind: config.WorkspaceClickFocusNext}.String()},
		{key: "settings-action-focus-previous", command: config.WorkspaceClickAction{Kind: config.WorkspaceClickFocusPrevious}.String()},
		{key: "settings-action-focus-last", command: config.WorkspaceClickAction{Kind: config.WorkspaceClickFocusLast}.String()},
	}
}

// actionChoices is choices_for: each module's preset click actions.
func actionChoices(module config.BarModule) []actionChoice {
	shell := func(key, command string) actionChoice { return actionChoice{key: key, command: command} }
	dropdown := func(key string, name config.Dropdown) actionChoice {
		return actionChoice{key: key, command: config.OpenDropdown(name).String()}
	}
	brightness := func(key string, delta int32) actionChoice {
		return actionChoice{key: key, command: config.ClickAction{Kind: config.ClickBrightness, Brightness: delta}.String()}
	}
	switch module {
	case config.ModuleRecorder:
		return []actionChoice{
			shell("settings-action-recording-toggle", config.ShellBuiltinRecorderToggle.String()), shell("settings-action-recording-start", config.ShellBuiltinRecorderStart.String()),
			shell("settings-action-recording-stop", config.ShellBuiltinRecorderStop.String()), shell("settings-action-recording-pause", config.ShellBuiltinRecorderPause.String()),
			shell("settings-action-recording-resume", config.ShellBuiltinRecorderResume.String()), dropdown("settings-action-open-recorder", config.DropdownRecorder),
		}
	case config.ModuleScreenshot:
		out := make([]actionChoice, len(screenshotCaptures))
		for i, c := range screenshotCaptures {
			out[i] = shell(c.key, c.command)
		}
		return out
	case config.ModuleBackgroundApps:
		return []actionChoice{dropdown("settings-action-open-background-apps", config.DropdownBackgroundApps)}
	case config.ModuleBattery:
		return []actionChoice{dropdown("settings-action-open-battery", config.DropdownBattery)}
	case config.ModuleBitwarden:
		return []actionChoice{dropdown("settings-action-open-vault", config.DropdownBitwarden)}
	case config.ModuleBluetooth:
		return []actionChoice{dropdown("settings-action-open-bluetooth", config.DropdownBluetooth)}
	case config.ModuleBrightness:
		return []actionChoice{
			brightness("settings-action-brightness-up", 5),
			brightness("settings-action-brightness-down", -5),
			{key: "settings-action-brightness-blackout", command: config.ClickAction{Kind: config.ClickBrightnessToggle}.String()},
			dropdown("settings-action-open-brightness", config.DropdownBrightness),
		}
	case config.ModuleNetwork:
		return []actionChoice{dropdown("settings-action-open-network", config.DropdownNetwork)}
	case config.ModuleMedia:
		return []actionChoice{
			shell("settings-action-media-play-pause", boundcommand.MediaToggle), shell("settings-action-media-next", boundcommand.MediaNext),
			shell("settings-action-media-previous", boundcommand.MediaPrevious), dropdown("settings-action-open-media", config.DropdownMedia),
		}
	case config.ModuleNotifications:
		return []actionChoice{shell("settings-action-dnd-toggle", config.ShellBuiltinDndToggle.String()), dropdown("settings-action-open-notifications", config.DropdownNotification)}
	case config.ModuleMail:
		return []actionChoice{dropdown("settings-action-open-mail", config.DropdownMail)}
	case config.ModuleAgents:
		return []actionChoice{dropdown("settings-action-open-agents", config.DropdownAgents)}
	case config.ModuleTodos:
		return []actionChoice{dropdown("settings-action-open-todos", config.DropdownTodos)}
	case config.ModuleWeather:
		return []actionChoice{dropdown("settings-action-open-weather", config.DropdownWeather)}
	case config.ModuleTreeman:
		return []actionChoice{dropdown("settings-action-open-treeman", config.DropdownTreeman)}
	case config.ModuleControlCenter:
		return []actionChoice{dropdown("settings-action-open-control-center", config.DropdownControlCenter)}
	case config.ModuleDashboard, config.ModuleCPU, config.ModuleRAM, config.ModuleStorage, config.ModuleNetstat:
		return []actionChoice{dropdown("settings-action-open-dashboard", config.DropdownDashboard)}
	case config.ModuleClock:
		return []actionChoice{dropdown("settings-action-open-calendar", config.DropdownCalendar), dropdown("settings-action-open-weather", config.DropdownWeather)}
	case config.ModuleWorldClock:
		return []actionChoice{dropdown("settings-action-open-calendar", config.DropdownCalendar)}
	case config.ModuleNightlight:
		return []actionChoice{shell("settings-action-nightlight-toggle", ":toggle")}
	case config.ModulePowerProfiles:
		return []actionChoice{shell("settings-action-profile-cycle", ":cycle")}
	case config.ModulePower:
		return []actionChoice{shell("settings-action-open-power-menu", ":menu")}
	case config.ModuleKeybindMode:
		return []actionChoice{
			shell("settings-action-leave-mode-lys-wm", boundcommand.LeaveSubmap),
			shell("settings-action-leave-mode-hyprland", "hyprctl dispatch submap reset"),
		}
	case config.ModuleKeyboardInput:
		return []actionChoice{shell("settings-action-layout-next", config.KeyboardNextLayoutAction)}
	case config.ModuleFocus:
		return []actionChoice{shell("settings-action-focus-end", config.ShellBuiltinFocusEnd.String())}
	case config.ModuleIdleInhibit:
		return []actionChoice{
			shell("settings-action-keep-awake-toggle", config.ShellBuiltinIdleToggle.String()),
			shell("settings-action-keep-awake-toggle-indefinite", config.ShellBuiltinIdleToggleIndefinite.String()),
		}
	case config.ModuleAudio:
		return []actionChoice{
			shell("settings-action-speaker-mute", boundcommand.SpeakerMute), shell("settings-action-speaker-up", boundcommand.SpeakerVolumeUp),
			shell("settings-action-speaker-down", boundcommand.SpeakerVolumeDown), dropdown("settings-action-open-audio", config.DropdownAudio),
		}
	case config.ModuleMicrophone:
		return []actionChoice{
			shell("settings-action-mic-mute", boundcommand.MicMute), shell("settings-action-mic-up", boundcommand.MicVolumeUp),
			shell("settings-action-mic-down", boundcommand.MicVolumeDown), dropdown("settings-action-open-audio", config.DropdownAudio),
		}
	case config.ModuleCava:
		return []actionChoice{dropdown("settings-action-open-audio", config.DropdownAudio)}
	case config.ModuleWorkspaces:
		return workspaceChoices()
	}
	return nil
}

// hostActionChoices are the presets a module's clicks get from what is
// installed, listed as its row opens: an installed system monitor for
// the memory module.
func hostActionChoices(h host, module config.BarModule) []actionChoice {
	if module != config.ModuleRAM {
		return nil
	}
	monitors := h.systemMonitors()
	out := make([]actionChoice, len(monitors))
	for i, m := range monitors {
		out[i] = actionChoice{key: "settings-action-open-monitor", command: m.value, args: []i18n.Arg{i18n.Str("app", m.label)}}
	}
	return out
}
