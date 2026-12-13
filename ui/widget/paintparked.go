package widget

import (
	"slices"
	"sync"
	"weak"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
)

type childShower interface{ showsChild(kid Widget) bool }

type seenResumer interface{ resumeSeen() }

func onScreen(w Widget) bool {
	n := nodeOf(w)
	if n == nil || n.bounds.Empty() || !shown(w) || n.AnimationClock() == nil {
		return false
	}
	ink := n.ink.Grow(n.bounds)
	var lag viewShift
	var kid Widget
	for a := w; a != nil; kid, a = a, parentOf(a) {
		if !ownVisible(a) {
			return false
		}
		an := nodeOf(a)
		if an != nil && an.culled {
			return false
		}
		if kid != nil && !passesOn(a, kid, shifted(ink, lag.dx, lag.dy)) {
			return false
		}
		if an != nil {
			d, _ := an.lag()
			lag.dx, lag.dy = lag.dx+d.dx, lag.dy+d.dy
		}
	}
	return true
}

func passesOn(a, kid Widget, ink render.Rect) bool {
	if _, contents := a.(contentsHost); !contents && !shown(a) {
		return false
	}
	if cs, ok := a.(childShower); ok && !cs.showsChild(kid) {
		return false
	}
	if dc, ok := a.(damageClipper); ok {
		if clip, clips, _ := dc.damageClip(); clips && ink.Intersect(clip).Empty() {
			return false
		}
	}
	return true
}

func sameWidget(a, b Widget) bool {
	if na := nodeOf(a); na != nil {
		return na == nodeOf(b)
	}
	return a == b
}

var unseenParks = parkedUnseen{byClock: map[*anim.Clock][]weak.Pointer[node]{}}

type parkedUnseen struct {
	mu      sync.Mutex
	byClock map[*anim.Clock][]weak.Pointer[node]
}

func (n *node) parkUnseen() {
	c := n.AnimationClock()
	if c == nil {
		return
	}
	wp := weak.Make(n)
	unseenParks.mu.Lock()
	defer unseenParks.mu.Unlock()
	if !slices.Contains(unseenParks.byClock[c], wp) {
		unseenParks.byClock[c] = append(unseenParks.byClock[c], wp)
	}
}

func (p *parkedUnseen) wake(clock *anim.Clock) {
	p.mu.Lock()
	parked := p.byClock[clock]
	delete(p.byClock, clock)
	p.mu.Unlock()
	if len(parked) == 0 {
		return
	}
	kept := parked[:0]
	var due []*node
	for _, wp := range parked {
		n := wp.Value()
		switch {
		case n == nil || n.self == nil || n.AnimationClock() != clock:
		case onScreen(n.self):
			due = append(due, n)
		default:
			kept = append(kept, wp)
		}
	}
	clear(parked[len(kept):])
	if len(kept) > 0 {
		p.mu.Lock()
		p.byClock[clock] = append(kept, p.byClock[clock]...)
		p.mu.Unlock()
	}
	for _, n := range due {
		n.wakeSeen()
	}
}

func (p *parkedUnseen) dropClock(c *anim.Clock) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.byClock, c)
}

func (n *node) wakeSeen() {
	if n.anims != nil {
		n.resumeAnimations()
	}
	if r, ok := n.self.(seenResumer); ok {
		r.resumeSeen()
	}
}
