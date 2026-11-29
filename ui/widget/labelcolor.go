package widget

import (
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/style"
)

// SetColor sets the label's programmatic ink, the dynamic counterpart
// of NewLabel's color argument: modules that restyle per state (battery
// thresholds, workspace focus) call it instead of rebuilding the label.
// A stylesheet color declaration still outranks it, per the cascade;
// 0 is the no-color value and falls through to the theme.
func (l *Label) SetColor(c render.Color) {
	if l.color == c {
		return
	}
	l.color = c
	l.Invalidate()
}

// Color returns the label's current programmatic ink, or 0 when the
// label inherits.
func (l *Label) Color() render.Color { return l.color }

// textInk is a text widget's ink: its programmatic color, else the first
// of the cascades vs that colors it, else the theme's text color at
// paint time, so a text widget built without a color follows theme
// switches. The theme is read only when it decides.
func textInk(c render.Color, vs ...*style.Values) render.Color {
	if c != 0 {
		return c
	}
	for _, v := range vs {
		if v.Has(style.PropColor) {
			return v.Color
		}
	}
	return Current().Text
}
