package bar

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

func hostOnClock(t testing.TB, ctx ModuleContext, root widget.Widget) *anim.Clock {
	t.Helper()
	clock := anim.NewClock(time.Now)
	unhost := onLoopOf(ctx, func() func() { return widget.Host(root, clock) })
	t.Cleanup(func() { doOnLoopOf(ctx, unhost) })
	return clock
}

func hostStill(t testing.TB, ctx ModuleContext, root widget.Widget) {
	t.Helper()
	hostOnClock(t, ctx, root).SetMotion(anim.MotionNone)
}
