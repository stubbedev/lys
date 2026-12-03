package barview

import "github.com/stubbedev/lys/desktop/config"

// TrayItemGapPx is systray's item-gap in pixels at the bar scale, the
// gap between the task list's and the dock's entries; the tray's own
// entries sit the bar's module spacing apart, as a status group's
// members do.
func TrayItemGapPx(cfg *config.Config) int {
	return barPx(cfg, cfg.Systray.ItemGap)
}
