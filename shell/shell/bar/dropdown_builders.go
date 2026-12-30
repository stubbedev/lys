package bar

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// dropdownBuilders maps the dropdown names onto content builders; each returns the popover's card tree.
func dropdownBuilders() map[config.Dropdown]func(ctx ModuleContext) widget.Widget {
	return map[config.Dropdown]func(ctx ModuleContext) widget.Widget{
		config.DropdownCalendar:       calendarDropdown,
		config.DropdownAudio:          audioDropdown,
		config.DropdownBrightness:     brightnessDropdown,
		config.DropdownBattery:        batteryDropdown,
		config.DropdownNetwork:        networkDropdown,
		config.DropdownBluetooth:      bluetoothDropdown,
		config.DropdownMedia:          mediaDropdown,
		config.DropdownNotification:   notificationDropdown,
		config.DropdownRecorder:       recorderDropdown,
		config.DropdownTreeman:        treemanDropdown,
		config.DropdownMail:           mailDropdown,
		config.DropdownBitwarden:      bitwardenDropdown,
		config.DropdownAgents:         agentsDropdown,
		config.DropdownTodos:          todosDropdown,
		config.DropdownWeather:        weatherDropdown,
		config.DropdownDashboard:      dashboardDropdown,
		config.DropdownControlCenter:  controlCenterDropdown,
		config.DropdownBackgroundApps: backgroundAppsDropdown,
	}
}

// dropdownFont is the dropdowns' face and text size: the body size
// times the styling scale, the --text-body the stylesheet sizes the
// lys-ui parts around them by.
func dropdownFont(ctx ModuleContext) (render.Font, float64) {
	return ctx.Font, widgets.TextPx(styling.Body, float64(ctx.Config.Styling.Scale))
}
