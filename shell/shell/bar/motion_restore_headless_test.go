package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/ui/anim"
)

func TestHeadlessStoppedMotionLeavesNoReducedMotionBehind(t *testing.T) {
	a := apptest.Run(t)
	if apptest.On(a, func() bool { return a.Motion() == anim.MotionReduced }) {
		t.Fatal("the toolkit's motion is reduced before the bar follows a config")
	}
	reduced := config.Defaults()
	reduced.Animations.ReducedMotion = true
	stop := apptest.On(a, func() func() { return followMotion(a, reduced, nil, wmclient.New("")) })
	if !apptest.On(a, func() bool { return a.Motion() == anim.MotionReduced }) {
		t.Error("a reduced-motion config leaves the toolkit's motion full while the bar follows it")
	}
	apptest.On(a, func() bool { stop(); return true })
	if apptest.On(a, func() bool { return a.Motion() == anim.MotionReduced }) {
		t.Error("the toolkit's motion stays reduced after the bar stops following its config")
	}
}
