package bar

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
)

// barStyle is what the Go-painted surfaces (the dropdown panels, the
// workspace buttons, the popups) read to match the bar: the resolved
// palette and the text ink and size. The bar itself is styled by the
// app stylesheet (apptheme.Theme), the hover and pressed tints of its
// buttons, tray items, task entries and dock entries included; nothing
// here re-derives its cascade.
type barStyle struct {
	palette *styling.Palette

	// fg is the default ink. Bar modules get a copy with fg zero (unset,
	// so the stylesheet's --bar-btn-label-color applies).
	fg render.Color
	// moduleGap spaces the items of a bar zone, groupGap the modules
	// of a group.
	moduleGap, groupGap int
	labelPx             float64
}

// forModules is the modules' copy: their ink is left to the
// stylesheet (--bar-btn-label-color, the label-color option).
func (s barStyle) forModules() barStyle {
	s.fg = 0
	return s
}

// computeStyle resolves the Go-painted surfaces' parameters: sizes in
// pixels (rem base times bar scale, pixels literal) and colors through
// the token table.
func computeStyle(cfg *config.Config, palette *styling.Palette) barStyle {
	fg, _ := styling.ResolveColor(mustToken(config.TokenFgDefault), palette)
	return barStyle{
		palette:   palette,
		fg:        fg,
		moduleGap: barview.ModuleGap(cfg),
		groupGap:  barview.GroupGap(cfg),
		labelPx:   barview.LabelPx(cfg),
	}
}

// mustToken wraps a literal token lookup; a typo in one of these
// constants is a programming error, not a config error.
func mustToken(t config.CssToken) config.ColorValue {
	return config.ColorValue{Kind: config.ColorToken, Token: t}
}
