package htmlwidget

import (
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// LookOf is the look of theme t at the desktop scale, on paper, the
// background of what shows the document: its text as ink, its accent as links,
// and body text at the desktop's body size in CSS px.
func LookOf(t *widget.Theme, paper render.Color, scale float64) htmlview.Look {
	return htmlview.Look{
		Paper: rgbOf(paper), Ink: rgbOf(t.Text), Link: rgbOf(t.Accent), Dark: t.IsDark(),
		TextPx: widgets.TextPx(styling.Body, scale) / scale,
	}
}

func rgbOf(c render.Color) htmlview.RGB { return htmlview.RGB{R: c.R(), G: c.G(), B: c.B()} }
