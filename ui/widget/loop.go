package widget

import (
	"time"

	"github.com/stubbedev/lys/ui/anim"
)

// loop is a repeating linear phase that runs only while on and on
// screen - the indeterminate motion Spinner and a pulsing ProgressBar
// share. Turning it on takes effect once the owner is on screen; going
// off screen stops it and coming back resumes; turning it off freezes
// the phase where it was. A stopped or hidden
// loop schedules no wake, so an idle app with a parked indicator costs
// nothing.
type loop struct {
	period time.Duration
	owner  Widget
	on     bool
	cancel anim.Cancel
	// step receives each frame's phase in [0, 1).
	step func(phase float64)
}

// set turns the loop on or off.
func (l *loop) set(on bool) {
	if on == l.on {
		return
	}
	l.on = on
	if !on {
		l.stop()
		return
	}
	l.sync()
}

// sync starts or stops the loop as its owner comes on or goes off the
// screen: a change of neither never restarts a cycle. Its owner's
// Arrange and resumeSeen call it.
func (l *loop) sync() {
	switch {
	case !onScreen(l.owner):
		l.park()
	case l.on && l.cancel == nil:
		l.start()
	}
}

func (l *loop) park() {
	l.stop()
	if l.on {
		nodeOf(l.owner).parkUnseen()
	}
}

// start runs the phase from 0 until the loop stops or goes off screen;
// it runs only on screen, so on a clock.
// Under reduced motion it parks at phase 0.
func (l *loop) start() {
	if l.cancel != nil {
		l.cancel()
	}
	if !anim.MotionOf(nodeOf(l.owner)).Travels() {
		l.cancel = nil
		l.step(0)
		return
	}
	started := nodeOf(l.owner).AnimationClock().Now()
	l.cancel = anim.Drive(nodeOf(l.owner), func(now time.Time) bool {
		if !onScreen(l.owner) {
			l.cancel = nil
			nodeOf(l.owner).parkUnseen()
			return false
		}
		l.step(float64(now.Sub(started)%l.period) / float64(l.period))
		return true
	})
}

// stop cancels the running cycle.
func (l *loop) stop() {
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
}
