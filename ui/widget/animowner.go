package widget

import (
	"slices"
	"sync"
	"sync/atomic"
	"weak"

	"github.com/stubbedev/lys/ui/anim"
)

type hosting struct{ clock *anim.Clock }

type treeTop struct {
	key  any
	host atomic.Pointer[hosting]
	// waiting is the widgets this tree's launches wait on, and parked
	// those whose looping animation stopped until they can be seen, both
	// the loop's alone; pending is how many they hold, which a drop
	// reads from whichever goroutine ends the host.
	waiting, parked []weak.Pointer[node]
	pending         atomic.Int64
}

var (
	nodelessTops = struct {
		mu   sync.Mutex
		tops map[any]*treeTop
	}{tops: map[any]*treeTop{}}
	hostedTops = struct {
		mu      sync.Mutex
		byClock map[*anim.Clock][]*treeTop
	}{byClock: map[*anim.Clock][]*treeTop{}}
)

// Host marks root as the top of a tree a host shows on screen, a
// window's, a popover's or a toast's, whose animations run on clock,
// and returns the call that ends it. Only widgets under a hosted root
// animate: a subtree removed from its tree, a tree whose window closed,
// or one a test arranged and dropped schedules no frames, and what it
// launches waits until its tree is hosted again. Hosting a root again
// moves it to the later host; ending the earlier one leaves it there.
func Host(root Widget, clock *anim.Clock) (unhost func()) {
	checkLoop("Host")
	if clock == nil {
		panic("widget: Host: nil clock")
	}
	t := ensureTop(hostKey(root))
	if old := t.host.Load(); old != nil {
		unlistHosted(t, old.clock)
	}
	h := &hosting{clock: clock}
	t.host.Store(h)
	hostedTops.mu.Lock()
	hostedTops.byClock[clock] = append(hostedTops.byClock[clock], t)
	hostedTops.mu.Unlock()
	return func() {
		if !t.host.CompareAndSwap(h, nil) {
			return
		}
		unlistHosted(t, h.clock)
		dropIfIdle(t)
	}
}

func unlistHosted(t *treeTop, c *anim.Clock) {
	if lastOnClock(t, c) {
		sharedShots.dropClock(c)
	}
}

func lastOnClock(t *treeTop, c *anim.Clock) bool {
	hostedTops.mu.Lock()
	defer hostedTops.mu.Unlock()
	tops := slices.DeleteFunc(hostedTops.byClock[c], func(o *treeTop) bool { return o == t })
	if len(tops) == 0 {
		delete(hostedTops.byClock, c)
		return true
	}
	hostedTops.byClock[c] = tops
	return false
}

func hostKey(w Widget) any {
	if n := nodeOf(w); n != nil {
		return n
	}
	return w
}

func topKey(n *node) any {
	for {
		p := n.parent
		if p == nil {
			return n
		}
		for nodeOf(p) == nil {
			up := parentOf(p)
			if up == nil {
				return p
			}
			p = up
		}
		n = nodeOf(p)
	}
}

func lookupTop(key any) *treeTop {
	if n, ok := key.(*node); ok {
		return n.top.Load()
	}
	nodelessTops.mu.Lock()
	defer nodelessTops.mu.Unlock()
	return nodelessTops.tops[key]
}

func ensureTop(key any) *treeTop {
	if n, ok := key.(*node); ok {
		if t := n.top.Load(); t != nil {
			return t
		}
		t := &treeTop{key: n}
		if !n.top.CompareAndSwap(nil, t) {
			return n.top.Load()
		}
		return t
	}
	nodelessTops.mu.Lock()
	defer nodelessTops.mu.Unlock()
	t := nodelessTops.tops[key]
	if t == nil {
		t = &treeTop{key: key}
		nodelessTops.tops[key] = t
	}
	return t
}

func dropIfIdle(t *treeTop) {
	if t.host.Load() != nil || t.pending.Load() > 0 {
		return
	}
	if n, ok := t.key.(*node); ok {
		n.top.CompareAndSwap(t, nil)
		return
	}
	nodelessTops.mu.Lock()
	defer nodelessTops.mu.Unlock()
	if nodelessTops.tops[t.key] == t {
		delete(nodelessTops.tops, t.key)
	}
}

