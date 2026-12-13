package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/anim"

	"github.com/stubbedev/lys/shell/internal/apptest"
)

func TestHeadlessStoppedMotionLeavesNoReducedMotionBehind(t *testing.T) {
	a := apptest.Run(t)
	if apptest.On(a, func() bool { return a.Motion() == anim.MotionReduced }) {
		t.Fatal("the toolkit's motion is reduced before the bar follows a config")
	}
	reduced := config.Defaults()
	reduced.Animations.ReducedMotion = true
	stop := apptest.On(a, func() func() { return followMotion(a, reduced, nil) })
	if !apptest.On(a, func() bool { return a.Motion() == anim.MotionReduced }) {
		t.Error("a reduced-motion config leaves the toolkit's motion full while the bar follows it")
	}
	apptest.On(a, func() bool { stop(); return true })
	if apptest.On(a, func() bool { return a.Motion() == anim.MotionReduced }) {
		t.Error("the toolkit's motion stays reduced after the bar stops following its config")
	}
}
