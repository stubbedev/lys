package onerender

import (
	"math"
	"sort"
	"strings"
)

// One running CSS animation or transition: its timing (CSS Animations 1
// section 3, CSS Transitions 1 section 2) and the values it gives.

const (
	phaseIdle   int8 = -1
	phaseBefore int8 = 0
	phaseActive int8 = 1
	phaseAfter  int8 = 2
)

const (
	dirNormal = iota
	dirReverse
	dirAlternate
	dirAlternateReverse
)

const (
	fillBackwards = 1 << iota
	fillForwards
)

// kframe is one keyframe of one property.
type kframe struct {
	off  float64
	val  string
	ease Easing
}

// effect is a running transition or animation of one element.
type effect struct {
	trans bool
	name  string // the animation name, or the transition's property
	// A transition's property and values. revStart and revFactor are the
	// reversing-adjusted start value and the reversing shortening factor
	// (CSS Transitions 1 section 3).
	from, to  string
	revStart  string
	revFactor float64
	// An animation's properties (sorted) and their keyframes.
	props  []string
	frames map[string][]kframe

	start      float64 // host time of the timeline's origin
	delay, dur float64 // ms
	iters      float64 // may be +Inf
	dir        int
	fill       int
	paused     bool
	pausedAt   float64
	ease       Easing // a transition's easing
	ctx        animCtx

	phase   int8
	iter    int64
	ended   bool
	removed bool
}

func (e *effect) localTime(now float64) float64 {
	if e.paused {
		return e.pausedAt
	}
	return now - e.start
}

func (e *effect) activeDur() float64 {
	if e.dur <= 0 || e.iters <= 0 {
		return 0
	}
	if math.IsInf(e.iters, 1) {
		return math.Inf(1)
	}
	return float64(e.dur * e.iters)
}

// phaseAt returns the phase at local time T (Web Animations 1 section 4.5).
func (e *effect) phaseAt(t float64) int8 {
	ad := e.activeDur()
	switch {
	case t < e.delay:
		return phaseBefore
	case t >= e.delay+ad:
		return phaseAfter
	}
	return phaseActive
}

// progressAt returns the iteration index and the directed progress of the
// current iteration at local time t, and whether the effect applies a value
// there (a fill mode may leave the before and after phases without one).
func (e *effect) progressAt(t float64) (phase int8, iter int64, p float64, applies bool) {
	phase = e.phaseAt(t)
	ad := e.activeDur()
	var overall float64
	switch phase {
	case phaseBefore:
		applies = e.fill&fillBackwards != 0
		overall = 0
	case phaseAfter:
		applies = e.fill&fillForwards != 0
		overall = e.iters
		if e.dur <= 0 {
			overall = e.iters
		}
		_ = ad
	default:
		applies = true
		overall = (t - e.delay) / e.dur
	}
	if math.IsInf(overall, 0) || math.IsNaN(overall) {
		overall = 0
	}
	switch {
	case phase == phaseAfter && overall == math.Floor(overall) && overall > 0:
		iter, p = int64(overall)-1, 1
	default:
		fl := math.Floor(overall)
		iter, p = int64(fl), overall-fl
	}
	rev := false
	switch e.dir {
	case dirReverse:
		rev = true
	case dirAlternate:
		rev = iter%2 == 1
	case dirAlternateReverse:
		rev = iter%2 == 0
	}
	if rev {
		p = 1 - p
	}
	return
}

// valueAt returns the value of the effect's property prop at host time now.
func (e *effect) valueAt(prop string, now float64, c animCtx) (string, bool) {
	t := e.localTime(now)
	phase, _, p, applies := e.progressAt(t)
	if e.trans {
		switch phase {
		case phaseBefore:
			return e.from, true
		case phaseAfter:
			return e.to, true
		}
		x := e.ease.At(p, false)
		return mixOrFlip(prop, e.from, e.to, x, c)
	}
	if !applies {
		return "", false
	}
	fr := e.frames[prop]
	if len(fr) == 0 {
		return "", false
	}
	before := phase == phaseBefore
	return frameValue(prop, fr, p, before, c)
}

// frameValue finds the pair of keyframes around progress p and mixes them.
func frameValue(prop string, fr []kframe, p float64, before bool, c animCtx) (string, bool) {
	if len(fr) == 1 {
		return fr[0].val, true
	}
	i := sort.Search(len(fr), func(i int) bool { return fr[i].off > p })
	i--
	if i < 0 {
		i = 0
	}
	if i >= len(fr)-1 {
		i = len(fr) - 2
	}
	a, b := fr[i], fr[i+1]
	span := b.off - a.off
	local := 0.0
	if span > 0 {
		local = (p - a.off) / span
	}
	if p >= 1 && b.off >= 1 {
		local = 1
	}
	x := a.ease.At(local, before)
	return mixOrFlip(prop, a.val, b.val, x, c)
}

