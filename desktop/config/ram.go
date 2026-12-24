package config

import "github.com/stubbedev/lys/desktop/resources/symbolic"

// RamConfig configures the ram module.
//
// Memory and swap usage.
type RamConfig struct {
	// Polling interval in milliseconds.
	//
	// Faster polling increases CPU usage.
	PollIntervalMs uint64 `cfg:"poll-interval-ms"`
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ percent }}%"` - "45%"
	// - `"{{ used_gib }}/{{ total_gib }} GiB"` - "7.2/16.0 GiB"
	// - `"{{ percent }}% (Swap: {{ swap_percent }}%)"` - "45% (Swap: 12%)"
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

// DefaultsRam returns the schema defaults.
func DefaultsRam() RamConfig {
	return RamConfig{
		PollIntervalMs: 5000,
		Format:         "{{ percent }}%",
		IconName:       symbolic.MemoryStick,
		BorderShow:     false,
		BorderColor:    TokenGreen.Color(),
		IconShow:       true,
		Tooltip:        true,
		IconColor:      ColorValue{Kind: ColorAuto},
		IconBgColor:    TokenGreen.Color(),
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
func (c RamConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}
