package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/osdview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/widgetipc"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	osdPreviewScreenH = 220
	osdPreviewPercent = 70
)

// osdPreview is lys-shell's OSD on a small wallpaper, where
// osd.position puts it, showing the toast Show OSD flashes.
func osdPreview(k *kit) widget.Widget {
	return newLivePreview(k, "settings-osd-preview", []string{"osd"}, previewDrawing{draw: drawOsdOnScreen}).widget()
}

func drawOsdOnScreen(k *kit, cfg *config.Config, font render.Font) widget.Widget {
	if !cfg.Osd.Enabled {
		return offScreen(k, osdPreviewScreenH, "settings-osd-preview-off")
	}
	shown := wallpaperScreen(k, osdPreviewScreenH)
	t := osdSampleToast()
	card := osdview.Preview(cfg, font, osdview.Toast(t.Label, t.Icon).WithPercent(osdPreviewPercent))
	inset := widget.NewBox(widget.Column, 0, widget.Current().Padding)
	inset.Append(card.Root(), false)
	h, v := widgets.Placement(cfg.Osd.Position)
	shown.AppendAligned(inset, h, v)
	return overflowing(shown)
}

func osdSampleToast() widgetipc.Toast {
	return widgetipc.Toast{Label: locale.T().Get("settings-osd-preview-label"), Icon: osdview.VolumeIcon(osdPreviewPercent, false), Percentage: new(float64(osdPreviewPercent))}
}
