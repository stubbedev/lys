package htmlwidget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
)

// LookOf is the look of theme t at the desktop scale: its background
// as paper, its text as ink, its accent as links, and body text at the
// desktop's body size in CSS px.
func LookOf(t *widget.Theme, scale float64) htmlview.Look {
	return htmlview.Look{
		Paper: rgbOf(t.Bg), Ink: rgbOf(t.Text), Link: rgbOf(t.Accent), Dark: t.IsDark(),
		TextPx: widgets.TextPx(styling.Body, scale) / scale,
	}
}

func rgbOf(c render.Color) htmlview.RGB { return htmlview.RGB{R: c.R(), G: c.G(), B: c.B()} }
