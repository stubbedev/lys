package app

import (
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/widget"
)

// App-level CSS surface names (docs/ui/css.md): the element-name list's
// app half. Each surface names its card for the stylesheet in its
// constructor; toast and the tooltip card are widgets and name
// themselves. The dialog's
// card is the floating plate (Elevation) when client shadows paint and
// the plain root box when they do not.
const (
	elemDialog  = "dialog"
	elemPopover = "popover"
)

// popoverClass is the style class GtkPopover's node carries; a
// stylesheet styling `popover.background` takes over the popover's
// plate.
const popoverClass = "background"

// nameSurfaceElement names w's card for the stylesheet. Content a
// caller hands over (a popover's, a tooltip's) is node-backed in
// practice; anything else simply never matches surface selectors.
func nameSurfaceElement(w widget.Widget, surface string) {
	if c, ok := w.(interface{ SetElement(string) }); ok {
		c.SetElement(surface)
	}
}

type dialogFrame struct {
	root       widget.Widget
	background render.Color
	margin     int
	// card is the floating card and pad the margin box around it, both
	// nil when the content runs edge to edge.
	card *widget.Elevation
	pad  *widget.Box
}

// dialogCard builds the dialog's card from its content box: with client
// shadows on, a floating Elevation (theme shadow, rounded plate, on
// transparent window margins so the falloff blends over whatever is
// behind); shadows off, the content edge to edge on the window
// background. The margin is outside the window, whose geometry and
// input region are the card. Either way the card is named for the
// stylesheet's `dialog` element (docs/ui/css.md).
func dialogCard(root *widget.Box) dialogFrame {
	background := widget.Current().Bg
	if gutter := widget.Current().ShadowGutter(); gutter > 0 {
		card := widget.NewElevation(root).
			WithRadius(widget.Current().Radius).
			WithPlate(background)
		nameSurfaceElement(card, elemDialog)
		margin := widget.NewBox(widget.Column, 0, gutter)
		margin.Append(card, true)
		return dialogFrame{root: margin, margin: gutter, card: card, pad: margin}
	}
	nameSurfaceElement(root, elemDialog)
	return dialogFrame{root: root, background: background}
}

// fitMargin widens a floating card's margin to what the card paints
// outside itself in a window width wide (zero: its natural width) - a
// stylesheet's box-shadow with its offset included - through every
// frame of the dialog's enter and exit as motion plans them, so neither the elevation nor
// the motion meets the window's edge. Run once the card is styled.
func (f *dialogFrame) fitMargin(motion *surfx.Profile, width int) {
	if f.card == nil {
		return
	}
	avail := widget.Size{W: unboundedFit, H: unboundedFit}
	if width > 0 {
		avail.W = width
	}
	widget.SetStyleRoot(f.pad)
	naturalSize(f.pad, avail, contentWidth)
	card := f.card.Bounds()
	size := widget.Size{W: card.W, H: card.H}
	visuals, peak := motion.Plan(surfx.KindDialog, anim.MotionFull).Reach()
	reach := widget.MorphOutset(size, widget.PaintReach(f.card), 0.5, 0.5, peak, visuals[:]...)
	f.margin = max(f.margin, reach.Max())
	f.pad.SetPadding(render.UniformInsets(f.margin))
}
