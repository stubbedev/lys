package launcher

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// The type sizes Large Type tries, in logical pixels, and the margin it
// keeps around the text as a share of the output's shorter side.
const (
	largeTypeMinPx       = 12
	largeTypeMaxPx       = 480
	largeTypeMarginShare = 12
)

// largeType is Large Type: a row's text across the whole output, wrapped
// and as large as fits, over a dimmed screen.
type largeType struct {
	box   *widget.Box
	label *widget.Label
	// text is what it shows, "" while it is hidden.
	text string
}

func newLargeType(font render.Font) *largeType {
	l := &largeType{label: widget.NewLabel(widget.TextFace{Font: font, Px: largeTypeMinPx}, "", 0)}
	l.label.SetWrap(true)
	l.label.SetAlignment(render.AlignCenter)
	l.box = widget.NewBox(widget.Column, 0, 0)
	l.box.AddClass("launcher-large-type")
	l.box.Append(widget.NewBox(widget.Row, 0, 0), true)
	l.box.Append(l.label, false)
	l.box.Append(widget.NewBox(widget.Row, 0, 0), true)
	return l
}

// shown reports Large Type on the screen.
func (l *largeType) shown() bool { return l.text != "" }

// show shows text; "" hides it.
func (l *largeType) show(text string) {
	l.text = text
	l.label.SetText(text)
}

// arrange lays Large Type over out, its text at the largest size whose
// wrapped lines fit inside the margin.
func (l *largeType) arrange(out render.Rect) {
	margin := min(out.W, out.H) / largeTypeMarginShare
	w, h := out.W-2*margin, out.H-2*margin
	l.label.SetSizePx(float64(fitPx(largeTypeMinPx, largeTypeMaxPx, func(px int) bool {
		l.label.SetSizePx(float64(px))
		return l.label.Measure(widget.Row, widget.Unknown).Min <= w && l.label.Measure(widget.Column, w).Nat <= h
	})))
	l.box.SetPadding(render.UniformInsets(margin))
	widget.ArrangeOwn(l.box, out)
}

// fitPx is the largest size from lo to hi that fits, lo when none does;
// fits must hold for every size below one it holds for.
func fitPx(lo, hi int, fits func(px int) bool) int {
	best := lo
	for lo <= hi {
		mid := lo + (hi-lo)/2
		if fits(mid) {
			best, lo = mid, mid+1
		} else {
			hi = mid - 1
		}
	}
	return best
}
