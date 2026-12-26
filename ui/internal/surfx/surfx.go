// Package surfx is the surface-animation coordinator: one state
// machine every transient surface (menus, tooltips, toasts, dropdown
// lists, dialogs, layer overlays) drives its enter and exit tweens
// through, instead of one ad-hoc implementation per surface kind.
//
// The core idea is that dismissal is a state, not a syscall. A
// surface's teardown splits in two:
//
//   - Dismiss flips the logical state: the surface's input region goes
//     empty (clicks "through" the dying surface land beneath, the
//     GTK/fuzzel behavior), the app's OnClosed callback fires exactly
//     once, and — for a compositor-dismissed popup — the seat grab has
//     already dropped with popup_done. The surface stays mapped.
//   - The exit tween paints the way out; only when it lands does the
//     driver's Destroy run, which is the real wayland teardown.
//
// Double dismissal is a no-op: Dismiss returns false on every call
// after the first, so another outside click mid-exit cannot re-enter
// the machine, re-seal input, or re-fire callbacks.
//
// wlroots popup lifetime rules shaped the ordering: a grabbed popup
// whose grab dropped while mapped is legal (that is exactly the
// outside-click case — the compositor ends the grab before sending
// popup_done, and the surface stays mapped for the exit tween), while
// the client cannot drop the grab itself without destroying the popup
// role object, which unmaps the surface. Destroying mid-grab is
// therefore the one thing Dismiss defers: the grab lives until Destroy
// at tween end — or dies on the first outside press, which the empty
// input region turns into a popup_done that Dismiss absorbs as a
// no-op. That ordering is what makes an exit tween on a grabbed popup
// wire-legal.
package surfx

import (
	"sync"
	"time"

	"github.com/stubbedev/lys/ui/anim"
)

// Kind selects a surface's animation profile. The zero value is the
// menu/popover profile, the default for xdg popups.
type Kind uint8

// Surface kinds. KindMenu is the zero value — the popover default.
// KindStill is a surface that plays its own enter and exit, or none:
// it never tweens, whatever the settings.
const (
	KindMenu Kind = iota
	KindTooltip
	KindToast
	KindDialog
	KindOverlay
	KindStill
)

// Spec is one motion's shape: a tween's duration and curve, or a
// physics spring (Spring set), which runs until it settles and may
// overshoot the rest state - the surface swells past its size and
// settles back - and what the surface does along it, a fade by
// default.
type Spec struct {
	Duration time.Duration
	Easing   anim.Easing
	Spring   *anim.SpringParams
	Visual   anim.Visual
}

// revealPrecision is a reveal spring's settle precision: a reveal is a
// 0-to-1 fraction, so a thousandth.
const revealPrecision = 0.001

// Rise runs a rising motion owned by o from start to rest (1), calling
// fn with every frame's reveal: the spec's spring when it has one - from
// wherever start is, overshoot included, until it settles - else its
// tween over the rest of the way. A spec that does not move lands 1 at
// once.
func Rise(o anim.Owner, spec Spec, start float64, fn func(reveal float64)) anim.Cancel {
	if spec.Spring != nil {
		s := anim.NewSpring(o, *spec.Spring, []float64{start}, func(pos []float64) { fn(pos[0]) })
		s.SetPrecision(revealPrecision)
		s.SetTarget(1)
		return anim.Cancel(s.Stop)
	}
	return spec.play(o, func(p float64) { fn(start + float64((1-start)*p)) })
}

func (s Spec) play(o anim.Owner, fn func(p float64)) anim.Cancel {
	tween := anim.Animate(s.Duration, fn)
	if s.Easing != nil {
		tween.Easing(s.Easing)
	}
	return anim.Play(o, tween)
}

// Style is a kind's enter and exit motion, each with its own visual.
// From is the reveal the enter starts at: 0 paints nothing on the
// first frame, above it the first frame already shows the surface.
type Style struct {
	Enter, Exit Spec
	From        float64
}

func (s Spec) moves() bool { return s.Spring != nil || s.Duration > 0 }

// Moves reports whether the style plays anything, on the way in or out.
func (s Style) Moves() bool { return s.Enter.moves() || s.Exit.moves() }

// easingSamples is how many points of an easing curve Reach reads for
// its extremes.
const easingSamples = 64

