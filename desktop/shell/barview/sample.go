package barview

import (
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// Sampler draws the bar under Config in Font as compositor On reads it,
// every module holding sample state instead of what a service would
// report, or the state one of States is for.
type Sampler struct {
	Config *config.Config
	Font   render.Font
	On     compositor.Kind
	States []State
}

// Preview is the bar connector's layout gives, every module a sample;
// false when the config shows no bar there.
func (s Sampler) Preview(connector string) (*widget.Bar, bool) {
	layout, ok := LayoutFor(s.Config, connector)
	if !ok {
		return nil, false
	}
	return s.Bar(layout), true
}

// Bar is a bar of layout's items, every module a sample.
func (s Sampler) Bar(layout config.BarLayout) *widget.Bar {
	return NewBar(s.Config, layout, "", func(row *widget.Box, item config.BarItem) {
		row.Append(s.item(item), false)
	})
}

// State is a real state of one module for its sample to show in place of
// its sample placeholders, and what a press on its button does.
type State struct {
	module  config.BarModule
	vars    map[string]any
	pressed func()
}

// KeybindModeState is keybind-mode in submap, the default one for "".
func KeybindModeState(submap string) State {
	return State{module: config.ModuleKeybindMode, vars: KeybindModeVars(submap)}
}

// KeyboardInputState is keyboard-input on the layout the compositor
// names, under the short names aliases gives layouts.
func KeyboardInputState(layout string, aliases map[string]string) State {
	return State{module: config.ModuleKeyboardInput, vars: KeyboardLayoutVars(layout, aliases)}
}

// OnPress is s with pressed run on a press of the module's button.
func (s State) OnPress(pressed func()) State {
	s.pressed = pressed
	return s
}

// KeybindModeVars are keybind-mode's format variables in submap: the
// default submap, "", is the "default" vocabulary word.
func KeybindModeVars(submap string) map[string]any {
	mode := submap
	if mode == "" {
		mode = shelllocale.T("bar-keybind-mode-default")
	}
	return map[string]any{"mode": mode}
}

// FocusVars are focus's format variables: the session's profile, as it
// is titled, and the minutes it has left.
func FocusVars(profile string, minutes int64) map[string]any {
	return map[string]any{"profile": profile, "minutes": minutes}
}

// AgentsVars are agents's format variables: the sessions that wait for the user, and
// those that work.
func AgentsVars(waiting, working int) map[string]any {
	return map[string]any{"waiting": waiting, "working": working}
}

// TodosVars are todos's format variables: the todos that are to be done by the end
// of today, and how many of them are late.
func TodosVars(count, late int) map[string]any { return map[string]any{"count": count, "late": late} }

// KeyboardLayoutVars are keyboard-input's format variables on layout:
// the layout and its alias, the layout itself while aliases gives it
// none.
func KeyboardLayoutVars(layout string, aliases map[string]string) map[string]any {
	alias, ok := aliases[layout]
	if !ok {
		alias = layout
	}
	return map[string]any{"layout": layout, "alias": alias}
}

func stateOf(m config.BarModule, states []State) (State, bool) {
	for _, s := range states {
		if s.module == m {
			return s, true
		}
	}
	return State{}, false
}

// item is item's module as the bar draws it, holding sample state:
// the separator's rule, the workspace strip of workspaces, or the
// module's button in its module box with the icon the module starts
// with and a sample label, under the module's button config. A module
// with no icon of its own shows its title. A module one of States is
// for shows that state instead.
func (s Sampler) item(item config.BarItem) widget.Widget {
	cfg := s.Config
	switch item.Module {
	case config.ModuleSeparator:
		rule := NewSeparator(cfg)
		OwnChrome(rule, item, cfg)
		return rule
	case config.ModuleWorkspaces:
		strip := s.workspaces()
		OwnChrome(strip.Segments(), item, cfg)
		return strip.Segments()
	}
	icon, hasIcon := cfg.SampleIcon(item.Module)
	label, failure := sampleLabel(cfg, item.Module, hasIcon)
	state, live := stateOf(item.Module, s.States)
	if live {
		label = jinja.RenderOr(moduleFormats[item.Module](cfg), state.vars)
	}
	b := NewButton(cfg, s.Font, Icon(icon), label)
	b.Configure(ModuleTitle(item.Module, cfg), ModuleButton(item.Module, cfg))
	if failure != "" {
		b.SetFailure(failure)
	}
	if state.pressed != nil {
		b.OnClick = state.pressed
	}
	wrap := ModuleBox(item)
	wrap.Append(b, false)
	return wrap
}

// workspaces is the workspace strip holding sample workspaces: the
// active one named and holding two windows, one more holding a window,
// and an empty last one; mango shows them as its tags, and Hyprland
// numbers them as the workspaces bound to a second monitor.
func (s Sampler) workspaces() *WorkspaceStrip {
	cfg := s.Config
	c := cfg.Workspaces.View(s.On)
	strip := NewWorkspaceStrip(cfg, c, StripCompositor{}, WorkspaceFace(s.Font), WorkspaceHandlers{})
	switch s.On {
	case compositor.Mango:
		strip.Set(WorkspaceButtons(WorkspaceBar{Flavor: FlavorTags, Config: c, Orientation: strip.Orientation()}, sampleWorkspaces, sampleWindows(c, 0)))
	case compositor.Hyprland:
		strip.Set(sampleHyprland(cfg.Workspaces, c, strip.Orientation()))
	default:
		strip.Set(WorkspaceButtons(WorkspaceBar{Flavor: FlavorWorkspaces, Config: c, Orientation: strip.Orientation()}, sampleWorkspaces, sampleWindows(c, 0)))
	}
	return strip
}

var sampleWorkspaces = []Workspace{
	{ID: 1, Num: 1, Name: "web", HasName: true, HasOutput: true, Active: true, Focused: true, HasWindows: true},
	{ID: 2, Num: 2, HasOutput: true, HasWindows: true},
	{ID: 3, Num: 3, HasOutput: true},
}

func sampleWindows(c config.CompositorWorkspacesConfig, shift uint64) []WorkspaceWindow {
	return []WorkspaceWindow{
		{ID: 1, Workspace: 1 + shift, HasWorkspace: true, Icon: c.AppIconsFallback},
		{ID: 2, Workspace: 1 + shift, HasWorkspace: true, Icon: c.AppIconsFallback},
		{ID: 3, Workspace: 2 + shift, HasWorkspace: true, Icon: c.AppIconsFallback},
	}
}

const (
	sampleHyprMonitor = "DP-2"
	sampleHyprShift   = 3
)

func sampleHyprland(workspaces config.WorkspacesConfig, c config.CompositorWorkspacesConfig, orientation widget.Orientation) []WorkspaceButton {
	shifted := make([]Workspace, len(sampleWorkspaces))
	rules := make(map[int]string, len(sampleWorkspaces))
	for i, ws := range sampleWorkspaces {
		ws.ID += sampleHyprShift
		ws.Num += sampleHyprShift
		ws.Output = sampleHyprMonitor
		shifted[i] = ws
		rules[ws.Num] = sampleHyprMonitor
	}
	buttons := WorkspaceButtons(WorkspaceBar{Flavor: FlavorHyprland, Config: c, Monitor: sampleHyprMonitor, Orientation: orientation}, shifted, sampleWindows(c, sampleHyprShift))
	numbering := NewHyprNumbering(workspaces, sampleHyprMonitor, rules)
	for i, b := range buttons {
		buttons[i].Label, buttons[i].HasLabel = numbering.Label(b.WS.Num, b.WS.Name), true
	}
	return buttons
}

// SampleTime is the moment every sample the bar's previews show reads,
// in UTC so a preview reads alike in every time zone.
var SampleTime = time.Date(2026, time.March, 14, 9, 41, 0, 0, time.UTC)

const sampleBackgroundApps = "2"

var moduleFormats = map[config.BarModule]func(*config.Config) string{
	config.ModuleAgents:        func(c *config.Config) string { return c.AgentsModule.Format },
	config.ModuleAudio:         func(c *config.Config) string { return c.Audio.Format },
	config.ModuleBattery:       func(c *config.Config) string { return c.Battery.Format },
	config.ModuleBitwarden:     func(c *config.Config) string { return c.Bitwarden.Format },
	config.ModuleBrightness:    func(c *config.Config) string { return c.Brightness.Format },
	config.ModuleCPU:           func(c *config.Config) string { return c.CPU.Format },
	config.ModuleFocus:         func(c *config.Config) string { return c.Focus.Format },
	config.ModuleIdleInhibit:   func(c *config.Config) string { return c.IdleInhibit.Format },
	config.ModuleKeybindMode:   func(c *config.Config) string { return c.KeybindMode.Format },
	config.ModuleKeyboardInput: func(c *config.Config) string { return c.KeyboardInput.Format },
	config.ModuleMail:          func(c *config.Config) string { return c.Mail.Format },
	config.ModuleMedia:         func(c *config.Config) string { return c.Media.Format },
	config.ModuleMicrophone:    func(c *config.Config) string { return c.Microphone.Format },
	config.ModuleNetstat:       func(c *config.Config) string { return c.Netstat.Format },
	config.ModuleNightlight:    func(c *config.Config) string { return c.Nightlight.Format },
	config.ModulePowerProfiles: func(c *config.Config) string { return c.PowerProfiles.Format },
	config.ModuleRAM:           func(c *config.Config) string { return c.RAM.Format },
	config.ModuleRecorder:      func(c *config.Config) string { return c.Recorder.Format },
	config.ModuleStorage:       func(c *config.Config) string { return c.Storage.Format },
	config.ModuleTodos:         func(c *config.Config) string { return c.Todos.Format },
	config.ModuleTreeman:       func(c *config.Config) string { return c.Treeman.Format },
	config.ModuleWeather:       func(c *config.Config) string { return c.Weather.Format },
	config.ModuleWindowTitle:   func(c *config.Config) string { return c.WindowTitle.Format },
}

func formatPath(m config.BarModule) string { return m.Path() + ".format" }

func sampleFormatLabel(m config.BarModule, format string) string {
	vars := config.PlaceholderSamples(formatPath(m))
	if m == config.ModuleMail {
		return jinja.ReplaceVars(format, vars)
	}
	return jinja.RenderOr(format, vars)
}

// sampleLabel is the label m shows on its sample state, or why the
// module would fail to show one.
func sampleLabel(cfg *config.Config, m config.BarModule, hasIcon bool) (label, failure string) {
	switch m {
	case config.ModuleClock:
		if cfg.Clock.Format.Layout() == nil {
			return "", ""
		}
		return ClockLabel(cfg.Clock, SampleTime, shelllocale.ClockNames(), func() string { return "" }), ""
	case config.ModuleWorldClock:
		text, err := NewWorldClock(cfg.WorldClock.Format, shelllocale.ClockNames(), time.LoadLocation).Render(SampleTime)
		if err != nil {
			return "", WorldClockFailure(err)
		}
		return text, ""
	case config.ModuleScreenshot:
		return cfg.Screenshot.Label, ""
	case config.ModuleBackgroundApps:
		return sampleBackgroundApps, ""
	}
	if format, ok := moduleFormats[m]; ok {
		return sampleFormatLabel(m, format(cfg)), ""
	}
	if def, ok := CustomDefinition(m, cfg); ok {
		return jinja.RenderOr(def.Format, config.ItemPlaceholderSamples[config.CustomModuleDefinition]("format")), ""
	}
	if hasIcon {
		return "", ""
	}
	return ModuleTitle(m, cfg), ""
}
