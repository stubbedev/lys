package widgets

import (
	"github.com/stubbedev/lys/ui/widget"
)

// The dots of a pulse, their size and the space between them in pixels at
// scale 1.
const (
	pulseDots  = 3
	pulseDotPx = 5
	pulseGapPx = 3
)

// NewPulse is three dots that swell one after the other, for somebody who is
// at work. They stand still under reduced motion.
func NewPulse(m Metrics) *widget.Box {
	box := widget.NewBox(widget.Row, m.Px(pulseGapPx), 0)
	box.AddClass("pulse")
	for range pulseDots {
		dot := widget.NewBox(widget.Row, 0, 0)
		dot.SetSizeRequest(m.Px(pulseDotPx), m.Px(pulseDotPx))
		dot.AddClass("pulse-dot")
		box.AppendAligned(dot, false, widget.AlignCenter)
	}
	return box
}
