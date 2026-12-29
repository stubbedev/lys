package widgets

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// What shows code is told its colors as it is laid out, and again only once the
// stylesheet gives others.
func TestColoredTellsTheColorsOfTheStylesheet(t *testing.T) {
	var told []widget.TextScheme
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(NewColored(widget.NewBox(widget.Column, 0, 0), func(s widget.TextScheme) { told = append(told, s) }), true)
	cfg := config.Defaults()
	cfg.Styling.Appearance = config.AppearanceDark
	root.AttachStylesheet(apptheme.New(cfg).Sheet)
	layoutAt(root, 100, 100)
	layoutAt(root, 100, 100)
	if len(told) != 1 || len(told[0]) == 0 {
		t.Fatalf("told %d times", len(told))
	}
	cfg.Styling.Appearance, cfg.Styling.PaletteBaseTheme = config.AppearanceLight, "gruvbox-dark"
	root.AttachStylesheet(apptheme.New(cfg).Sheet)
	root.Paint(render.New(make([]byte, render.Stride(100)*100), render.Stride(100), 100, 100))
	if len(told) != 2 {
		t.Errorf("told %d times once the stylesheet changed", len(told))
	}
}
