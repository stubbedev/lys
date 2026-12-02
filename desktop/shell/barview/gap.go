package barview

import "github.com/stubbedev/lys/desktop/config"

// TrayItemGapPx is the systray's item-gap in pixels at the bar scale,
// the gap between the tray's, the task list's and the dock's entries.
func TrayItemGapPx(cfg *config.Config) int {
	return barPx(cfg, cfg.Systray.ItemGap)
}