// AnimationClock is the clock of the host whose tree holds the widget,
// nil while no hosted tree holds it: anim.Owner.
func (n *node) AnimationClock() *anim.Clock {
	if t := lookupTop(topKey(n)); t != nil {
		if h := t.host.Load(); h != nil {
			return h.clock
		}
	}
	return nil
}

// ScheduleAnimation starts l on the clock of the host whose tree holds
// the widget, now or, while no hosted tree holds it, once one does
// (AttachAnimations): anim.Owner.
func (n *node) ScheduleAnimation(l *anim.Launch) {
	key := topKey(n)
	t := lookupTop(key)
	if t != nil {
		if h := t.host.Load(); h != nil {
			l.Start(h.clock)
			return
		}
	}
	if n.rare == nil || len(n.rare.awaiting) == 0 {
		t = ensureTop(key)
		t.await(weak.Make(n))
	}
	st := n.rareState()
	st.awaiting = slices.DeleteFunc(st.awaiting, (*anim.Launch).Cancelled)
	if !slices.Contains(st.awaiting, l) {
		st.awaiting = append(st.awaiting, l)
	}
}

// AttachAnimations starts what widgets launched while no hosted tree held
// them, for each widget a tree hosted on clock holds now, on clock. Each
// application's loop calls it with its own clock once its windows have
// arranged, so it touches only the trees that application hosts; a test
// that hosts a tree and arranges it calls it before it ticks. It also
// resumes the looping animations that parked while their widget could
// not be seen and that it can be seen in now (onScreen).
func AttachAnimations(clock *anim.Clock) {
	checkLoop("AttachAnimations")
	hostedTops.mu.Lock()
	tops := hostedTops.byClock[clock]
	hostedTops.mu.Unlock()
	for _, t := range tops {
		t.settle(clock)
	}
	for _, t := range tops {
		t.wakeSeen()
	}
}

func (t *treeTop) await(n weak.Pointer[node]) {
	t.waiting = append(t.waiting, n)
	t.count()
}

func (t *treeTop) park(n weak.Pointer[node]) {
	if !slices.Contains(t.parked, n) {
		t.parked = append(t.parked, n)
		t.count()
	}
}

func (t *treeTop) count() { t.pending.Store(int64(len(t.waiting) + len(t.parked))) }

// settle starts what the tree's widgets wait to launch on startOn, nil
// for none, and hands the widgets another tree holds by now to its top.
func (t *treeTop) settle(startOn *anim.Clock) {
	t.waiting = slices.DeleteFunc(t.waiting, func(wp weak.Pointer[node]) bool {
		n := wp.Value()
		if n == nil || n.rare == nil {
			return true
		}
		n.rare.awaiting = slices.DeleteFunc(n.rare.awaiting, (*anim.Launch).Cancelled)
		if len(n.rare.awaiting) == 0 {
			return true
		}
		if key := topKey(n); key != t.key {
			ensureTop(key).await(wp)
			return true
		}
		if startOn == nil {
			return false
		}
		for _, l := range n.rare.awaiting {
			l.Start(startOn)
		}
		n.rare.awaiting = nil
		return true
	})
	t.parked = slices.DeleteFunc(t.parked, func(wp weak.Pointer[node]) bool {
		n := wp.Value()
		if n == nil {
			return true
		}
		key := topKey(n)
		if key == t.key {
			return false
		}
		ensureTop(key).park(wp)
		return true
	})
	t.count()
}

// wakeSeen resumes the looping animations of the tree's parked widgets
// that can be seen by now.
func (t *treeTop) wakeSeen() {
	if len(t.parked) == 0 {
		return
	}
	var due []*node
	t.parked = slices.DeleteFunc(t.parked, func(wp weak.Pointer[node]) bool {
		n := wp.Value()
		if n == nil {
			return true
		}
		if !onScreen(n.self) {
			return false
		}
		due = append(due, n)
		return true
	})
	t.count()
	for _, n := range due {
		n.wakeSeen()
	}
}

func waitingTopMoving(w, parent Widget) *treeTop {
	n := nodeOf(w)
	if n == nil || n.parent == parent {
		return nil
	}
	if t := lookupTop(topKey(n)); t != nil && t.pending.Load() > 0 {
		return t
	}
	return nil
}

func refileWaiting(t *treeTop) {
	if t == nil {
		return
	}
	t.settle(nil)
	dropIfIdle(t)
}
