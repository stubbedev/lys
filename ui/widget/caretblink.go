package widget

import (
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// The caret blinks as GTK's does: on for half of a gtk-cursor-blink-time
// cycle, off for the other half, restarting solid on every edit, caret
// move and focus gain, and staying solid once the field has sat idle
// for gtk-cursor-blink-timeout. It fades between the two over the end of
// each half, in a few steps whatever the output's refresh.
const (
	caretBlinkTime    = 1200 * time.Millisecond
	caretBlinkTimeout = 10 * time.Second
	caretFadeStep     = 30 * time.Millisecond
	caretFadeSteps    = 5
)

// caretStrength is the share of the text's colour a caret takes that no
// caret-color colors, so it stands back from the text beside it.
const caretStrength = 0.8

// CaretBlinker is a focusable widget whose caret blinks, the toolkit's
// or a custom canvas's. The router restarts it on every input the
// focused widget takes and as focus arrives, and stops it as focus
// leaves.
type CaretBlinker interface {
	RestartBlink()
	StopBlink()
}

const (
	caretBlinkHalf  = caretBlinkTime / 2
	caretBlinkHold  = caretBlinkHalf - (caretFadeSteps-1)*caretFadeStep
	caretBlinkFlips = int((caretBlinkTimeout - 1) / caretBlinkHalf)
)

// CaretBlink is a caret's blink phase and the one timer moving it.
type CaretBlink struct {
	owner anim.Owner
	// faded is how many of caretFadeSteps the caret has faded: none while
	// solid, all of them in its off phase.
	faded int
	dirty func()
	flip  anim.Timer
	// flips is the half cycles run since the restart.
	flips int
}

// Bind sets the widget whose caret blinks, which owns the blink, and the
// repaint that damages the caret on each step; a field binds them once,
// at construction.
func (b *CaretBlink) Bind(owner anim.Owner, repaint func()) {
	b.owner, b.dirty = owner, repaint
	b.flip.Bind(owner, b.step)
}

// Hidden reports whether the caret is in its off phase.
func (b *CaretBlink) Hidden() bool { return b.faded == caretFadeSteps }

// Ink is the color to paint a caret of color c in now: c while it is
// solid, less of it as it fades, none in its off phase.
func (b *CaretBlink) Ink(c render.Color) render.Color {
	return scaleAlpha(c, 1-float64(b.faded)/caretFadeSteps)
}

// Restart shows the caret solid and runs the blink: every half cycle until
// the timeout, the phase flips and the bound repaint damages the caret. Typing
// only moves the next flip, so a keystroke launches nothing. Reduced motion
// keeps the caret solid, read as the blink restarts and again at every step,
// since a field focused before its tree is hosted has no clock to ask yet.
func (b *CaretBlink) Restart() {
	if !b.travels() {
		b.Stop()
		return
	}
	b.solid()
	b.flips = 0
	b.flip.Restart(caretBlinkHold)
}

func (b *CaretBlink) travels() bool { return anim.MotionOf(b.owner).Travels() }

func (b *CaretBlink) step() {
	if !b.travels() {
		b.solid()
		return
	}
	if b.flips%2 == 0 {
		b.faded++
	} else {
		b.faded--
	}
	b.dirty()
	if b.faded != 0 && !b.Hidden() {
		b.flip.Restart(caretFadeStep)
		return
	}
	b.flips++
	if b.flips >= caretBlinkFlips {
		b.solid()
		return
	}
	b.flip.Restart(caretBlinkHold)
}

func (b *CaretBlink) solid() {
	if b.faded != 0 {
		b.faded = 0
		b.dirty()
	}
}

// Stop ends the blink with the caret solid.
func (b *CaretBlink) Stop() {
	b.flip.Stop()
	b.solid()
}

// caretExtents is the caret's vertical span on a line drawn at
// baseline: the font's ascent above it and descent below, GTK's
// cursor height.
func caretExtents(sh *render.ShapedText, baseline int) (y, h int) {
	asc := int(sh.Ascent() + 0.5)
	return baseline - asc, asc + int(sh.Descent()+0.5)
}

// caretColor is a caret's color beside text of color text: v's
// caret-color, or for auto the text's own, softened.
func caretColor(v *style.Values, text render.Color) render.Color {
	if v.Has(style.PropCaretColor) && v.CaretColor != 0 {
		return v.CaretColor
	}
	return scaleAlpha(text, caretStrength)
}
