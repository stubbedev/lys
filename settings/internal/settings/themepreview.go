package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const themePreviewH = 180

// themePreview is a small desktop in the colors the draft gives
// lys-shell's own palette.
func themePreview(k *kit) widget.Widget {
	return newLivePreview(k, "settings-theme-preview", nil, previewDrawing{draw: drawThemeDesktop}).widget()
}

// themeDesktop is the mini desktop drawn in colors, config.PaletteKeys' order.
type themeDesktop struct {
	onDrawing
	colors []render.Color
}

func drawThemeDesktop(k *kit, cfg *config.Config, _ render.Font) widget.Widget {
	t := locale.T()
	if cfg.Styling.ColorExtractor.ThemeProvider != config.ThemeProviderLysShell {
		return k.note(t.Get("settings-theme-preview-generated"), "settings-preview-state")
	}
	colors, err := paletteColors(cfg.Styling.ActivePalette())
	if err != nil {
		return previewFailed(k, err).widget()
	}
	d := &themeDesktop{colors: colors}
	d.root = rootDrawing{widget.NewDrawingArea(0, themePreviewH), owned{d}}
	d.root.AddClass("settings-theme-preview")
	desktop := miniDesktop(colors)
	d.root.OnDraw = func(cv *render.Canvas, r render.Rect) {
		previewScreen(cv, r, func(cv *render.Canvas) { desktop(cv, r) })
	}
	return d.widget()
}
