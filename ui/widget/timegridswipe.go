package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

// gridFlick is the speed in pixels a second, at scale 1, from which a
// swipe turns the page however short it was.
const gridFlick = 300

// swipeAxis is the way a finger scroll goes, which its first pixels
// settle.
type swipeAxis uint8

const (
	swipeUnsettled swipeAxis = iota
	swipeAlong
	swipeAcross
)

// gridSwipe turns the pages of a TimeGrid, a page the days it shows at
// once: the days follow the fingers across, those of the pages around
// loaded meanwhile, and settle on a page as they lift.
type gridSwipe struct {
	axis swipeAxis
	// dx and dy are how far the fingers went while the axis is unsettled.
	dx, dy float64
	kin    kinetic
	// around is whether the pages around are loaded.
	around bool
	// off is how far the days have moved, positive to later ones.
	off float64
	// to is the page they settle on while cancel is set: 0 the one they
	// are on, 1 the next and -1 the one before.
	to     int
	cancel anim.Cancel
}

// pages are the pages loaded, by how far they are from the one shown.
func (s *gridSwipe) pages() []int {
	if s.around {
		return []int{0, -1, 1}
	}
	return []int{0}
}

// loadedDays are the days of the pages loaded.
func (g *TimeGrid) loadedDays() dateSpan {
	if !g.swipe.around {
		return g.span()
	}
	return dateSpan{g.page(-1).first, g.page(1).last}
}

// page is the days of a page, counted from the one shown.
func (g *TimeGrid) page(i int) dateSpan {
	first := g.first.AddDays(i * max(g.days, g.stride))
	return dateSpan{first, first.AddDays(g.days - 1)}
}

// dayOf is the day of the column i, counted from the first shown over the
// pages around.
func (g *TimeGrid) dayOf(i int) Date {
	page := floorDiv(i, g.days)
	return g.page(page).first.AddDays(i - page*g.days)
}

// indexOf is the column of a day that is on a page.
func (g *TimeGrid) indexOf(day Date) int {
	stride, off := max(g.days, g.stride), daysBetween(g.first, day)
	page := floorDiv(off, stride)
	return page*g.days + off - page*stride
}

// daysInView are the days in view, counted from the first shown, to past
// them: a swipe brings a page around in beside the one shown.
func (g *TimeGrid) daysInView() (from, to int) {
	switch {
	case g.swipe.off > 0:
		return 0, 2 * g.days
	case g.swipe.off < 0:
		return -g.days, g.days
	}
	return 0, g.days
}

// daysRect is r without the hours beside the days, which the days slide
// under.
func (g *TimeGrid) daysRect(r render.Rect) render.Rect {
	return render.Rect{X: g.bounds.X + g.gutter, Y: r.Y, W: g.daysW(), H: r.H}
}

func (g *TimeGrid) daysW() int { return max(0, g.bounds.W-g.gutter) }

// swiped is how far a swipe is to a page around, 0 to 1, and which.
func (g *TimeGrid) swiped() (part float64, page int) {
	off, w := g.swipe.off, float64(max(1, g.daysW()))
	switch {
	case off > 0:
		return off / w, 1
	case off < 0:
		return -off / w, -1
	}
	return 0, 0
}

// nearPage is the page most of the view is of.
func (g *TimeGrid) nearPage() int {
	if part, page := g.swiped(); part >= 0.5 {
		return page
	}
	return 0
}

// swipeBy moves the days by the pixels of a finger scroll, and reports
// whether it took them: a scroll along the hours goes to them.
func (g *TimeGrid) swipeBy(dx, dy float64) bool {
	s := &g.swipe
	if s.axis == swipeUnsettled {
		s.dx, s.dy = s.dx+dx, s.dy+dy
		across, along := max(s.dx, -s.dx), max(s.dy, -s.dy)
		if max(across, along) < float64(atScale(dragSlop)) {
			return false
		}
		if across <= along || g.drag.kind != dragNone || !IsEnabled(g) {
			s.axis = swipeAlong
			return false
		}
		dx = s.dx
		g.landSwipe()
		s.axis, s.around = swipeAcross, true
		g.scroll.kin.stop()
		g.reload()
	}
	if s.axis == swipeAlong {
		return false
	}
	s.kin.sample(g, dx, 0)
	w := float64(g.daysW())
	g.slideTo(min(max(-w, s.off+dx), w))
	return true
}

// swipeEnd settles the days on a page as the fingers lift, and reports
// whether they swiped.
func (g *TimeGrid) swipeEnd() bool {
	s := &g.swipe
	axis := s.axis
	s.axis, s.dx, s.dy = swipeUnsettled, 0, 0
	if axis != swipeAcross {
		return false
	}
	s.to = g.nearPage()
	if clock := g.AnimationClock(); clock != nil {
		if speed := s.kin.velocity(clock.Now())[0]; max(speed, -speed) >= lengths().PxF(gridFlick) {
			s.to = 0
			if _, page := g.swiped(); float64(page)*speed > 0 {
				s.to = page
			}
		}
	}
	s.kin.stop()
	if !ThemedMotion(g).Travels() {
		g.turnPage()
		return true
	}
	from, to := s.off, float64(s.to*g.daysW())
	_, medium, _ := Current().MotionDurations()
	s.cancel = anim.Play(g, anim.Animate(medium, func(t float64) {
		if t >= 1 {
			g.turnPage()
			return
		}
		g.slideTo(from + float64((to-from)*t))
	}))
	return true
}

func (g *TimeGrid) slideTo(off float64) {
	g.swipe.off = off
	g.body.rearrange()
	g.rearrange()
	g.Invalidate()
}

// landSwipe puts days still moving on the page they settle on.
func (g *TimeGrid) landSwipe() {
	if g.swipe.around {
		g.turnPage()
	}
}

// turnPage shows the page the days settle on, and it alone.
func (g *TimeGrid) turnPage() {
	first, to := g.page(g.swipe.to).first, g.swipe.to
	g.dropSwipe()
	if to == 0 {
		g.reload()
		return
	}
	g.goTo(first)
}

// dropSwipe forgets a swipe where it is.
func (g *TimeGrid) dropSwipe() {
	if g.swipe.cancel != nil {
		g.swipe.cancel()
	}
	g.swipe = gridSwipe{axis: g.swipe.axis}
}

// goTo shows as many days from first on, and says so.
func (g *TimeGrid) goTo(first Date) {
	g.SetDays(first, g.days)
	if g.OnDays != nil {
		g.OnDays(first)
	}
}
