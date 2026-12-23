package config

import "slices"

// NapLevel is part of the battery module's configuration.
//
// How hard an app naps while the user cannot see it.
type NapLevel string

// NapLevel values.
const (
	// Lower CPU and I/O weight and coalesced timers while it is unseen and silent.
	NapLevelDefault NapLevel = "default"
	// Never naps.
	NapLevelNever NapLevel = "never"
	// Naps by default, and runs on the efficiency cores alone while it does.
	NapLevelEfficiencyCores NapLevel = "efficiency-cores"
	// Naps by default, and is frozen while it does on battery power.
	NapLevelFrozen NapLevel = "frozen"
)

var napLevels = []NapLevel{NapLevelDefault, NapLevelNever, NapLevelEfficiencyCores, NapLevelFrozen}

func (NapLevel) variants() []string {
	return names(napLevels...)
}

// NapLevels are the nap levels in schema order.
func NapLevels() []NapLevel { return slices.Clone(napLevels) }

// BatteryConfig configures the battery module.
//
// Battery level, charging state, and a dropdown with the batteries of
// peripherals UPower reports (wireless mice, keyboards, controllers, pens)
// and power-profile controls. Low and critical battery levels send critical
// notifications whether or not the module is placed.
//
// The battery is UPower's sample of the kernel's `/sys/class/power_supply`.
// Its warning levels are UPower's too, and `upower.conf` sets them
// (`PercentageLow`, `PercentageCritical` and `PercentageAction`, 10, 5 and 2
// by default); no key here changes when a battery warns. The dropdown's gauge
// and percentage are painted by those levels as well: yellow at
// `PercentageLow`, red at `PercentageCritical` or `PercentageAction`, with no
// percentage of their own.
type BatteryConfig struct {
	// Icons for battery levels from empty to full.
	//
	// The percentage is divided evenly among icons. With 5 icons:
	// 0-20% uses icons\[0\], 21-40% uses icons\[1\], etc.
	//
	// Every battery icon is also put in the state of the charge (`empty`,
	// `low`, `medium`, `full`), `charging` or `alert`; the default is one
	// animated icon that declares them, and an icon without states
	// ignores them.
	LevelIcons []string `cfg:"level-icons"`
	// Icon shown when battery is charging.
	ChargingIcon string `cfg:"charging-icon"`
	// Icon shown when battery is not present or in an error state.
	AlertIcon string `cfg:"alert-icon"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Display module icon.
	IconShow bool `cfg:"icon-show"`
	// Show the module's state in a tooltip on hover.
	Tooltip bool `cfg:"tooltip"`
	// Icon foreground color. Auto selects based on variant for contrast.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// When the label beside the icon shows the charge percentage; `hover` grows
	// it out while the pointer is on the module.
	Label LabelMode `cfg:"label"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ percent }}%"` - "45%"
	Format string `cfg:"format"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// Action on left click.
	LeftClick ClickAction `cfg:"left-click"`
	// Action on right click.
	RightClick ClickAction `cfg:"right-click"`
	// Action on middle click.
	MiddleClick ClickAction `cfg:"middle-click"`
	// Action on scroll up.
	ScrollUp ClickAction `cfg:"scroll-up"`
	// Action on scroll down.
	ScrollDown ClickAction `cfg:"scroll-down"`
	// Send a critical notification when the battery, or a peripheral UPower
	// reports such as a wireless mouse, enters the low or critical warning
	// level.
	//
	// The levels are UPower's, which `upower.conf` sets: `PercentageLow`,
	// `PercentageCritical` and `PercentageAction`, 10, 5 and 2 by default, on
	// battery. Each level notifies once; plugging in and unplugging again
	// re-arms them.
	//
	// The Low Power offer is not one of those levels: it comes at 20% on battery,
	// as iOS offers it, before `PercentageLow` warns, so there is still charge to
	// save by accepting it. It has a button that turns power-saver on, once until
	// the next unplug, and never while power-saver is already on.
	NotifyLow bool `cfg:"notify-low"`
	// Notify once when the charging battery reaches this percentage. Set to
	// 0 to disable.
	NotifyChargedAt Percentage `cfg:"notify-charged-at"`
	// How hard each app naps while the user cannot see it, by app ID.
	//
	// An app not listed naps at `default`. Freezing and the efficiency
	// cores are never the default: a frozen app's downloads and sockets
	// stop, and a hidden build is real work.
	//
	// Example: `{"org.mozilla.firefox": "never", "com.slack.Slack": "frozen"}`
	AppNap map[string]NapLevel `cfg:"app-nap"`
}

// DefaultsBattery returns the schema defaults.
func DefaultsBattery() BatteryConfig {
	return BatteryConfig{
		LevelIcons:     []string{BatteryAnimatedIcon},
		ChargingIcon:   BatteryAnimatedIcon,
		AlertIcon:      BatteryAnimatedIcon,
		BorderShow:     false,
		BorderColor:    mustColor("yellow"),
		IconShow:       true,
		Tooltip:        true,
		IconColor:      mustColor("auto"),
		IconBgColor:    mustColor("yellow"),
		Label:          LabelHover,
		LabelColor:     mustColor("fg-default"),
		Format:         "{{ percent }}%",
		LabelMaxLength: 0,
		ButtonBgColor:  mustColor("bg-surface-elevated"),
		LeftClick:      ParseClickAction("dropdown:battery"),
		RightClick:     ClickAction{},
		MiddleClick:    ClickAction{},
		ScrollUp:       ClickAction{},
		ScrollDown:     ClickAction{},
		NotifyLow:      true,
		AppNap:         map[string]NapLevel{},
	}
}

// Clicks returns the five input bindings.
func (c BatteryConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}
