package render

import (
	"math"
	"slices"
	"time"
)

const (
	gpaSteps        = 24
	gpaIntervalSlop = 1e-6
)

type gpaKeyframe struct {
	dash   []float64
	offset float64
}

type gpaMotion struct {
	frames []gpaKeyframe
	cycles float64
}

func gpaGrow(origin float64) gpaMotion {
	return gpaMotion{cycles: 1, frames: []gpaKeyframe{{dash: []float64{0, 2}, offset: -origin}, {dash: []float64{1, 0}}}}
}

func (p gpaPath) motion() gpaMotion {
	o, s := p.origin, p.animation.segment
	empty := gpaKeyframe{dash: []float64{0, 2}, offset: -o}
	full := gpaKeyframe{dash: []float64{1, 0}}
	none4 := gpaKeyframe{dash: []float64{0, 0, 0, 2}, offset: -o}
	split := gpaKeyframe{dash: []float64{o, 0, 1 - o, 2}}
	gone := gpaKeyframe{dash: []float64{0, 1, 0, 2}}
	//exhaustive:enforce
	switch p.animation.direction {
	case gpaDirectionNone:
	case gpaDirectionNormal:
		return gpaMotion{cycles: 1, frames: []gpaKeyframe{empty, full}}
	case gpaDirectionReverse:
		return gpaMotion{cycles: 1, frames: []gpaKeyframe{full, empty}}
	case gpaDirectionAlternate:
		return gpaMotion{cycles: 2, frames: []gpaKeyframe{empty, full, empty}}
	case gpaDirectionReverseAlternate:
		return gpaMotion{cycles: 2, frames: []gpaKeyframe{full, empty, full}}
	case gpaDirectionInOut:
		return gpaMotion{cycles: 2, frames: []gpaKeyframe{none4, split, gone}}
	case gpaDirectionInOutAlternate:
		return gpaMotion{cycles: 4, frames: []gpaKeyframe{none4, split, gone, split, none4}}
	case gpaDirectionInOutReverse:
		return gpaMotion{cycles: 2, frames: []gpaKeyframe{split, {dash: []float64{0, 0, 0, 2}, offset: -o}, split}}
	case gpaDirectionSegment:
		return gpaMotion{cycles: 1, frames: []gpaKeyframe{{dash: []float64{s, 1 - s}}, {dash: []float64{s, 1 - s}, offset: -1}}}
	case gpaDirectionSegmentAlternate:
		seg := []float64{s, 2}
		return gpaMotion{cycles: 2, frames: []gpaKeyframe{{dash: seg}, {dash: seg, offset: s - 1}, {dash: seg}}}
	}
	return gpaMotion{}
}

func (p gpaPath) movingPoints(attach float64) []float64 {
	o, s := p.origin, p.animation.segment
	//exhaustive:enforce
	switch p.animation.direction {
	case gpaDirectionNone:
	case gpaDirectionNormal:
		return []float64{o, attach}
	case gpaDirectionAlternate:
		return []float64{o, attach, o}
	case gpaDirectionReverse:
		return []float64{attach, o}
	case gpaDirectionReverseAlternate:
		return []float64{attach, o, attach}
	case gpaDirectionInOut:
		return []float64{o, attach, 1}
	case gpaDirectionInOutReverse:
		return []float64{1, attach, o}
	case gpaDirectionInOutAlternate:
		return []float64{o, attach, 1, attach, o}
	case gpaDirectionSegment:
		return []float64{attach * s, 1 + float64(attach*s)}
	case gpaDirectionSegmentAlternate:
		return []float64{attach * s, (1 - s) + float64(attach*s), attach * s}
	}
	return nil
}

func (a *gpaAttachment) offset(target gpaPath, f gpaPathFrame) float64 {
	drawsOn := target.transitions() && target.transition.kind == gpaTransitionAnimate
	switch {
	case f.kind == gpaMaskTransition && drawsOn:
		return target.origin + float64((a.pos-target.origin)*float64(f.step))/gpaSteps
	case f.kind == gpaMaskAnimation:
		segs := len(a.moving) - 1
		i, e := gpaSpan(float64(f.step)/float64(segs*gpaSteps), segs, target.animation.easing)
		v := a.moving[i] + float64((a.moving[i+1]-a.moving[i])*e)
		if v < 0 || v > 1 {
			v -= math.Floor(v)
		}
		return v
	case f.opacity == 0 && drawsOn:
		return target.origin
	}
	return a.pos
}

func (m gpaMotion) steps() int { return (len(m.frames) - 1) * gpaSteps }

