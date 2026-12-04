package barview

import (
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/desktop/config"
)

// TrayItemGapPx is systray's item-gap in pixels at the bar scale, the
// gap between the task list's and the dock's entries; the tray's own
// entries sit the bar's module spacing apart, as a status group's
// members do.
func TrayItemGapPx(cfg *config.Config) int {
	return barPx(cfg, cfg.Systray.ItemGap)
}

// TrayInternalPaddingPx is systray's internal-padding in pixels at the
// bar scale, the room the tray keeps at both ends of its row.
func TrayInternalPaddingPx(cfg *config.Config) int {
	return barPx(cfg, cfg.Systray.InternalPadding)
}

// TrayRowPadding is the tray row's padding: internal-padding at both
// ends, left and right on a horizontal bar, top and bottom on a
// vertical one.
func TrayRowPadding(cfg *config.Config) render.Insets {
	pad := TrayInternalPaddingPx(cfg)
	if cfg.Bar.Location.IsVertical() {
		return render.Insets{Top: pad, Bottom: pad}
	}
	return render.Insets{Left: pad, Right: pad}
}
