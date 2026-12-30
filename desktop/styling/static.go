package styling

import (
	"embed"
	"strings"

	"github.com/stubbedev/lys/lib/lazy"
)

// sheets is the built-in stylesheet, one plain CSS file per surface.
//
//go:embed css
var sheets embed.FS

// sheetOrder is the cascade order of the files under css/: later files
// override earlier ones at equal specificity, so the tokens come first
// and the surfaces after the primitives they build on (the palette and
// color tokens come from ThemeCSS and TokensCSS). TestSheetOrderCoversEveryFile pins it to the tree.
var sheetOrder = []string{
	"tokens/index.css",
	"base/index.css",
	"base/typography.css",
	"primitives/badge/index.css",
	"primitives/scrolled_list/index.css",
	"primitives/dropdown/index.css",
	"primitives/progress_ring/index.css",
	"primitives/status-dot/index.css",
	"primitives/pulse/index.css",
	"primitives/fade/index.css",
	"components/bar/container.css",
	"components/bar_button/base.css",
	"components/bar_button/block_prefix.css",
	"components/bar_button/icon_square.css",
	"components/bar_button/modifiers.css",
	"components/settings/window.css",
	"components/settings/sidebar.css",
	"components/settings/controls/yaml_editor.css",
	"components/settings/controls/bar_layout.css",
	"components/settings/controls/icon_picker.css",
	"components/settings/controls/search_picker.css",
	"components/settings/controls/card_form_list.css",
	"components/linkrow.css",
	"components/panes.css",
	"components/calendar/window.css",
	"components/mail/window.css",
	"components/agents/window.css",
	"components/notes/window.css",
	"components/contacts/window.css",
	"components/contacts/person.css",
	"modules/cava.css",
	"modules/code_view.css",
	"modules/launcher.css",
	"modules/lock.css",
	"modules/nightlight.css",
	"modules/notification_popup/content.css",
	"modules/notification_popup/index.css",
	"modules/osd/index.css",
	"modules/day_widgets.css",
	"modules/dock.css",
	"modules/treeman_dropdown/index.css",
	"modules/workspaces.css",
	"modules/audio_dropdown/section.css",
	"modules/audio_dropdown/device_picker.css",
	"modules/battery_dropdown/hero.css",
	"modules/battery_dropdown/details.css",
	"modules/brightness_dropdown/section.css",
	"modules/calendar_dropdown/clock.css",
	"modules/calendar_dropdown/calendar.css",
	"modules/control_center_dropdown/index.css",
	"modules/dashboard_dropdown/dashboard.css",
	"modules/bluetooth_dropdown/device_list.css",
	"modules/bluetooth_dropdown/index.css",
	"modules/agents_dropdown/index.css",
	"modules/mail_dropdown/index.css",
	"modules/media_dropdown/player_view.css",
	"modules/media_dropdown/source_picker.css",
	"modules/network_dropdown/active_connection.css",
	"modules/network_dropdown/network_list.css",
	"modules/network_dropdown/vpn.css",
	"modules/network_dropdown/index.css",
	"modules/notification_dropdown/item.css",
	"modules/portal_surfaces.css",
	"modules/power_menu.css",
	"modules/recorder_dropdown/index.css",
	"modules/region_overlay.css",
	"modules/share_picker.css",
	"modules/weather_dropdown/index.css",
	"base/contrast.css",
}

// StaticCSS is the built-in stylesheet: every file in sheetOrder,
// concatenated when it is first asked for.
func StaticCSS() string { return staticCSS.Get() }

var staticCSS = lazy.Value[string]{Make: concatSheets}

func concatSheets() string {
	files := make([][]byte, len(sheetOrder))
	size := 0
	for i, name := range sheetOrder {
		data, err := sheets.ReadFile("css/" + name)
		if err != nil {
			panic("styling: built-in stylesheet " + name + ": " + err.Error())
		}
		files[i] = data
		size += len(data) + 1
	}
	var b strings.Builder
	b.Grow(size)
	for _, data := range files {
		b.Write(data)
		b.WriteByte('\n')
	}
	return b.String()
}
