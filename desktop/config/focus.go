package config

import "github.com/stubbedev/lys/desktop/resources/symbolic"

// FocusIcon is the icon of Focus sessions: the focus module's default,
// and every Focus row of the launcher.
const FocusIcon = symbolic.ShieldCheck

// FocusConfig configures the focus module.
//
// The Focus session running: the minutes it has left beside its icon,
// hidden while none runs. A click ends the session.
//
// Controllable from the CLI: `lysctl focus start|stop|status`.
type FocusConfig struct {
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ minutes }}m"` - "25m"
	// - `"{{ profile }} · {{ minutes }}m"` - "Deep Work · 25m"
	Format string `cfg:"format"`
	// Begin a Focus session with an event of your calendars that says you are
	// busy, and end it with the event. An event of a whole day, one marked
	// free, and one you have not accepted begin none.
	DuringMeetings bool `cfg:"during-meetings"`
	// The Focus profile of those sessions, by its name in
	// `launcher.search.focus-profiles`. Left out, the first one.
	MeetingProfile *string `cfg:"meeting-profile"`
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
	// Action on left click. Default ends the Focus session.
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

// DefaultsFocus returns the schema defaults.
func DefaultsFocus() FocusConfig {
	return FocusConfig{
		Format:         "{{ minutes }}m",
		IconName:       FocusIcon,
		BorderShow:     false,
		BorderColor:    TokenAccent.Color(),
		IconShow:       true,
		Tooltip:        true,
		IconColor:      ColorValue{Kind: ColorAuto},
		IconBgColor:    TokenAccent.Color(),
		LabelShow:      true,
		LabelColor:     TokenFgDefault.Color(),
		LabelMaxLength: 0,
		ButtonBgColor:  TokenBgSurfaceElevated.Color(),
		LeftClick:      ParseClickAction(ShellBuiltinFocusEnd.String()),
		RightClick:     ClickAction{},
		MiddleClick:    ClickAction{},
		ScrollUp:       ClickAction{},
		ScrollDown:     ClickAction{},
	}
}

// Clicks returns the five input bindings.
func (c FocusConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}