func gpaSpan(t float64, segs int, easing gpaEasing) (int, float64) {
	pos := float64(min(max(t, 0), 1) * float64(segs))
	i := min(int(pos), segs-1)
	return i, easing.at(pos - float64(i))
}

func (m gpaMotion) at(t float64, easing gpaEasing) gpaKeyframe {
	i, f := gpaSpan(t, len(m.frames)-1, easing)
	a, b := m.frames[i], m.frames[i+1]
	dash := make([]float64, len(a.dash))
	for k := range dash {
		dash[k] = a.dash[k] + float64((b.dash[k]-a.dash[k])*f)
	}
	return gpaKeyframe{dash: dash, offset: a.offset + float64((b.offset-a.offset)*f)}
}

func (k gpaKeyframe) intervals() [][2]float64 {
	dash := k.dash
	if len(dash)%2 == 1 {
		dash = append(slices.Clone(dash), dash...)
	}
	period := 0.0
	for _, d := range dash {
		period += d
	}
	if period <= 0 {
		return [][2]float64{{0, 1}}
	}
	var out [][2]float64
	first := int(math.Floor(k.offset/period)) - 1
	last := int(math.Ceil((1+k.offset)/period)) + 1
	for j := first; j <= last; j++ {
		at := float64(float64(j)*period) - k.offset
		for i, d := range dash {
			if i%2 == 0 {
				lo, hi := max(at, 0), min(at+d, 1)
				if hi-lo > gpaIntervalSlop {
					out = append(out, [2]float64{lo, hi})
				}
			}
			at += d
		}
	}
	slices.SortFunc(out, func(a, b [2]float64) int {
		switch {
		case a[0] < b[0]:
			return -1
		case a[0] > b[0]:
			return 1
		}
		return 0
	})
	merged := out[:0]
	for _, iv := range out {
		if n := len(merged); n > 0 && iv[0] <= merged[n-1][1]+gpaIntervalSlop {
			merged[n-1][1] = max(merged[n-1][1], iv[1])
			continue
		}
		merged = append(merged, iv)
	}
	return merged
}

type gpaMaskKind uint8

const (
	gpaMaskFull gpaMaskKind = iota
	gpaMaskTransition
	gpaMaskAnimation
	gpaMaskTween
)

type gpaPathFrame struct {
	opacity float64
	kind    gpaMaskKind
	step    int
	pose    int
}

// IconPlayer is where a stateful icon is in its states: the current
// one, the one it left, when it finished leaving and when it finished
// blending poses, and when each path last entered the states it shows
// in. Times are offsets from any fixed epoch the caller keeps; the
// player reads no clock.
type IconPlayer struct {
	state, previous int
	left, exit      time.Duration
	entered         []time.Duration
	settled         bool
}

// NewIconPlayer returns a player resting in icon's initial state, its
// automatic animations started at now.
func NewIconPlayer(icon *StatefulIcon, now time.Duration) *IconPlayer {
	entered := make([]time.Duration, len(icon.doc.paths))
	for i := range entered {
		entered[i] = now
	}
	return &IconPlayer{state: icon.doc.initial, previous: icon.doc.initial, left: now, exit: now, entered: entered}
}

// State is the player's current state.
func (p *IconPlayer) State() int { return p.state }

// SetState moves the player to state at now, as GTK sequences a state
// change, with poses blended between its two halves: the paths leaving
// go first, each out transition ending as the longest does and a
// leaving path without one showing until then; then the paths in both
// states that change pose blend to their new pose; then the paths
// entering play their in transitions and restart their automatic
// animations. A change during a transition starts from the settled
// previous state.
func (p *IconPlayer) SetState(icon *StatefulIcon, state int, now time.Duration) {
	if state == p.state {
		return
	}
	p.previous, p.state = p.state, state
	p.left = now + icon.leaveSpan(p.previous, state)
	p.exit = p.left + icon.blendSpan(p.previous, state)
	for i, path := range icon.doc.paths {
		if path.shows(state) && !path.shows(p.previous) {
			p.entered[i] = p.exit
		}
	}
}

// Rest puts the player in state at now without a transition: what a
// newly shown icon starts in. Its automatic animations start at now.
func (p *IconPlayer) Rest(state int, now time.Duration) {
	p.state, p.previous, p.left, p.exit = state, state, now, now
	for i := range p.entered {
		p.entered[i] = now
	}
}

// SetSettled sets whether every later frame is the resting one:
// transitions finished, automatic animations at rest - reduced motion.
func (p *IconPlayer) SetSettled(on bool) { p.settled = on }

