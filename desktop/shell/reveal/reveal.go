// Package reveal plays the [animations] config on lys-ui revealers and
// popovers: the transition style and duration each transient surface
// resolves for entering or exiting (the per-surface, global, base cascade).
package reveal

import (
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// FadeFrom is the opacity an opening surface fades in from: its first
// frame is already readable rather than nearly transparent.
const FadeFrom = 0.4

// Transition is the revealer transition for a config animation style.
func Transition(t config.AnimationType) widget.RevealTransition {
	switch t {
	case config.AnimationNone:
		return widget.RevealNone
	case config.AnimationSlideUp:
		return widget.RevealSlideUp
	case config.AnimationSlideDown:
		return widget.RevealSlideDown
	case config.AnimationSlideLeft:
		return widget.RevealSlideLeft
	case config.AnimationSlideRight:
		return widget.RevealSlideRight
	case config.AnimationSwingUp:
		return widget.RevealSwingUp
	case config.AnimationSwingDown:
		return widget.RevealSwingDown
	case config.AnimationSwingLeft:
		return widget.RevealSwingLeft
	case config.AnimationSwingRight:
		return widget.RevealSwingRight
	case config.AnimationBounce:
		return widget.RevealBounce
	case config.AnimationGenie:
		return widget.RevealGenie
	case config.AnimationZoom:
		return widget.RevealZoom
	case config.AnimationRotate:
		return widget.RevealRotate
	case config.AnimationFlip:
		return widget.RevealFlip
	case config.AnimationLift:
		return widget.RevealLift
	}
	return widget.RevealFade
}

// Arm sets r up for surface s animating in direction d: the resolved
// transition and duration, disabled animations snapping, with both of
// s's transitions reserved.
func Arm(r *widget.Revealer, anims config.AnimationsConfig, s config.AnimSurface, d config.AnimDirection) {
	Reserve(r, anims, s)
	r.SetTransition(Transition(anims.TransitionFor(s, d)))
	r.SetDuration(duration(anims, s, d))
}

func duration(anims config.AnimationsConfig, s config.AnimSurface, d config.AnimDirection) time.Duration {
	return time.Duration(anims.DurationFor(s, d)) * time.Millisecond
}

// Reserve tells r both transitions surface s plays, entering and
// exiting, so the surface around r reserves room for either before it
// starts.
func Reserve(r *widget.Revealer, anims config.AnimationsConfig, s config.AnimSurface) {
	r.ReserveTransitions(Transition(anims.TransitionFor(s, config.Entering)), Transition(anims.TransitionFor(s, config.Exiting)))
}

// Show arms r for entering s and reveals it.
func Show(r *widget.Revealer, anims config.AnimationsConfig, s config.AnimSurface) {
	Arm(r, anims, s, config.Entering)
	r.SetRevealed(true)
}

// Hide arms r for exiting s and hides it; done runs once the exit has
// played (at once when animations are off or nothing shows), unless a
// Show interrupts it first.
func Hide(r *widget.Revealer, anims config.AnimationsConfig, s config.AnimSurface, done func()) {
	if !r.Revealed() && r.Progress() == 0 {
		r.SetOnTransitionDone(nil)
		if done != nil {
			done()
		}
		return
	}
	Arm(r, anims, s, config.Exiting)
	r.SetOnTransitionDone(func(revealed bool) {
		r.SetOnTransitionDone(nil)
		if !revealed && done != nil {
			done()
		}
	})
	r.SetRevealed(false)
}

// PopoverMotion is animations.menu as lys-ui's popover motion: each
// direction's duration, none for a `none` transition, and its visual.
func PopoverMotion(anims config.AnimationsConfig) app.PopoverMotion {
	direction := func(d config.AnimDirection) (time.Duration, anim.Visual) {
		t := anims.TransitionFor(config.AnimMenu, d)
		if t == config.AnimationNone {
			return 0, anim.VisualFade
		}
		return duration(anims, config.AnimMenu, d), popoverVisual(t)
	}
	var m app.PopoverMotion
	m.Enter, m.EnterVisual = direction(config.Entering)
	m.Exit, m.ExitVisual = direction(config.Exiting)
	return m
}

// popoverVisual is how a popover draws a moving transition: a fade
// fades, a lift lifts, and every other transition grows out of the
// anchor and back into it.
func popoverVisual(t config.AnimationType) anim.Visual {
	switch t {
	case config.AnimationFade:
		return anim.VisualFade
	case config.AnimationLift:
		return anim.VisualLift
	}
	return anim.VisualGrow
}

// GenieEdge is the edge a genie collapses toward for a surface anchored
// at the top (the popup position's rule: top positions collapse up,
// everything else down).
func GenieEdge(top bool) widget.Edge {
	if top {
		return widget.EdgeTop
	}
	return widget.EdgeBottom
}