// mixOrFlip mixes two values, or flips from one to the other at the midpoint
// when the property has no interpolation between them (CSS Transitions 1
// section 2: discrete animation type).
func mixOrFlip(prop, a, b string, x float64, c animCtx) (string, bool) {
	if a == b {
		return a, true
	}
	if v, ok := mixValues(prop, a, b, x, c); ok {
		return v, true
	}
	if prop == "display" {
		// A value other than none holds for the whole interval, so a box
		// stays shown while it animates out (CSS Transitions 2 section 4).
		if a == "none" {
			return b, true
		}
		if b == "none" {
			if x >= 1 {
				return b, true
			}
			return a, true
		}
	}
	if x < 0.5 {
		return a, true
	}
	return b, true
}

// canMix reports whether two values of a property interpolate (rather than
// flip): only such properties transition without allow-discrete.
func canMix(prop, a, b string, c animCtx) bool {
	if valKinds[prop] == vkDiscrete {
		return false
	}
	_, ok := mixValues(prop, a, b, 0.5, c)
	return ok
}

// elapsedSec is the active time at local time t, in seconds, within the
// active interval.
func (e *effect) elapsedSec(t float64) float64 {
	a := t - e.delay
	if ad := e.activeDur(); a > ad {
		a = ad
	}
	if a < 0 {
		a = 0
	}
	return a / 1000
}

func (e *effect) intervalStart() float64 {
	v := 0.0 - e.delay // not -delay: that is -0 for a zero delay
	if ad := e.activeDur(); v > ad {
		v = ad
	}
	if v < 0 {
		v = 0
	}
	return v / 1000
}

// animEvent is a queued transition or animation event.
type animEvent struct {
	typ     string
	node    NodeID
	name    string
	elapsed float64
	time    float64
}

func (e *effect) emit(out *[]animEvent, node NodeID, suffix string, elapsed, now float64) {
	if e.trans && e.name == "display" {
		// A display transition is never reported (observed in browsers).
		return
	}
	kind := "animation"
	if e.trans {
		kind = "transition"
	}
	*out = append(*out, animEvent{typ: kind + suffix, node: node, name: e.name, elapsed: elapsed, time: now})
}

// step moves the effect to host time now and queues the events that causes
// (CSS Animations 1 section 4.2, CSS Transitions 1 section 5, by the phase
// changes of Web Animations 1 section 4.4).
func (e *effect) step(now float64, node NodeID, out *[]animEvent) {
	t := e.localTime(now)
	phase := e.phaseAt(t)
	_, iter, _, _ := e.progressAt(t)
	prev := e.phase
	if prev == phase && !(phase == phaseActive && iter != e.iter && !e.trans) {
		return
	}
	startEl := e.intervalStart()
	endEl := e.activeDur() / 1000
	if math.IsInf(endEl, 1) {
		endEl = 0
	}
	switch prev {
	case phaseIdle:
		switch phase {
		case phaseActive:
			e.emit(out, node, "start", startEl, now)
		case phaseAfter:
			e.emit(out, node, "start", startEl, now)
			e.emit(out, node, "end", endEl, now)
		}
	case phaseBefore:
		switch phase {
		case phaseActive:
			e.emit(out, node, "start", startEl, now)
		case phaseAfter:
			e.emit(out, node, "start", startEl, now)
			e.emit(out, node, "end", endEl, now)
		}
	case phaseActive:
		switch phase {
		case phaseActive:
			// An iteration boundary: the elapsed time is that of the boundary
			// between the two iterations (CSS Animations 1 section 4.2).
			b := iter
			if e.iter > b {
				b = e.iter
			}
			e.emit(out, node, "iteration", float64(b)*e.dur/1000, now)
		case phaseAfter:
			e.emit(out, node, "end", endEl, now)
		case phaseBefore:
			e.emit(out, node, "end", startEl, now)
		}
	case phaseAfter:
		switch phase {
		case phaseActive:
			e.emit(out, node, "start", endEl, now)
		case phaseBefore:
			e.emit(out, node, "start", endEl, now)
			e.emit(out, node, "end", startEl, now)
		}
	}
	e.phase, e.iter = phase, iter
	if phase == phaseAfter && e.trans {
		e.ended = true
	}
}

// ---- time lists ----

func parseTimeMs(s string) (float64, bool) {
	s = trimSpace(s)
	l := asciiLower(s)
	switch {
	case l == "auto":
		return 0, true
	case strings.HasSuffix(l, "ms"):
		v, ok := parseNum(l[:len(l)-2])
		return v, ok
	case strings.HasSuffix(l, "s"):
		v, ok := parseNum(l[:len(l)-1])
		return float64(v * 1000), ok
	}
	if v, ok := parseNum(l); ok && v == 0 {
		return 0, true
	}
	return 0, false
}

func animListAt(list []string, i int, def string) string {
	if len(list) == 0 {
		return def
	}
	return list[i%len(list)]
}
