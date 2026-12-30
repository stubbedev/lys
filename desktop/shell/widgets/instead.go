package widgets

import (
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Instead is the line between a search and what it found that tells what was
// searched for, where that is something else than what was typed. A screen
// reader says it once it is there.
type Instead struct {
	*widget.Box
	line *widget.Label
}

// NewInstead is the line, which is not there until it is Told.
func NewInstead(m Metrics) *Instead {
	i := &Instead{Box: widget.NewBox(widget.Row, 0, 0), line: widget.NewLabel(m.Face(styling.Caption), "", 0)}
	i.line.AddClass(css.Caption, css.DimLabel)
	i.line.SetEllipsize(widget.EllipsizeEnd)
	i.SetPadding(render.Insets{Left: m.Space(tokens.SpaceSM) + m.Space(tokens.SpaceXS), Right: m.Space(tokens.SpaceSM), Bottom: m.Space(tokens.SpaceXS)})
	i.Append(i.line, true)
	i.SetVisible(false)
	return i
}

// Tell has the line say that words were searched for, or nothing for "".
func (i *Instead) Tell(words string) {
	text := ""
	if words != "" {
		text = shelllocale.InsteadOf(words)
	}
	if text == i.line.Text() {
		return
	}
	i.line.SetText(text)
	i.SetVisible(text != "")
	widget.Announce(i, text, widget.Polite)
}
