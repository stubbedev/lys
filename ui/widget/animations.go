package widget

// The CSS animation runner: the node-side timeline that plays the
// computed animations against the style cache. Each animation counts
// its local time from the instant it was first applied (paused, the
// time holds); every frame samples the pure timing model
// (style.Animation.Sample) and writes the keyframes' effect over the
// cascade's values (style.Keyframes.Apply), the later animation in the
// list on top. A restyle re-syncs the runners — an animation the list
// still names keeps its timeline — and outside an animation's active
// interval without a fill the cascade's own values show.

import (
	"math"
	"time"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// animDriveSpan bounds one drive tween of an animation whose active
// interval does not end (infinite iterations): the drive relaunches at
// its end.
const animDriveSpan = time.Second

// nodeAnim is a node's animation state, allocated with its first
// animation.
type nodeAnim struct {
	// runs are the animations' timelines in the computed list's order.
	runs []animRunner
	// base is the cascade's values under the animations, refreshed by
	// every restyle: what a frame starts from.
	base style.Values
	// under is the frame scratch: the animated longhands beneath the
	// animation being applied.
	under style.Values
	// last is the frame scratch holding the animated longhands the
	// previous frame wrote, which a frame that changes none of them
	// leaves on screen.
	last style.Values
	// props are the longhands any running animation writes.
	props style.PropSet
	// drive cancels the tween that ticks the frames; nil when no
	// animation needs another frame.
	drive  anim.Cancel
	parked bool
	// driveID numbers the tweens drive has run, so a tween can tell
	// whether it is still the one driving.
	driveID uint64
	// at is the last instant the animations read on the node's clock,
	// where they stand while the node is in no window; zero until the
	// node first has a clock.
	at time.Time
}

// animRunner is one computed animation's timeline.
type animRunner struct {
	a style.Animation
	// start is the instant local time zero sits at, zero until the node
	// has a clock to start it on; held is the local time a paused
	// animation holds.
	start time.Time
	held  float64
}

// local is the runner's local time at now, in seconds.
func (r *animRunner) local(now time.Time) float64 {
	if !r.a.Running {
		return r.held
	}
	if r.start.IsZero() {
		return r.held
	}
	return now.Sub(r.start).Seconds()
}

// startedAt is the start that puts local time held at now, zero for no
// now: the animation waits for a clock.
func startedAt(now time.Time, held float64) time.Time {
	if now.IsZero() {
		return time.Time{}
	}
	return now.Add(-time.Duration(held * float64(time.Second)))
}

// animNow is the instant the node's animations stand at: its clock's,
// which starts the ones that waited for a clock, or, in no window, the
// last one they read.
func (n *node) animNow(na *nodeAnim) time.Time {
	c := n.AnimationClock()
	if c == nil {
		return na.at
	}
	na.at = c.Now()
	for i := range na.runs {
		if r := &na.runs[i]; r.start.IsZero() {
			r.start = startedAt(na.at, r.held)
		}
	}
	return na.at
}

// syncAnimation aligns the runners with the node's freshly computed
// animation list, matched by name: an animation the list still names
// keeps its timeline (a pause freezes it, a resume continues it), a
// new one starts now, a dropped one stops. It then writes the current
// frame over the cascade's values and drives the next frames.
func (n *node) syncAnimation(v *style.Values) {
	if len(v.Animation) == 0 || !anim.MotionOf(n).Travels() {
		n.stopAnimations()
		return
	}
	na := n.anims
	if na == nil {
		na = &nodeAnim{}
		n.anims = na
	}
	now := n.animNow(na)
	runs := make([]animRunner, 0, len(v.Animation))
	na.props = style.PropSet{}
	for _, a := range v.Animation {
		r := animRunner{a: a, start: now}
		if old := na.find(a.Name); old != nil {
			r.start, r.held = old.start, old.held
			switch {
			case old.a.Running && !a.Running:
				r.held = old.local(now)
			case !old.a.Running && a.Running:
				r.start = startedAt(now, old.held)
			}
		}
		runs = append(runs, r)
		na.props = na.props.Or(a.Keyframes.Props)
	}
	na.runs = runs
	na.base = *v
	n.animFrame(now)
	n.driveAnimations(now)
}

func (n *node) resumeAnimations() {
	if !n.anims.parked || !onScreen(n.self) {
		return
	}
	now := n.animNow(n.anims)
	n.animFrame(now)
	n.driveAnimations(now)
}

// find returns the runner playing name, nil when none.
func (na *nodeAnim) find(name string) *animRunner {
	for i := range na.runs {
		if na.runs[i].a.Name == name {
			return &na.runs[i]
		}
	}
	return nil
}

// stopAnimations drops every runner; the caller has just recomputed
// the style cache from the cascade, so nothing needs reverting.
func (n *node) stopAnimations() {
	na := n.anims
	if na == nil {
		return
	}
	if na.drive != nil {
		na.drive()
	}
	n.anims = nil
	n.Invalidate()
}

// animFrame writes the animations' effects at now over the cascade's
// values: each animated longhand starts from base, and every animation
// in effect applies on top of the ones before it, composing onto that
// value.
func (n *node) animFrame(now time.Time) {
	na := n.anims
	na.props.Each(func(p style.Prop) {
		style.CopyLonghand(&na.last, n.cs, p)
		style.CopyLonghand(n.cs, &na.base, p)
	})
	for i := range na.runs {
		r := &na.runs[i]
		progress, before, ok := r.a.Sample(r.local(now))
		if !ok {
			continue
		}
		r.a.Keyframes.Props.Each(func(p style.Prop) { style.CopyLonghand(&na.under, n.cs, p) })
		r.a.Keyframes.Apply(n.cs, &na.under, progress, &r.a.Timing, before, r.a.Composition)
	}
	moved := false
	na.props.Each(func(p style.Prop) { moved = moved || !style.EqualLonghand(n.cs, &na.last, p) })
	if !moved {
		return
	}
	if !na.props.And(style.LayoutProps).Empty() {
		n.InvalidateLayout()
		return
	}
	n.repaint()
}

// animHold is how long from now every running animation keeps the
// values it writes: each sits in an interval of its keyframes whose two
// stops declare the same values, or in its delay. Zero while any value
// may change at the next frame.
func (n *node) animHold(now time.Time) time.Duration {
	hold := math.Inf(1)
	for i := range n.anims.runs {
		r := &n.anims.runs[i]
		if !r.a.Running {
			continue
		}
		hold = min(hold, r.hold(r.local(now)))
		if hold <= 0 {
			return 0
		}
	}
	if math.IsInf(hold, 1) {
		return 0
	}
	return time.Duration(hold * float64(time.Second))
}

// hold is how many seconds past local time t the runner's values stay
// as they are, zero when they may change at once.
func (r *animRunner) hold(t float64) float64 {
	a := &r.a
	progress, before, ok := a.Sample(t)
	switch {
	case !ok && t < a.Delay, before:
		return a.Delay - t
	case !ok, t >= a.End():
		return math.Inf(1)
	}
	lo, hi, held := keyframesHold(a.Keyframes, progress)
	if !held {
		return 0
	}
	ahead, _, _ := a.Sample(t + animHoldProbe)
	if ahead >= progress {
		return float64(hi-progress) * a.Duration
	}
	return float64(progress-lo) * a.Duration
}

// animHoldMin is the shortest hold the drive sleeps through rather
// than ticking: a few frames, so a ramp's last frames tick on.
const animHoldMin = 50 * time.Millisecond

// animHoldProbe is how far past a frame hold looks to tell which way an
// animation's progress runs.
const animHoldProbe = 1e-4

// keyframesHold is the span lo <= progress < hi of iteration progress
// over which every longhand kf animates sits between two stops that
// declare the same value; false when one does not, or takes the
// underlying value at a stop no keyframe declares.
func keyframesHold(kf *style.Keyframes, progress float64) (lo, hi float64, ok bool) {
	lo, hi, ok = 0, 1, true
	kf.Props.Each(func(p style.Prop) {
		if !ok {
			return
		}
		var a, b *style.Keyframe
		for i := range kf.Frames {
			f := &kf.Frames[i]
			if !f.Props.Has(p) {
				continue
			}
			if f.Offset <= progress {
				a = f
			} else if b == nil {
				b = f
			}
		}
		if a == nil || b == nil || !a.EqualLonghand(b, p) {
			ok = false
			return
		}
		lo, hi = max(lo, a.Offset), min(hi, b.Offset)
	})
	return lo, hi, ok
}

// driveAnimations launches the tween that ticks the frames until the
// last running animation's active interval ends (a span at a time for
// an endless one); paused or finished animations need no frames. While
// every running animation holds its values the tween waits out the
// hold, so a plateau ticks no frames.
func (n *node) driveAnimations(now time.Time) {
	na := n.anims
	if na.drive != nil {
		na.drive()
		na.drive = nil
	}
	na.parked = !onScreen(n.self)
	if na.parked {
		n.parkUnseen()
		return
	}
	remaining := 0.0
	for i := range na.runs {
		r := &na.runs[i]
		if r.a.Running {
			remaining = max(remaining, r.a.End()-r.local(now))
		}
	}
	if remaining <= 0 {
		return
	}
	wait := n.animHold(now)
	span := animDriveSpan
	if !math.IsInf(remaining, 1) {
		span = max(0, time.Duration(math.Ceil(remaining*float64(time.Second)))-wait)
	}
	na.driveID++
	id := na.driveID
	var drive anim.Cancel
	drive = anim.Play(n, anim.Delay(wait), anim.Animate(span, func(t float64) {
		// The on-screen check may restyle the node, and the restyle
		// may drop the animations or drive them afresh; this tween is
		// then no longer the node's and must not touch its state.
		visible := onScreen(n.self)
		if n.anims != na || na.driveID != id {
			drive()
			return
		}
		if !visible {
			na.drive()
			na.drive = nil
			na.parked = true
			n.parkUnseen()
			return
		}
		at := n.animNow(na)
		n.animFrame(at)
		if t >= 1 || n.animHold(at) >= animHoldMin {
			na.drive()
			na.drive = nil
			n.driveAnimations(at)
		}
	}).Easing(anim.Linear))
	na.drive = drive
}
