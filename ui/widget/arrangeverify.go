package widget

import (
	"fmt"

	"github.com/stubbedev/lys/lib/render"
)

// placed is where a widget stood, how often it was arranged and whether
// it owed the next frame anything, before a check of the arrangement
// holding it. A widget whose animations are parked owes the frame that
// resumes them, which AttachAnimations sees to without an arrange.
type placed struct {
	bounds   render.Rect
	arranges int
	owes     bool
}

func placedNow(n *node) placed {
	return placed{bounds: n.bounds, arranges: n.arranges, owes: n.invalid || n.arrangeStale || n.subArrange || n.anims != nil && n.anims.parked}
}

// verifyHeld is the check a lysdebug build makes of an arrangement that
// holds: it arranges w in full where the build people run returns, and
// panics when a widget below ends up elsewhere or owes a frame for what
// its Arrange found (a caret to scroll into view), since what brought
// that about changed without marking the layout. It reports whether the
// arrangement holds: never under a check already going on, which arranges
// all below. A tree with widgets left out by their scroll goes unchecked:
// arranging in full would place those too.
func verifyHeld(w Widget, n *node, r render.Rect) bool {
	t := n.scratch()
	if t.verifying {
		return false
	}
	if t.culled > 0 || t.shift.shifted {
		return true
	}
	before := map[*node]placed{}
	walkArranged(w, func(k *node) {
		before[k] = placedNow(k)
	})
	volatility := t.volatility
	t.verifying = true
	ArrangeOwn(w, r)
	t.verifying = false
	t.volatility = volatility
	broken := func(found string, args ...any) {
		panic(fmt.Sprintf("widget: %T at %v stands arranged, but arranging it %s: what changed it owes InvalidateLayout or Rearrange", w, n.bounds, fmt.Sprintf(found, args...)))
	}
	walkArranged(w, func(k *node) {
		was, known := before[k]
		k.arranges = was.arranges
		switch {
		case !known:
			broken("reaches a %T it had not placed", k.self)
		case k.bounds != was.bounds:
			broken("moves the %T below it from %v to %v", k.self, was.bounds, k.bounds)
		case !was.owes && placedNow(k).owes:
			broken("has the %T below it owe another frame", k.self)
		}
	})
	return true
}

// walkArranged visits w and every widget below it that its arrangement
// places.
func walkArranged(w Widget, visit func(n *node)) {
	n := nodeOf(w)
	if n != nil {
		if n.hidden || heldBack(w) {
			return
		}
		visit(n)
	}
	for _, k := range styleKids(w) {
		if k != nil {
			walkArranged(k, visit)
		}
	}
}
