package bar

import (
	"time"

	"github.com/stubbedev/lys/desktop/shell/barview"
)

// cwsBlinkInterval is the urgent pulse half-period.
const cwsBlinkInterval = 500 * time.Millisecond

// urgentBlink pulses a workspace strip's urgent marks every
// cwsBlinkInterval while the strip shows something urgent and the
// session is neither idle nor locked. Held, by no urgency or by such a
// pause, it keeps no timer and shows the marks on; leaving the pause
// pulses again from there.
type urgentBlink struct {
	strip *barview.WorkspaceStrip
	hub   *pollHub
	// every is the loop's timer, invoke the way onto the loop.
	every  func(time.Duration, func()) func()
	invoke func(func())
	// urgent is the strip showing something urgent; stop ends the
	// running timer, nil with none; on is the phase shown.
	urgent  bool
	stop    func()
	on      bool
	unwatch func()
}

// newUrgentBlink is strip's pulse on every's timers, held until set,
// following hub's pauses through invoke; a nil hub never pauses.
func newUrgentBlink(strip *barview.WorkspaceStrip, hub *pollHub, every func(time.Duration, func()) func(), invoke func(func())) *urgentBlink {
	if hub == nil {
		hub = newPollHub()
	}
	b := &urgentBlink{strip: strip, hub: hub, every: every, invoke: invoke, on: true}
	b.unwatch = hub.watch(b)
	return b
}

// loopEvery is ctx's loop timer; a headless context has none, its pulse
// turned by tick alone.
func loopEvery(ctx ModuleContext) func(time.Duration, func()) func() {
	if ctx.App == nil {
		return func(time.Duration, func()) func() { return func() {} }
	}
	return ctx.App.Every
}

// set says whether the strip shows something urgent.
func (b *urgentBlink) set(urgent bool) {
	b.urgent = urgent
	b.sync()
}

// sync runs the timer exactly while the pulse is wanted.
func (b *urgentBlink) sync() {
	run := b.urgent && !b.hub.paused(pauseIdleOrLocked)
	if run == (b.stop != nil) {
		return
	}
	if run {
		b.stop = b.every(cwsBlinkInterval, b.tick)
		return
	}
	b.stop()
	b.stop = nil
	b.show(true)
}

// tick turns the pulse to its other phase.
func (b *urgentBlink) tick() { b.show(!b.on) }

func (b *urgentBlink) show(on bool) {
	b.on = on
	b.strip.SetUrgentPhase(on)
}

// refreshStale is the hub's word that the session went idle or locked,
// or came back: off the loop, so the timer follows on it.
func (b *urgentBlink) refreshStale() { b.invoke(b.sync) }

// close stops the timer and the hub's word for good.
func (b *urgentBlink) close() {
	b.unwatch()
	b.set(false)
}
