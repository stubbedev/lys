package styling

import (
	"testing"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func cardInk(t *testing.T, sheet *widget.Stylesheet, classes ...string) render.Insets {
	t.Helper()
	box := widget.NewBox(widget.Column, 0, 0)
	box.AddClass(append([]string{css.Card}, classes...)...)
	box.SetSizeRequest(100, 100)
	box.AttachStylesheet(sheet)
	widget.SizeWithin(box, widget.Size{W: 100, H: 100})
	box.Arrange(render.Rect{W: 100, H: 100})
	return widget.InkOutset(box)
}

// Quick Look's window, the one every host opens, paints nothing outside
// itself: lys-wm draws a window's shadow, so a shadow of its own would
// widen the surface past the window. The power menu's card does cast
// one.
func TestQuickLooksWindowCastsNoShadowOfItsOwn(t *testing.T) {
	cfg := config.Defaults()
	sheet := widget.NewStylesheet(BundleCSS(cfg, cfg.Styling.ActivePalette(), colors.Default()), 200)
	if menu := cardInk(t, sheet, "power-menu-surface"); menu.Bottom == 0 {
		t.Fatal("the power menu casts no shadow")
	}
	if got := windowInk(sheet, "quick-look"); got != (render.Insets{}) {
		t.Errorf("Quick Look's window paints %+v outside itself, want nothing", got)
	}
}

func windowInk(sheet *widget.Stylesheet, class string) render.Insets {
	box := widget.NewBox(widget.Column, 0, 0)
	box.SetElement("window")
	box.AddClass(class)
	box.SetSizeRequest(100, 100)
	box.AttachStylesheet(sheet)
	widget.SizeWithin(box, widget.Size{W: 100, H: 100})
	box.Arrange(render.Rect{W: 100, H: 100})
	return widget.InkOutset(box)
}
