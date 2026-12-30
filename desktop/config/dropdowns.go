package config

import "math"

// DropdownsConfig is the [dropdowns] section.
//
// Per-dropdown foldout panel sizing.
//
// Each field overrides the size of one bar widget dropdown. Unset fields keep
// the built-in default (scaled by the global scale). Dragging an open
// dropdown's edge away from the bar, or either corner of it, resizes the
// dropdown and saves its width and height here in pixels, as a runtime
// override.
type DropdownsConfig struct {
	// Agents dropdown panel size.
	Agents DropdownSize `cfg:"agents"`
	// Audio dropdown panel size.
	Audio DropdownSize `cfg:"audio"`
	// Battery dropdown panel size.
	Battery DropdownSize `cfg:"battery"`
	// Bitwarden dropdown panel size.
	Bitwarden DropdownSize `cfg:"bitwarden"`
	// Bluetooth dropdown panel size.
	Bluetooth DropdownSize `cfg:"bluetooth"`
	// Brightness dropdown panel size.
	Brightness DropdownSize `cfg:"brightness"`
	// Calendar dropdown panel size.
	Calendar DropdownSize `cfg:"calendar"`
	// Control center dropdown panel size.
	ControlCenter DropdownSize `cfg:"control-center"`
	// Dashboard dropdown panel size.
	Dashboard DropdownSize `cfg:"dashboard"`
	// Mail dropdown panel size.
	Mail DropdownSize `cfg:"mail"`
	// Media dropdown panel size.
	Media DropdownSize `cfg:"media"`
	// Network dropdown panel size.
	Network DropdownSize `cfg:"network"`
	// Notification dropdown panel size.
	Notification DropdownSize `cfg:"notification"`
	// Todos dropdown panel size.
	Todos DropdownSize `cfg:"todos"`
	// Treeman dropdown panel size.
	Treeman DropdownSize `cfg:"treeman"`
	// Weather dropdown panel size.
	Weather DropdownSize `cfg:"weather"`
}

// Dropdown names a panel of the bar, which a `dropdown:<name>` click action
// opens. A name no panel has is kept as it is written: it opens nothing.
type Dropdown string

// The dropdowns of the bar.
const (
	DropdownAgents         Dropdown = "agents"
	DropdownAudio          Dropdown = "audio"
	DropdownBackgroundApps Dropdown = "background-apps"
	DropdownBattery        Dropdown = "battery"
	DropdownBitwarden      Dropdown = "bitwarden"
	DropdownBluetooth      Dropdown = "bluetooth"
	DropdownBrightness     Dropdown = "brightness"
	DropdownCalendar       Dropdown = "calendar"
	DropdownControlCenter  Dropdown = "control-center"
	DropdownDashboard      Dropdown = "dashboard"
	DropdownMail           Dropdown = "mail"
	DropdownMedia          Dropdown = "media"
	DropdownNetwork        Dropdown = "network"
	DropdownNotification   Dropdown = "notification"
	DropdownRecorder       Dropdown = "recorder"
	DropdownTodos          Dropdown = "todos"
	DropdownTreeman        Dropdown = "treeman"
	DropdownWeather        Dropdown = "weather"
)

// SizedDropdowns are the dropdowns with a size in the config, in the order
// of their keys.
func SizedDropdowns() []Dropdown {
	fields := fieldsOf(typeOf[DropdownsConfig]())
	out := make([]Dropdown, len(fields))
	for i, f := range fields {
		out[i] = Dropdown(f.key)
	}
	return out
}

// SizePath is the config path of the dropdown's size.
func (d Dropdown) SizePath() string { return "dropdowns." + string(d) }

// Size is the size override of the dropdown name; ok is false for one
// without a sizing key.
func (d DropdownsConfig) Size(name Dropdown) (DropdownSize, bool) {
	switch name {
	case DropdownAgents:
		return d.Agents, true
	case DropdownAudio:
		return d.Audio, true
	case DropdownBattery:
		return d.Battery, true
	case DropdownBitwarden:
		return d.Bitwarden, true
	case DropdownBluetooth:
		return d.Bluetooth, true
	case DropdownBrightness:
		return d.Brightness, true
	case DropdownCalendar:
		return d.Calendar, true
	case DropdownControlCenter:
		return d.ControlCenter, true
	case DropdownDashboard:
		return d.Dashboard, true
	case DropdownMail:
		return d.Mail, true
	case DropdownMedia:
		return d.Media, true
	case DropdownNetwork:
		return d.Network, true
	case DropdownNotification:
		return d.Notification, true
	case DropdownTodos:
		return d.Todos, true
	case DropdownTreeman:
		return d.Treeman, true
	case DropdownWeather:
		return d.Weather, true
	}
	return DropdownSize{}, false
}

// DropdownSize is one panel's size override.
//
// Size override for a dropdown foldout panel.
//
// Each field is optional: when unset the dropdown keeps its built-in default
// width (scaled by the global scale) and the height of its content. The
// width is a [`Size`]: a scale multiplier of the built-in base (e.g. `1.5`)
// or an absolute pixel length (e.g. `"480px"`). The height is a pixel
// length only.
type DropdownSize struct {
	// Panel width override. Unset uses the built-in default width.
	Width *Size `cfg:"width"`
	// Panel height cap in pixels (e.g. `"400px"`): the height a panel grows
	// to before its lists scroll. Shorter content keeps the panel at its own
	// height. Unset grows the panel to its content, up to the monitor. A
	// multiplier is an error: the height has no built-in base to scale.
	Height *PixelLength `cfg:"height"`
}

func (DropdownSize) configValue() {}

// ResolveDimension applies an optional override to a built-in base
// size in pixels: unset scales the base, a multiplier scales it
// further, pixels replace it.
func ResolveDimension(override *Size, base, scale float64) int {
	if override == nil {
		return int(math.Round(base * scale))
	}
	return int(math.Round(override.ResolvePx(base, scale)))
}

// ResolveContentHeight is the height of a dropdown that sizes to its
// content: the override's pixels, or -1 (natural size) without one.
func ResolveContentHeight(override *PixelLength) int {
	if override == nil {
		return -1
	}
	return int(math.Round(float64(*override)))
}
