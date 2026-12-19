package widget

import "github.com/stubbedev/lys/ui/anim"

// EdgeScroll scrolls the nearest Scroll above a widget while a drag in
// it rests in the band along the top or bottom of what the Scroll
// shows, or past it, one step each listScrollStep, as a list's rubber
// band does: a drag selecting text reaches what lies out of view. The
// widget follows the content moving under the resting pointer in its
// Arrange.
type EdgeScroll struct {
	owner  Widget
	at     Point
	dir    int
	cancel anim.Cancel
}

// Drag follows a drag in w to p, in root coordinates.
func (e *EdgeScroll) Drag(w Widget, p Point) {
	e.owner, e.at = w, p
	s := nearestScroll(w)
	dir := 0
	if s != nil {
		dir = s.edgeDir(p)
	}
	if dir == 0 || s.pinnedAt(dir) {
		e.Stop()
		return
	}
	if !anim.MotionOf(s).Travels() {
		s.SetOffset(s.offX, s.offY+dir*scrollStep())
		return
	}
	if e.cancel != nil && e.dir == dir {
		return
	}
	e.Stop()
	e.dir = dir
	base, step := s.offY, dir*scrollStep()
	e.cancel = anim.Play(s, anim.Animate(listScrollStep, func(t float64) {
		s.SetOffset(s.offX, base+int(float64(step)*t))
		if t >= 1 {
			e.cancel = nil
			e.Drag(e.owner, e.at)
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

func (s *Scroll) edgeDir(p Point) int {
	edge := atScale(listEdgeScroll)
	switch {
	case p.Y < s.view.Y+edge:
		return -1
	case p.Y >= s.view.Y+s.viewH-edge:
		return 1
	}
	return 0
}

func (s *Scroll) pinnedAt(dir int) bool {
	_, maxY := s.scrollMax()
	return s.offY == min(max(0, s.offY+dir), maxY)
}
