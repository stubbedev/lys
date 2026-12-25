package widget

import "fmt"

// measured is what a widget has measured, and how often it did, before a
// check measures it anew.
type measured struct {
	answers     [4]measureEntry
	fresh, lost bool
	baseline    bool
	misses      int
}

func measuredNow(n *node) measured {
	return measured{answers: n.measures, fresh: n.measureFresh, lost: n.measureLost, baseline: n.baselineRead, misses: n.measureMisses}
}

func (m measured) restore(n *node) {
	n.measures, n.measureFresh, n.measureLost, n.baselineRead, n.measureMisses = m.answers, m.fresh, m.lost, m.baseline, m.misses
}

// doubted appends n and the widgets below it that a mark left in doubt.
func doubted(n *node, to []*node) []*node {
	if !n.measureDoubt || n.self == nil {
		return to
	}
	to = append(to, n)
	for _, k := range styleKids(n.self) {
		if kn := nodeOf(k); kn != nil {
			to = doubted(kn, to)
		}
	}
	return to
}

// verifyStanding is the check a lysdebug build makes of the widgets a
// change of layout stopped below: each measures anew what it had
// measured, and panics when an answer differs, since its Measure then
// reads something of a widget below that the widget's own answers do not
// tell (placeChanged), or of one outside its children.
func verifyStanding(ns []*node) {
	for _, n := range ns {
		if n.measureDoubt || n.measuresStale() || n.subStyle || isLazy(n.self) || n.scratch().verifying {
			continue
		}
		was, before := n.measures, map[*node]measured{}
		walkArranged(n.self, func(k *node) { before[k] = measuredNow(k) })
		t := n.scratch()
		t.verifying = true
		n.dropMeasureCache()
		for _, e := range was {
			if !e.ok {
				continue
			}
			measureOwn(n.self, e.axis, e.forSize)
			if now, ok := n.cachedMeasure(e.axis, e.forSize); ok && now != e.out {
				panic(fmt.Sprintf("widget: %T keeps its measure %v along %v at %d, but measures %v now: what changed below it owes its parent the change", n.self, e.out, e.axis, e.forSize, now))
			}
		}
		t.verifying = false
		walkArranged(n.self, func(k *node) {
			if was, ok := before[k]; ok {
				was.restore(k)
			}
		})
	}
}