// Reach is what the style draws a surface with: its enter and exit
// visuals, and the furthest past rest (reveal 1) it carries the
// surface - a spring's overshoot, or a tween's easing leaving [0, 1],
// from the reveal the enter starts at - so the surface can reserve
// room for every frame.
func (s Style) Reach() (visuals [2]anim.Visual, peak float64) {
	peak = 1
	switch {
	case s.Enter.Spring != nil:
		peak = 1 + float64((1-s.From)*s.Enter.Spring.Overshoot())
	case s.Enter.Easing != nil:
		high, _ := easingRange(s.Enter.Easing)
		peak = max(peak, s.From+float64((1-s.From)*high))
	}
	if s.Exit.Easing != nil {
		_, low := easingRange(s.Exit.Easing)
		peak = max(peak, float64(peak*(1-low)))
	}
	return [2]anim.Visual{s.Enter.Visual, s.Exit.Visual}, peak
}

// easingRange is the highest and lowest value curve takes over [0, 1].
func easingRange(curve anim.Easing) (high, low float64) {
	high, low = 1, 0
	for i := range easingSamples + 1 {
		v := curve(float64(i) / easingSamples)
		high, low = max(high, v), min(low, v)
	}
	return high, low
}

// Defaults are the profiles of the kinds that move unless the app says
// otherwise: toasts morph out of their anchor on a bouncy spring, dialogs
// and overlays (launchers, panel reveals) on a smooth one; tooltips stay a
// quick, quiet fade. Every exit is a short emphasized-accelerate tween
// back into the anchor. Menus and popovers have none: they open and close
// at once until the app styles them.
var Defaults = map[Kind]Style{
	KindTooltip: {
		Enter: Spec{Duration: anim.DurationShort * 3 / 4, Easing: anim.EmphasizedDecelerate},
		Exit:  Spec{Duration: anim.DurationShort / 2, Easing: anim.EmphasizedAccelerate},
	},
	KindToast: {
		Enter: Spec{Spring: &anim.SpringBouncy, Visual: anim.VisualGrow},
		Exit:  Spec{Duration: anim.DurationMedium, Easing: anim.EmphasizedAccelerate, Visual: anim.VisualGrow},
	},
	KindDialog: {
		Enter: Spec{Spring: &anim.SpringSmooth, Visual: anim.VisualGrow},
		Exit:  Spec{Duration: anim.DurationShort, Easing: anim.EmphasizedAccelerate, Visual: anim.VisualGrow},
	},
	KindOverlay: {
		Enter: Spec{Spring: &anim.SpringSmooth, Visual: anim.VisualGrow},
		Exit:  Spec{Duration: anim.DurationMedium, Easing: anim.EmphasizedAccelerate, Visual: anim.VisualGrow},
	},
}

// reducedMotion is the profile every default degrades to under a motion
// that does not travel: a short fade, no movement.
var reducedMotion = Style{
	Enter: Spec{Duration: anim.DurationShort * 3 / 4, Easing: anim.Linear},
	Exit:  Spec{Duration: anim.DurationShort / 2, Easing: anim.Linear},
}

// Profile is one application's surface motion: the kinds it styled
// itself and whether the default surface animations run. The zero
// Profile styles nothing and runs the defaults. It is safe from any
// goroutine, since coordinators plan on whichever loop ticks their
// clock.
type Profile struct {
	mu        sync.Mutex
	overrides map[Kind]Style
	still     bool
}

// SetStyle gives kind k the app's own profile in place of the
// default; apps tune curves, springs and durations here instead of
// forking the state machine. The app's profile holds whatever
// SetEnabled says, and one that moves neither way opens and closes
// the kind at once.
func (p *Profile) SetStyle(k Kind, s Style) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.overrides == nil {
		p.overrides = make(map[Kind]Style)
	}
	p.overrides[k] = s
}

// SetEnabled turns the default surface animations on or off — the API
// toggle beside LYS_UI_NO_ANIM; a kind the app styled through SetStyle
// keeps its own profile. Disabled animations collapse the durations to
// zero; the state machine still runs, so dismissal, sealing,
// callbacks, and destroy all behave identically.
func (p *Profile) SetEnabled(on bool) {
	p.mu.Lock()
	p.still = !on
	p.mu.Unlock()
}

// Plan resolves a kind's effective profile under motion m. KindStill
// and a motion that does not fade collapse it to zero-duration tweens,
// which deliver their end state once at launch, so the state machine's
// shape is identical either way; so does SetEnabled(false) for a kind
// the app did not style, and one of those without a default never
// moves. A motion that does not travel degrades a
// default profile to a short fade with no movement, and an app's
// profile to a fade over its own durations.
func (p *Profile) Plan(k Kind, m anim.Motion) Style {
	if k == KindStill || !m.Fades() {
		return Style{}
	}
	p.mu.Lock()
	own, styled := p.overrides[k]
	still := p.still
	p.mu.Unlock()
	def, moves := Defaults[k]
	reduced := !m.Travels()
	switch {
	case styled && reduced:
		own.Enter.Visual, own.Exit.Visual = anim.VisualFade, anim.VisualFade
		return own
	case styled:
		return own
	case still || !moves:
		return Style{}
	case reduced:
		return reducedMotion
	}
	return def
}

