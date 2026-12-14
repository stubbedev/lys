package client

import (
	"fmt"
	"html"
	"strconv"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/mail/body"
)

var mailPaper = htmlview.Paper{R: 0xff, G: 0xff, B: 0xff}

type textLook struct {
	paper render.Color
	ink   render.Color
	px    float64
}

func (r *reader) textLook() textLook {
	t := widget.Current()
	return textLook{paper: t.Bg, ink: t.Text, px: widgets.TextPx(styling.Body, r.c.cfg.Scale) / r.c.cfg.Scale}
}

func (l textLook) source(s body.Shown) (htmlview.Source, error) {
	switch s := s.(type) {
	case body.Markup:
		return htmlview.Source{HTML: s.HTML, Resources: s.Pictures, Paper: mailPaper}, nil
	case body.Text:
		return htmlview.Source{HTML: l.page(string(s.Text)), Paper: htmlview.Paper{R: l.paper.R(), G: l.paper.G(), B: l.paper.B()}}, nil
	default:
		return htmlview.Source{}, fmt.Errorf("a message to show of %T", s)
	}
}

func (l textLook) page(text string) []byte {
	return []byte(`<!DOCTYPE html><html><body style="margin:0;padding:1em;color:` + cssColor(l.ink) + `;font:` + strconv.FormatFloat(l.px, 'f', -1, 64) +
		`px/1.5 sans-serif"><pre style="margin:0;font:inherit;white-space:pre-wrap;overflow-wrap:anywhere">` + html.EscapeString(text) + `</pre></body></html>`)
}

func cssColor(c render.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R(), c.G(), c.B()) }
