// The enter/exit visual half of a popup: a widget.Morph the
// coordinator drives. A growing popup grows out of the edge facing its
// anchor - scaling up while a rounded clip unrolls away from the
// anchor and the surface fades in - with its shadow and plate drawn for
// the unrolled shape, and shrinks back into the anchor on the way out;
// a lifting one scales about its center as it fades, and a fading one
// only fades. Everything stays inside the popup's own surface.
package popup

import (
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/widget"
)

// animView is the popup's animated paint wrapper around the content
// root Run was handed.
type animView struct {
	morph *widget.Morph
}

// newAnimView wraps root for motion painting. reveal and visual seed
// the wrapper - the coordinator may already hold a frame from an Enter
// that ran before the content existed (zero-duration enters land
// inside New). The motion grows from the content edge facing the
// anchor; plate paints the shadow and plate for a content rect inside
// the inset gutter.
func newAnimView(root widget.Widget, reveal float64, visual anim.Visual, g Gravity, inset int, plate func(cv *render.Canvas, content render.Rect)) *animView {
	m := widget.NewMorph(root)
	m.SetOrigin(originOf(g))
	m.SetRadius(widget.Current().Radius)
	m.SetPlate(inset, plate)
	m.SetReveal(reveal, visual)
	return &animView{morph: m}
}

// originOf is the edge the popup grows from: the one facing its
// anchor. Below its anchor (bottom gravity) it grows down from its top
// edge, above it up from its bottom edge, and so on.
func originOf(g Gravity) (float64, float64) {
	switch g {
	case GravityTop:
		return 0.5, 1
	case GravityLeft:
		return 1, 0.5
	case GravityRight:
		return 0, 0.5
	default:
		return 0.5, 0
	}
}

// MotionOutset is the room a popup of kind opening along g reserves
// around content of size whose paint reaches ink outside it: the reach
// of its enter and exit at full motion as motion plans them, so no
// frame of either meets the surface's edge.
func MotionOutset(motion *surfx.Profile, kind surfx.Kind, g Gravity, size widget.Size, ink render.Insets) render.Insets {
	visuals, peak := motion.Plan(kind, anim.MotionFull).Reach()
	fx, fy := originOf(g)
	return widget.MorphOutset(size, ink, fx, fy, peak, visuals[:]...)
}

// setProgress applies one motion frame.
func (a *animView) setProgress(reveal float64, visual anim.Visual) {
	a.morph.SetReveal(reveal, visual)
}