// Driver is the surface-side half the coordinator drives. The surface
// wrapper (popup.Popup, a hostWindow) implements it; the coordinator
// never touches wire objects itself.
type Driver interface {
	// ApplyVisual applies the reveal fraction, 0 hidden through 1 at
	// rest - a spring enter may overshoot past 1 before it settles -
	// drawn as visual says: a fade, a growth out of the anchor, or a
	// lift.
	ApplyVisual(reveal float64, visual anim.Visual)
	// MarkFrame schedules a repaint of the current visual and wakes the
	// surface's loop if it is parked. Called once per tween frame.
	MarkFrame()
	// SealInput kills the surface's input: an empty input region,
	// committed, so clicks during the exit land beneath. Called once,
	// at Dismiss, before the first exit frame.
	SealInput()
	// Destroy is the real wayland teardown. Called exactly once, when
	// the exit tween lands — or immediately by Teardown.
	Destroy()
}

// phase is the coordinator's position in the enter/exit arc.
type phase uint8

const (
	phaseIdle phase = iota // before Enter
	phaseOpen              // at rest (Enter done or never wanted)
	phaseExit              // tween in flight
	phaseGone              // destroyed
)

// Coordinator is the dismissal state machine for one surface. Embed or
// hold it; the surface keeps its own wire objects behind the Driver.
// All methods are safe from any goroutine: tween callbacks land on
// whichever loop ticked the animation clock, while Dismiss usually
// comes from an input path.
type Coordinator struct {
	owner   anim.Owner
	profile *Profile
	kind    Kind
	drv     Driver
	motion  func() anim.Motion

	mp     sync.Mutex
	ph     phase
	reveal float64

	// destroyed guards the exactly-once Destroy (and, with fire()'s
	// nil-ing of onDismissed, the exactly-once callback). Touched only
	// under mp.
	destroyed bool

	cancelEnter anim.Cancel
	cancelExit  anim.Cancel
	onDismissed func()
	// visual is the running direction's, applied with every frame.
	visual anim.Visual
}

// NewCoordinator builds the machine for one surface of kind k, whose
// tweens o owns and whose motion p plans under the motion that motion
// reports, consulted at every launch so a live theme or motion change
// applies to the next tween.
func NewCoordinator(o anim.Owner, p *Profile, k Kind, drv Driver, motion func() anim.Motion) *Coordinator {
	if motion == nil {
		panic("surfx: NewCoordinator: nil motion")
	}
	return &Coordinator{owner: o, profile: p, kind: k, drv: drv, motion: motion}
}

// SetOnDismissed registers the exactly-once dismissal callback. It
// fires inside the first Dismiss (the logical close), and from
// Teardown when teardown beats any dismissal — a surface interrupted
// mid-flight still tells its app it went away, once.
func (c *Coordinator) SetOnDismissed(f func()) {
	c.mp.Lock()
	c.onDismissed = f
	c.mp.Unlock()
}

// Dismissed reports whether the logical close happened.
func (c *Coordinator) Dismissed() bool {
	c.mp.Lock()
	defer c.mp.Unlock()
	return c.ph >= phaseExit
}

// Destroyed reports whether the wire teardown happened.
func (c *Coordinator) Destroyed() bool {
	c.mp.Lock()
	defer c.mp.Unlock()
	return c.destroyed
}

// Reveal returns the current visual fraction for a paint pass.
func (c *Coordinator) Reveal() float64 {
	c.mp.Lock()
	defer c.mp.Unlock()
	return c.reveal
}

// Visual returns the current frame: the reveal fraction and the
// running direction's visual, for a driver building its view after
// frames ran.
func (c *Coordinator) Visual() (reveal float64, visual anim.Visual) {
	c.mp.Lock()
	defer c.mp.Unlock()
	return c.reveal, c.visual
}

