package config

import "github.com/stubbedev/lys/desktop/resources/symbolic"

// PowerProfilesConfig configures the power-profiles module.
//
// Power profile indicator and switcher (lys-power).
//
// Shows the active profile with a per-profile icon and color, and cycles
// through the profiles on click. Backed by the power profile lys-power
// sets and publishes as `dev.stubbe.lys.Profile1` of
// `dev.stubbe.lys.Power1` on the system bus.
type PowerProfilesConfig struct {
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ profile }}"` - "balanced"
	Format string `cfg:"format"`
	// Icon shown while the power-saver profile is active.
	IconPowerSaver string `cfg:"icon-power-saver"`
	// Icon shown while the balanced profile is active.
	IconBalanced string `cfg:"icon-balanced"`
	// Icon shown while the performance profile is active.
	IconPerformance string `cfg:"icon-performance"`
	// Icon/label color while the power-saver profile is active.
	ColorPowerSaver ColorValue `cfg:"color-power-saver"`
	// Icon/label color while the balanced profile is active.
	ColorBalanced ColorValue `cfg:"color-balanced"`
	// Icon/label color while the performance profile is active.
	ColorPerformance ColorValue `cfg:"color-performance"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Display module icon.
	IconShow bool `cfg:"icon-show"`
	// Show the module's state in a tooltip on hover.
	Tooltip bool `cfg:"tooltip"`
	// Icon foreground color. Auto selects based on variant for contrast.
	//
	// Overridden per active profile by the `color-*` fields.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// Display label.
	LabelShow bool `cfg:"label-show"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// Action on left click. Default cycles to the next power profile.
	LeftClick ClickAction `cfg:"left-click"`
	// Action on right click.
	RightClick ClickAction `cfg:"right-click"`
	// Action on middle click.
	MiddleClick ClickAction `cfg:"middle-click"`
	// Action on scroll up.
	ScrollUp ClickAction `cfg:"scroll-up"`
	// Action on scroll down.
	ScrollDown ClickAction `cfg:"scroll-down"`
	// Switch to power-saver when the battery reaches this warning
	// level, and back to the previous profile once it is on AC again.
	AutoSaverAt AutoSaverLevel `cfg:"auto-saver-at"`
}

// AutoSaverLevel is the battery warning level that switches to power-saver.
type AutoSaverLevel string

// AutoSaverLevel values.
const (
	// At the low warning level, 20%.
	AutoSaverLow AutoSaverLevel = "low"
	// At the critical warning level, 5%.
	AutoSaverCritical AutoSaverLevel = "critical"
	// Never switch automatically.
	AutoSaverNever AutoSaverLevel = "never"
)

func (AutoSaverLevel) variants() []string {
	return names(AutoSaverLow, AutoSaverCritical, AutoSaverNever)
}

// DefaultsPowerProfiles returns the schema defaults.
func DefaultsPowerProfiles() PowerProfilesConfig {
	return PowerProfilesConfig{
		Format:           "{{ profile }}",
		IconPowerSaver:   symbolic.Leaf,
		IconBalanced:     symbolic.Scale,
		IconPerformance:  symbolic.Rocket,
		ColorPowerSaver:  TokenGreen.Color(),
		ColorBalanced:    TokenBlue.Color(),
		ColorPerformance: TokenRed.Color(),
		BorderShow:       false,
		BorderColor:      TokenBlue.Color(),
		IconShow:         true,
		Tooltip:          true,
		IconColor:        ColorValue{Kind: ColorAuto},
		IconBgColor:      TokenBgSurfaceElevated.Color(),
		LabelShow:        false,
		LabelColor:       ColorValue{Kind: ColorAuto},
		LabelMaxLength:   0,
		ButtonBgColor:    TokenBgSurfaceElevated.Color(),
		LeftClick:        ParseClickAction(":cycle"),
		RightClick:       ClickAction{},
		MiddleClick:      ClickAction{},
		ScrollUp:         ClickAction{},
		ScrollDown:       ClickAction{},
		AutoSaverAt:      AutoSaverNever,
	}
}

// Clicks returns the five input bindings.
func (c PowerProfilesConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}
