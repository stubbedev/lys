package osdview

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheToastWithUndo(t *testing.T) {
	for name, what := range map[string]string{"osd-undo": "Bread", "osd-undo-long": "Send the invoice of the second quarter to the printer"} {
		t.Run(name, func(t *testing.T) {
			cfg := config.Defaults()
			done := Toast(shelllocale.T("undo-checked-off", i18n.Str("what", what)), symbolic.Check).WithUndo(func() {})
			v := Preview(cfg, treetest.Font(t), done)
			v.Host(apptheme.New(cfg).Sheet)
			size := widget.SizeWithinAsChild(v.Root(), widget.Size{W: 1920, H: 1080})
			d := treetest.NewFrames(treetest.DrawRaster)
			d.Start(t, v.Root(), size.W, size.H, 2*render.FractionalDenom, render.Color(0))
			d.Settle(t, 4)
			windowtest.Goldens{}.Keep(t, windowtest.Shown(t, d, v.Root().Bounds()), name)
		})
	}
}