func (icon *StatefulIcon) leaveSpan(from, to int) time.Duration {
	var span time.Duration
	for _, path := range icon.doc.paths {
		if path.shows(from) && !path.shows(to) && path.transitions() {
			span = max(span, path.transition.delay+path.transition.duration)
		}
	}
	return span
}

func (icon *StatefulIcon) blendSpan(from, to int) time.Duration {
	var span time.Duration
	for _, path := range icon.doc.paths {
		if path.shows(from) && path.shows(to) && path.reposes(from, to) {
			span = max(span, path.pose.tween.delay+path.pose.tween.duration)
		}
	}
	return span
}

func (p *IconPlayer) frame(path gpaPath, i int, now time.Duration) (gpaPathFrame, bool) {
	shown, was := path.shows(p.state), path.shows(p.previous)
	pose := path.poseIn(p.state)
	if p.settled {
		if !shown {
			return gpaPathFrame{}, false
		}
		return path.rest(pose), false
	}
	switch {
	case !shown && !was:
		return gpaPathFrame{}, false
	case !shown:
		f, moving := path.leave(p.left - now)
		f.pose = path.poseIn(p.previous)
		return f, moving
	}
	since := now - p.entered[i]
	if since < 0 {
		return gpaPathFrame{}, true
	}
	f, moving := gpaPathFrame{opacity: 1}, false
	if !was && path.transitions() {
		f, moving = path.enter(since)
	}
	f.pose = pose
	if was && path.reposes(p.previous, p.state) {
		if tf, running := path.tween(now-p.left, pose); running {
			f, moving = tf, true
		}
	}
	if path.animates() {
		if af, running := path.animate(since); running {
			f.kind, f.step = af.kind, af.step
			moving = true
		}
	}
	return f, moving
}

func (tr gpaTransitionSpec) progress(t time.Duration) (float64, bool) {
	switch {
	case t < tr.delay:
		return 0, true
	case t >= tr.delay+tr.duration:
		return 1, false
	}
	return tr.easing.at(float64(t-tr.delay) / float64(tr.duration)), true
}

func (p gpaPath) enter(t time.Duration) (gpaPathFrame, bool) {
	v, moving := p.transition.progress(t)
	if !moving {
		return gpaPathFrame{opacity: 1}, false
	}
	return p.transitionFrame(v), true
}

func (p gpaPath) leave(remaining time.Duration) (gpaPathFrame, bool) {
	tr := p.transition
	switch {
	case remaining <= 0:
		return gpaPathFrame{}, false
	case !p.transitions() || remaining > tr.delay+tr.duration:
		return gpaPathFrame{opacity: 1}, true
	case remaining <= tr.delay:
		return gpaPathFrame{}, true
	}
	return p.transitionFrame(1 - tr.easing.at(float64(tr.delay+tr.duration-remaining)/float64(tr.duration))), true
}

func (p gpaPath) transitionFrame(v float64) gpaPathFrame {
	switch p.transition.kind {
	case gpaTransitionFade:
		return gpaPathFrame{opacity: v}
	case gpaTransitionAnimate, gpaTransitionMorph:
		return gpaPathFrame{opacity: 1, kind: gpaMaskTransition, step: int(math.Round(v * gpaSteps))}
	}
	return gpaPathFrame{opacity: 1}
}

func (p gpaPath) reposes(from, to int) bool {
	return p.posing() && p.poseIn(from) != p.poseIn(to)
}

func (p gpaPath) tween(t time.Duration, to int) (gpaPathFrame, bool) {
	v, moving := p.pose.tween.progress(t)
	step := int(math.Round(v * gpaSteps))
	if to == 0 {
		step = gpaSteps - step
	}
	return gpaPathFrame{opacity: 1, kind: gpaMaskTween, step: step, pose: to}, moving
}

func (p gpaPath) rest(pose int) gpaPathFrame {
	f := gpaPathFrame{opacity: 1, pose: pose}
	if p.animates() && p.animation.direction.chases() {
		f.kind = gpaMaskAnimation
	}
	return f
}

func (d gpaDirection) chases() bool {
	return d == gpaDirectionSegment || d == gpaDirectionSegmentAlternate
}

func (p gpaPath) animate(t time.Duration) (gpaPathFrame, bool) {
	a := p.animation
	if float64(t) >= float64(a.duration)*a.repeat {
		return gpaPathFrame{opacity: 1}, false
	}
	m := p.motion()
	cycle := time.Duration(float64(a.duration) * m.cycles)
	u := float64(t%cycle) / float64(cycle)
	return gpaPathFrame{opacity: 1, kind: gpaMaskAnimation, step: int(math.Round(u * float64(m.steps())))}, true
}
