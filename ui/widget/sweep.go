package widget

import (
	"maps"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// How far the pointer travels from its press before a rubber band shows,
// so an unsteady click stays one, and the corners of the band, at scale 1.
const (
	sweepThreshold = 4
	sweepRadius    = 3
)

// sweepFill and sweepEdge are how much of the theme's accent the band's
// inside and its border take where no stylesheet colors them.
const (
	sweepFill = 0.18
	sweepEdge = 0.75
)

// sweep is a list's rubber band: the rectangle from where a press landed to
// the pointer, selecting the items it touches in multiple mode. Its press
// is held to the line it landed on, so the band keeps its corner on the
// content as the list scrolls.
type sweep struct {
	stylePart
	x, line, in int
	// kept is what the press leaves selected beside the band: the
	// selection it found, with ctrl or shift held.
	kept  map[int]struct{}
	shown bool
}

// armSweep sets the band's fixed corner at p and what stays selected beside it.
func (l *List) armSweep(p Point) {
	y := p.Y - l.view.Y + l.offY
	line := min(max(l.lines.at(y), 0), l.linesOf(l.model.len()))
	l.band.x, l.band.line, l.band.in = p.X-l.view.X, line, y-l.lines.top(line)
	l.band.kept = nil
	if l.modifierClicks && l.pressMods&(ModCtrl|ModShift) != 0 {
		l.band.kept = l.multi
	}
}

// sweepCorner is where the band's fixed corner stands now.
func (l *List) sweepCorner() Point {
	return Point{X: l.view.X + l.band.x, Y: l.view.Y + l.lines.top(l.band.line) + l.band.in - l.offY}
}

// sweepRect is the band from its fixed corner to the drag point, which
// counts no further than the view: what lies past it scrolls in first.
func (l *List) sweepRect() render.Rect {
	a := l.sweepCorner()
	x := min(max(l.dragPoint.X, l.view.X), l.view.X+l.view.W-1)
	y := min(max(l.dragPoint.Y, l.view.Y), l.view.Y+l.view.H-1)
	return render.Rect{X: min(a.X, x), Y: min(a.Y, y), W: max(a.X-x, x-a.X) + 1, H: max(a.Y-y, y-a.Y) + 1}
}

// sweepTo moves the band to the drag point, showing it once the pointer
// traveled the threshold.
func (l *List) sweepTo() {
	if !l.band.shown {
		a, far := l.sweepCorner(), atScale(sweepThreshold)
		dx, dy := l.dragPoint.X-a.X, l.dragPoint.Y-a.Y
		if dx*dx+dy*dy < far*far {
			return
		}
		l.band.shown, l.dragMoved = true, true
		l.band.SetElement("rubberband")
		setParents(l, &l.band)
	}
	r := l.sweepRect()
	touched := l.touchedBy(r)
	first, last := -1, -1
	for i := range touched {
		if first < 0 || i < first {
			first = i
		}
		last = max(last, i)
	}
	if a := l.sweepCorner(); a.Y > r.Y || a.Y == r.Y && a.X > r.X {
		first, last = last, first
	}
	maps.Copy(touched, l.band.kept)
	l.sweepSelect(touched, first, last)
	l.Invalidate()
}

// touchedBy is the items whose boxes r reaches.
func (l *List) touchedBy(r render.Rect) map[int]struct{} {
	set := map[int]struct{}{}
	n, c := l.model.len(), l.columns()
	top := r.Y - l.view.Y + l.offY
	from, to := max(l.lines.at(top), 0), min(l.lines.at(top+r.H-1), l.linesOf(n)-1)
	left, right := l.columnAt(Point{X: r.X}), l.columnAt(Point{X: r.X + r.W - 1})
	for line := from; line <= to; line++ {
		for i := line*c + left; i <= min(line*c+right, n-1); i++ {
			if !l.itemBox(i).Intersect(r).Empty() {
				set[i] = struct{}{}
			}
		}
	}
	return set
}

// endSweep takes the band off the list.
func (l *List) endSweep() {
	l.band.kept = nil
	if l.band.shown {
		l.band.shown = false
		l.Invalidate()
	}
}

// paintSweep draws the band over the rows: GTK's `rubberband` node, the
// theme's accent where no stylesheet names its colors.
func (l *List) paintSweep(cv *render.Canvas) {
	if !l.band.shown {
		return
	}
	v, accent := l.band.style(&l.band), Current().Accent
	edge := pickc(0, v, style.PropBorderTopColor, scaleAlpha(accent, sweepEdge))
	fill := pickc(0, v, style.PropBackgroundColor, scaleAlpha(accent, sweepFill))
	paintBoxBehindCol(cv, v, l.sweepRect(), radiusOr(v, atScale(sweepRadius)), ringOr(v, atScale(1)), fill, [4]render.Color{edge, edge, edge, edge})
}
