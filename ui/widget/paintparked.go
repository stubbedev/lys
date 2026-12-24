package widget

import (
	"weak"

	"github.com/stubbedev/lys/lib/render"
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
		if kid != nil && !passesOn(a, kid, ink.Shifted(lag.dx, lag.dy)) {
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

// parkUnseen has the widget's looping animation, stopped as nothing
// shows it, resume (wakeSeen) once a host's tree shows the widget
// (AttachAnimations), whichever host and tree that is by then.
func (n *node) parkUnseen() { ensureTop(topKey(n)).park(weak.Make(n)) }

func (n *node) wakeSeen() {
	if n.anims != nil {
		n.resumeAnimations()
	}
	if r, ok := n.self.(seenResumer); ok {
		r.resumeSeen()
	}
}
