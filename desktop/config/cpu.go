package config

import "github.com/stubbedev/lys/desktop/resources/symbolic"

// CpuConfig configures the cpu module.
//
// CPU usage, frequency, and temperature.
type CpuConfig struct {
	// Polling interval in milliseconds.
	//
	// Faster polling increases CPU usage.
	PollIntervalMs uint64 `cfg:"poll-interval-ms"`
	// Temperature sensor label.
	//
	// Use `"auto"` for automatic detection, or specify a
	// label (e.g., `"Tctl"`, `"Package id 0"`).
	//
	// Run `sensors` to see available labels.
	TempSensor string `cfg:"temp-sensor,type=TempSensor"`
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ percent }}%"` - "45%"
	// - `"{{ percent }}% @ {{ freq_ghz }}GHz"` - "45% @ 3.2GHz"
	// - `"{{ percent }}% {{ temp_c }}C"` - "45% 62C"
	Format string `cfg:"format"`
	// Icon name.
	IconName string `cfg:"icon-name"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Display module icon.
	IconShow bool `cfg:"icon-show"`
	// Show the module's state in a tooltip on hover.
	Tooltip bool `cfg:"tooltip"`
	// Icon foreground color.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// Display label.
	LabelShow bool `cfg:"label-show"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Max label characters before truncation. Set to 0 to disable.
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
}

// DefaultsCpu returns the schema defaults.
func DefaultsCpu() CpuConfig {
	return CpuConfig{
		PollIntervalMs: 2000,
		TempSensor:     Automatic,
		Format:         "{{ percent }}%",
		IconName:       symbolic.CPU,
		BorderShow:     false,
		BorderColor:    TokenBlue.Color(),
		IconShow:       true,
		Tooltip:        true,
		IconColor:      ColorValue{Kind: ColorAuto},
		IconBgColor:    TokenBlue.Color(),
		LabelShow:      true,
		LabelColor:     TokenFgDefault.Color(),
		LabelMaxLength: 0,
		ButtonBgColor:  TokenBgSurfaceElevated.Color(),
		LeftClick:      ClickAction{},
		RightClick:     ClickAction{},
		MiddleClick:    ClickAction{},
		ScrollUp:       ClickAction{},
		ScrollDown:     ClickAction{},
	}
}

// Clicks returns the five input bindings.
func (c CpuConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}
