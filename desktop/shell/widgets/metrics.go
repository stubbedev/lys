package widgets

import (
	"math"

	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// iconPx is the size of an icon in a window's rows and buttons.
const iconPx = 16

// Metrics is the face and the scale a window lays out by.
type Metrics struct {
	Font  render.Font
	Scale float64
}

// Face is the face of text in role.
func (m Metrics) Face(role styling.TextRole) widget.TextFace {
	return widget.TextFace{Font: m.Font, Px: TextPx(role, m.Scale)}
}

// Space is r in whole pixels.
func (m Metrics) Space(r tokens.Rem) int {
	return int(math.Round(r.Px(widget.RootFontSize(), m.Scale)))
}

// Px is a length n at scale 1.
func (m Metrics) Px(n int) int { return int(math.Round(float64(n) * m.Scale)) }

// Unscaled is the length at scale 1 that px is, which Px undoes.
func (m Metrics) Unscaled(px int) int { return int(math.Round(float64(px) / m.Scale)) }

// IconPx is the size of an icon beside text.
func (m Metrics) IconPx() float64 { return float64(m.Px(iconPx)) }

// Icon is the theme icon name beside text.
func (m Metrics) Icon(name string) *widget.Icon { return widget.NewThemeIcon(name, m.Px(iconPx)) }
