package config

import "slices"

// ControlCenterConfig configures the control-center module.
//
// Icon-only button that opens the control center: the connectivity and
// sound controls gathered in one panel, as macOS's Control Center gathers
// them.
//
// Tiles switch Wi-Fi, Bluetooth, airplane mode and Do Not Disturb; the
// network tile shows the wired link while it is the one in use. A tile
// hides while its device is absent. Clicking a tile's round icon switches
// it, and clicking the rest of a tile, or a slider's title, opens that
// section's full dropdown in the panel's place, with a back button to
// return.
type ControlCenterConfig struct {
	// Icon name to display, put in the `closed` state and, while the
	// control center is open, the `open` state.
	IconName string `cfg:"icon-name"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Icon foreground color. Auto selects based on variant for contrast.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// Action on right click.
	RightClick ClickAction `cfg:"right-click"`
	// Action on middle click.
	MiddleClick ClickAction `cfg:"middle-click"`
	// Action on scroll up.
	ScrollUp ClickAction `cfg:"scroll-up"`
	// Action on scroll down.
	ScrollDown ClickAction `cfg:"scroll-down"`
	// Action on left click.
	LeftClick ClickAction `cfg:"left-click"`
	// The sections the panel shows, top to bottom. A section left out is
	// not shown, and one listed twice shows once, at its first place.
	Sections []ControlCenterSection `cfg:"sections"`
}

// DefaultsControlCenter returns the schema defaults.
func DefaultsControlCenter() ControlCenterConfig {
	return ControlCenterConfig{
		IconName:    ControlCenterAnimatedIcon,
		BorderShow:  false,
		BorderColor: TokenBlue.Color(),
		IconColor:   ColorValue{Kind: ColorAuto},
		IconBgColor: TokenBlue.Color(),
		RightClick:  ClickAction{},
		MiddleClick: ClickAction{},
		ScrollUp:    ClickAction{},
		ScrollDown:  ClickAction{},
		LeftClick:   OpenDropdown(DropdownControlCenter),
		Sections: []ControlCenterSection{
			ControlCenterTiles,
			ControlCenterBrightness,
			ControlCenterSound,
			ControlCenterMicrophone,
			ControlCenterMedia,
		},
	}
}

// Clicks returns the five input bindings.
func (c ControlCenterConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}

// Shown is the sections the panel shows in their order, each once.
func (c ControlCenterConfig) Shown() []ControlCenterSection {
	shown := make([]ControlCenterSection, 0, len(c.Sections))
	for _, s := range c.Sections {
		if !slices.Contains(shown, s) {
			shown = append(shown, s)
		}
	}
	return shown
}

// ControlCenterSection is part of the control-center module's
// configuration.
//
// One section of the control center.
type ControlCenterSection string

// ControlCenterSection values.
const (
	// The Wi-Fi, Bluetooth, airplane mode and Do Not Disturb tiles
	ControlCenterTiles ControlCenterSection = "tiles"
	// The output volume, its mute, and the output device
	ControlCenterSound ControlCenterSection = "sound"
	// The input volume, its mute, and the input device
	ControlCenterMicrophone ControlCenterSection = "microphone"
	// The display brightness, while a backlight is there
	ControlCenterBrightness ControlCenterSection = "brightness"
	// The playing media, while a player is active
	ControlCenterMedia ControlCenterSection = "media"
)

func (ControlCenterSection) variants() []string {
	return names(ControlCenterTiles, ControlCenterSound, ControlCenterMicrophone, ControlCenterBrightness, ControlCenterMedia)
}
