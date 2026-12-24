package widget

// Transitions (css-transitions-1): a rule's transition-* lists turn a
// changed computed value into a tween over the style cache, every
// other property still applying at once. Each changed longhand the
// property list names transitions with its own entry's duration, delay
// and timing function — the longhands sharing an entry share one
// tween — and interpolates through the one routine the animations use
// (style.Interpolate): smoothly where the value interpolates, and for
// a discrete longhand only under transition-behavior: allow-discrete,
// flipping halfway.

import (
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// nodeTransition is a node's transition state, allocated with its
// first transition and reused by every later one.
type nodeTransition struct {
	// from and to are the values the running transitions move between;
	// shown holds the longhands they wrote last, so a frame that writes
	// the same values damages nothing.
	from, to, shown style.Values
	groups          []*trGroup
	live            int
	steps           []anim.Step
	// cancel stops the running transitions, nil once they all landed;
	// layout is whether one of them carries a longhand that lays out.
	cancel anim.Cancel
	layout bool
}

// trGroup is the longhands one transition entry carries, and the
// callbacks its tween runs, made once per slot.
type trGroup struct {
	timing style.TransitionTiming
	props  style.PropSet
	layout bool
	// landed is the tween having reached its end.
	landed bool
	apply  func(e float64)
	ease   anim.Easing
}

// transitioning reports whether a transition the last restyle started
// is still running.
func (n *node) transitioning() bool { return n.tr != nil && n.tr.cancel != nil }

// cssSizeMover is a node as the sizeMover of its CSS transitions.
type cssSizeMover node

// sizeMoving reports a running transition of a longhand that lays out:
// the node's measured size moves with it.
func (m *cssSizeMover) sizeMoving() bool {
	n := (*node)(m)
	return n.transitioning() && n.tr.layout
}

func (m *cssSizeMover) moverNode() *node { return (*node)(m) }

// transitionStart is where a restyle to v keeps the values old holds
// for a transition to start from: old itself, unless it is the node's
// own cache, which settling v rewrites.
func (n *node) transitionStart(old, v *style.Values) *style.Values {
	if old != n.ownCS || !v.Transition.Active() {
		return old
	}
	tr := n.transition()
	tr.from = *old
	return &tr.from
}

// transition returns the node's transition state, allocating it once.
func (n *node) transition() *nodeTransition {
	if n.tr == nil {
		n.tr = &nodeTransition{}
	}
	return n.tr
}

// transitionValues starts the transitions a restyle asks for. A
// transition starts from whatever the cache holds — the settled
// values, or an earlier transition's interpolated ones — so a change
// mid-flight turns smoothly. A first style applies at once (nothing
// settled to move from, and an unarranged widget paints nothing yet)
// unless an @starting-style block names the values it starts from.
func (n *node) transitionValues(old, v *style.Values, firstStyle bool) {
	if n.transitioning() {
		n.tr.cancel()
		n.tr.cancel = nil
	}
	from := old
	fresh := firstStyle
	if fresh && v.Starting != nil {
		from, fresh = v.Starting, false
	}
	if !v.Transition.Active() || fresh || (n.bounds.Empty() && v.Starting == nil) || !anim.MotionOf(n).Travels() {
		return
	}
	n.startTransitions(from, v)
}

// startTransitions launches the tweens carrying every changed longhand
// end's transition lists name, from start to end, into the node's
// transition state.
func (n *node) startTransitions(start, end *style.Values) {
	tr := n.transition()
	tr.live = 0
	start.Set.Or(end.Set).Each(func(p style.Prop) {
		changed, known := style.Changed(start, end, p)
		if !known || !changed {
			return
		}
		tt, ok := end.Transition.For(p)
		if !ok || !style.Smooth(start, end, p) && !tt.Discrete {
			return
		}
		tr.group(n, tt).add(p)
	})
	if tr.live == 0 {
		return
	}
	if start != &tr.from {
		tr.from = *start
	}
	tr.to = *end
	tr.steps = tr.steps[:0]
	tr.layout = false
	for _, g := range tr.groups[:tr.live] {
		g.props.Each(func(p style.Prop) { style.CopyLonghand(&tr.shown, end, p) })
		g.apply(g.initial())
		tr.steps = append(tr.steps, g.step())
		tr.layout = tr.layout || g.layout
	}
	tr.cancel = anim.Play(n, anim.Parallel(tr.steps...))
}

// group returns the live group carrying tt, taking the next slot when
// none does yet.
func (tr *nodeTransition) group(n *node, tt style.TransitionTiming) *trGroup {
	for _, g := range tr.groups[:tr.live] {
		if g.timing == tt {
			return g
		}
	}
	if tr.live == len(tr.groups) {
		tr.groups = append(tr.groups, newTrGroup(n))
	}
	g := tr.groups[tr.live]
	tr.live++
	g.timing, g.props, g.layout, g.landed = tt, style.PropSet{}, false, false
	return g
}

func (g *trGroup) add(p style.Prop) {
	g.props = g.props.With(p)
	g.layout = g.layout || layoutKeyProps.Has(p) || paddingMarginBorder.Has(p)
}

func newTrGroup(n *node) *trGroup {
	g := &trGroup{}
	g.apply = func(e float64) { n.applyTransition(g, e) }
	g.ease = func(raw float64) float64 { return g.eased(raw) }
	return g
}

// applyTransition writes g's longhands at eased progress e into the
// cache and invalidates the node when any of them moved since the
// frame before; the last group to land ends the transitions.
func (n *node) applyTransition(g *trGroup, e float64) {
	tr := n.tr
	if g.landed && !slices.ContainsFunc(tr.groups[:tr.live], func(o *trGroup) bool { return !o.landed }) {
		tr.cancel = nil
		n.resettleInk()
	}
	moved := false
	g.props.Each(func(p style.Prop) {
		style.Interpolate(n.cs, &tr.from, &tr.to, p, e)
		if !style.EqualLonghand(&tr.shown, n.cs, p) {
			style.CopyLonghand(&tr.shown, n.cs, p)
			moved = true
		}
	})
	switch {
	case !moved:
	case g.layout:
		noteSizeStep((*cssSizeMover)(n))
		n.InvalidateLayout()
	default:
		n.repaint()
	}
}

// paddingMarginBorder are the box longhands whose change remeasures.
var paddingMarginBorder = style.SetOf(
	style.PropPaddingTop, style.PropPaddingRight, style.PropPaddingBottom, style.PropPaddingLeft,
	style.PropMarginTop, style.PropMarginRight, style.PropMarginBottom, style.PropMarginLeft,
	style.PropBorderTopWidth, style.PropBorderRightWidth, style.PropBorderBottomWidth, style.PropBorderLeftWidth)

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// duration, delay and skip are the entry's span: the delay holds the
// start values with no frames (the CSS fill-before), and a negative
// delay skips into the tween.
func (g *trGroup) duration() time.Duration { return seconds(g.timing.Duration) }
func (g *trGroup) delay() time.Duration    { return seconds(max(0, g.timing.Delay)) }
func (g *trGroup) skip() time.Duration     { return min(seconds(max(0, -g.timing.Delay)), g.duration()) }

// step is the entry's tween behind its delay.
func (g *trGroup) step() anim.Step {
	tween := anim.Animate(g.duration()-g.skip(), g.apply).Easing(g.ease)
	if g.delay() <= 0 {
		return tween
	}
	return anim.Sequence(anim.Delay(g.delay()), tween)
}

// eased maps the tween's raw progress, which starts past the skipped
// part, through the timing function over the whole duration, and
// records whether the tween landed.
func (g *trGroup) eased(raw float64) float64 {
	g.landed = raw >= 1
	dur := g.duration()
	if dur <= 0 {
		return 1
	}
	at := float64(g.skip()) + float64(raw*float64(dur-g.skip()))
	return g.timing.Timing.At(math.Min(math.Max(at/float64(dur), 0), 1), false)
}

// initial is the eased progress the cache shows as the transition
// starts: the start values through a delay, else the tween's first.
func (g *trGroup) initial() float64 {
	if g.delay() > 0 {
		return g.timing.Timing.At(0, true)
	}
	return g.eased(0)
}
