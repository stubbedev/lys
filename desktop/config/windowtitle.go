package config

import "github.com/stubbedev/lys/desktop/resources/symbolic"

// WindowTitleConfig configures the window-title module.
//
// Active window title with optional app-icon prefix.
type WindowTitleConfig struct {
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ title }}"` - "README.md - VSCode"
	// - `"{{ app }}: {{ title }}"` - "firefox: GitHub"
	Format string `cfg:"format"`
	// Fallback icon when no mapping matches.
	IconName string `cfg:"icon-name"`
	// Icon mappings. Glob patterns to icon names.
	//
	// Values are icon names from the installed icon set. Keys are patterns:
	// - No prefix: matches the window class (e.g. `"*firefox*"`)
	// - `app:` prefix: explicit window class match (e.g. `"app:org.mozilla.*"`)
	// - `title:` prefix: matches the window title (e.g. `"title:*YouTube*"`)
	//
	// Mappings of the title are checked first, then those of the class, then
	// the built-in ones.
	//
	// ## Example
	//
	// ```yaml
	// modules:
	//   window-title:
	//     icon-mappings:
	//       "*firefox*": ld-globe-symbolic
	//       "org.mozilla.*": ld-globe-symbolic
	//       "title:*YouTube*": si-youtube-symbolic
	// ```
	IconMappings map[string]string `cfg:"icon-mappings"`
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
	// Display text label.
	LabelShow bool `cfg:"label-show"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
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
}

// DefaultsWindowTitle returns the schema defaults.
func DefaultsWindowTitle() WindowTitleConfig {
	return WindowTitleConfig{
		Format:         "{{ title }}",
		IconName:       symbolic.AppWindow,
		IconMappings:   map[string]string{},
		BorderShow:     false,
		BorderColor:    TokenBlue.Color(),
		IconShow:       true,
		Tooltip:        true,
		IconColor:      ColorValue{Kind: ColorAuto},
		IconBgColor:    TokenBlue.Color(),
		LabelShow:      true,
		LabelColor:     TokenFgDefault.Color(),
		LabelMaxLength: 50,
		ButtonBgColor:  TokenBgSurfaceElevated.Color(),
		LeftClick:      ClickAction{},
		RightClick:     ClickAction{},
		MiddleClick:    ClickAction{},
		ScrollUp:       ClickAction{},
		ScrollDown:     ClickAction{},
	}
}

// Clicks returns the five input bindings.
func (c WindowTitleConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}