// Enter starts the enter tween: the first frame sits at the style's
// From, progress 0 for the defaults (applied synchronously, so a
// surface's very first paint is hidden or offset — never a flash of the
// final frame), the tween then raises the reveal to rest. Idempotent; a surface that skips Enter opens at
// rest.
//
// Locking note: the launch happens OUTSIDE c.mp. A zero-duration tween
// (reduced motion) fires its callback synchronously inside Play, and
// that callback takes the lock — launching under the lock would
// self-deadlock. The phase flip stays inside so concurrent Enters stay
// single-shot.
func (c *Coordinator) Enter() {
	c.mp.Lock()
	if c.destroyed || c.ph != phaseIdle {
		c.mp.Unlock()
		return
	}
	c.ph = phaseOpen
	st := c.profile.Plan(c.kind, c.motion())
	c.visual = st.Enter.Visual
	c.reveal = st.From
	c.mp.Unlock()
	// The first frame applies synchronously at the style's From,
	// whatever the duration, so the driver's very first paint is the
	// hidden/offset one (or, for a From above 0, an already readable
	// one) — never a flash of the finished surface. (A zero duration
	// then lands 1 inside rise, on the same call stack.)
	c.drv.ApplyVisual(st.From, st.Enter.Visual)
	cancel := c.rise(st.Enter, st.From)
	c.mp.Lock()
	if c.ph == phaseOpen && !c.destroyed {
		c.cancelEnter = cancel
	}
	c.mp.Unlock()
}

// Dismiss flips the logical state and starts the exit tween from the
// current reveal. Returns false when the surface is already dismissed
// or gone — the double-dismiss no-op the outside-click path relies on.
// Like Enter, the launch runs outside the lock (see there).
func (c *Coordinator) Dismiss() bool {
	c.mp.Lock()
	if c.destroyed || c.ph >= phaseExit {
		c.mp.Unlock()
		return false
	}
	c.ph = phaseExit
	start := c.reveal
	if c.cancelEnter != nil {
		c.cancelEnter()
		c.cancelEnter = nil
	}
	st := c.profile.Plan(c.kind, c.motion())
	c.visual = st.Exit.Visual
	c.mp.Unlock()
	// Input dies before the first exit frame: the seal is the whole
	// click-through guarantee, and for a still-held client-side grab it
	// also turns the next outside press into a popup_done that Dismiss
	// absorbs as its no-op second call.
	c.drv.SealInput()
	cancel := c.fall(st.Exit, start)
	c.mp.Lock()
	if !c.destroyed {
		c.cancelExit = cancel
	}
	c.mp.Unlock()
	c.fire()
	return true
}

// rise launches the enter: reveal runs from start to 1, a spring from
// wherever it is, through any overshoot, until it settles. A zero
// duration (instant motion) lands 1 synchronously inside this call.
func (c *Coordinator) rise(spec Spec, start float64) anim.Cancel {
	return Rise(c.owner, spec, start, func(reveal float64) { c.show(reveal) })
}

// fall launches the exit: reveal runs from start down to 0, so an exit
// interrupting an enter reverses from the current state. A zero
// duration lands 0, and with it Destroy, synchronously inside this call.
func (c *Coordinator) fall(spec Spec, start float64) anim.Cancel {
	return spec.play(c.owner, func(p float64) {
		if c.show(start*(1-p)) && p >= 1 {
			c.finishExit()
		}
	})
}

// show applies one frame's reveal and marks it for paint; false when
// teardown won the race against the frame and the driver is gone, so
// it must not be touched again.
func (c *Coordinator) show(reveal float64) bool {
	c.mp.Lock()
	if c.destroyed {
		c.mp.Unlock()
		return false
	}
	c.reveal = reveal
	visual := c.visual
	c.mp.Unlock()
	c.drv.ApplyVisual(reveal, visual)
	c.drv.MarkFrame()
	return true
}

// finishExit runs when the exit tween landed: the last frame has been
// marked for paint, so the wire teardown follows. Exactly once.
func (c *Coordinator) finishExit() {
	c.mp.Lock()
	if c.destroyed {
		c.mp.Unlock()
		return
	}
	c.destroyed = true
	c.ph = phaseGone
	c.cancelExit = nil
	drv := c.drv
	c.mp.Unlock()
	drv.Destroy()
}

// Teardown cancels any tween, fires the dismissal callback if it never
// fired, and destroys the surface if it is not destroyed. This is the
// error-path and surface-teardown entry (the old Close): no leak, no
// zombie, exactly-once everywhere — and idempotent.
func (c *Coordinator) Teardown() {
	c.mp.Lock()
	first := !c.destroyed
	c.destroyed = true
	c.ph = phaseGone
	if c.cancelEnter != nil {
		c.cancelEnter()
		c.cancelEnter = nil
	}
	if c.cancelExit != nil {
		c.cancelExit()
		c.cancelExit = nil
	}
	drv := c.drv
	c.mp.Unlock()
	c.fire()
	if first {
		drv.Destroy()
	}
}

// fire runs OnDismissed at most once per coordinator.
func (c *Coordinator) fire() {
	c.mp.Lock()
	f := c.onDismissed
	c.onDismissed = nil
	c.mp.Unlock()
	if f != nil {
		f()
	}
}
