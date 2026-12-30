package config

import "github.com/stubbedev/lys/desktop/resources/symbolic"

// AgentsIcon is the icon of the agents module.
const AgentsIcon = symbolic.Bot

// AgentsModuleConfig configures the agents module.
//
// How many sessions of the agents work or wait for an answer, with the sessions in a
// dropdown.
type AgentsModuleConfig struct {
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ waiting or working or '' }}"` - "1"
	// - `"{{ working }} working, {{ waiting }} waiting"` - "2 working, 1 waiting"
	Format string `cfg:"format"`
	// Symbolic icon name.
	IconName string `cfg:"icon-name"`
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
	// Display text label.
	LabelShow bool `cfg:"label-show"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// Action on left click. Opens the agents dropdown by default.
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

// DefaultsAgentsModule returns the schema defaults.
func DefaultsAgentsModule() AgentsModuleConfig {
	return AgentsModuleConfig{
		Format:         "{{ waiting or working or '' }}",
		IconName:       AgentsIcon,
		BorderShow:     false,
		BorderColor:    TokenGreen.Color(),
		IconShow:       true,
		Tooltip:        true,
		IconColor:      ColorValue{Kind: ColorAuto},
		IconBgColor:    TokenBgSurfaceElevated.Color(),
		LabelShow:      true,
		LabelColor:     ColorValue{Kind: ColorAuto},
		LabelMaxLength: 0,
		ButtonBgColor:  TokenBgSurfaceElevated.Color(),
		LeftClick:      OpenDropdown(DropdownAgents),
		RightClick:     ClickAction{},
		MiddleClick:    ClickAction{},
		ScrollUp:       ClickAction{},
		ScrollDown:     ClickAction{},
	}
}

// Clicks returns the five input bindings.
func (c AgentsModuleConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}
