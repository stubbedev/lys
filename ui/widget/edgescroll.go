package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

// EdgeScroll scrolls the nearest Scroll above a widget while a drag in
// it rests in the band along the top or bottom of what the Scroll
// shows, or past it, one step each listScrollStep, as a list's rubber
// band does: a drag selecting text reaches what lies out of view. The
// widget follows the content moving under the resting pointer in its
// Arrange.
type EdgeScroll struct {
	at     Point
	dir    int
	cancel anim.Cancel
}

// edgeScroller is what an EdgeScroll scrolls down and up.
type edgeScroller interface {
	Widget
	anim.Owner
	edgeView() render.Rect
	edgeOffset() int
	setEdgeOffset(y int)
	pinnedAt(dir int) bool
}

// Drag follows a drag in w to p, in root coordinates.
func (e *EdgeScroll) Drag(w Widget, p Point) {
	if s := nearestScroll(w); s != nil {
		e.over(s, p)
		return
	}
	e.Stop()
}

// over follows a drag in s itself to p.
func (e *EdgeScroll) over(s edgeScroller, p Point) {
	e.at = p
	dir := edgeDir(s.edgeView(), p)
	if dir == 0 || s.pinnedAt(dir) {
		e.Stop()
		return
	}
	base, step := s.edgeOffset(), dir*scrollStep()
	if !anim.MotionOf(s).Travels() {
		s.setEdgeOffset(base + step)
		return
	}
	if e.cancel != nil && e.dir == dir {
		return
	}
	e.Stop()
	e.dir = dir
	e.cancel = anim.Play(s, anim.Animate(listScrollStep, func(t float64) {
		s.setEdgeOffset(base + int(float64(step)*t))
		if t >= 1 {
			e.cancel = nil
			e.over(s, e.at)
		}
	}).Easing(anim.Linear))
}

// Stop ends the scrolling: the drag ended or left the edge.
func (e *EdgeScroll) Stop() {
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	e.dir = 0
}

func nearestScroll(w Widget) *Scroll {
	for p := parentOf(w); p != nil; p = parentOf(p) {
		if s, ok := asScroll(p); ok {
			return s
		}
	}
	return nil
}

// edgeDir is the way a drag resting at p scrolls view: up in the band
// along its top or above it, down likewise, else 0.
func edgeDir(view render.Rect, p Point) int {
	edge := atScale(listEdgeScroll)
	switch {
	case p.Y < view.Y+edge:
		return -1
	case p.Y >= view.Y+view.H-edge:
		return 1
	}
	return 0
}

func (s *Scroll) edgeView() render.Rect {
	return render.Rect{X: s.view.X, Y: s.view.Y, W: s.view.W, H: s.viewH}
}

func (s *Scroll) edgeOffset() int { return s.offY }

func (s *Scroll) setEdgeOffset(y int) { s.SetOffset(s.offX, y) }

func (s *Scroll) pinnedAt(dir int) bool {
	_, maxY := s.scrollMax()
	return s.offY == min(max(0, s.offY+dir), maxY)
}

func (l *List) edgeView() render.Rect { return l.view }

func (l *List) edgeOffset() int { return l.offY }

func (l *List) setEdgeOffset(y int) { l.setOffset(y) }

func (l *List) pinnedAt(dir int) bool { return l.offY == min(max(0, l.offY+dir), l.scrollMax()) }
