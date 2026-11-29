package viewer

import (
	"runtime"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

// applyBudget bounds what applying a config change costs the loop once
// its bundle compiled off it: installing the parsed stylesheets, no
// parse.
const applyBudget = 400

func TestAConfigChangeAppliesABundleCompiledOffTheLoop(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	theme := apptheme.New(config.Defaults())
	t.Cleanup(func() { widget.SetTheme(nil) })
	var deliver func(old, next *config.Config)
	var onLoop []func()
	stopped := false
	stop := theme.Follow(func(fn func(old, next *config.Config)) func() {
		deliver = fn
		return func() { stopped = true }
	}, func(fn func()) { onLoop = append(onLoop, fn) })
	next := config.Defaults()
	next.Styling.Palette.Primary, _ = config.ParseHexColor("#ff8800")
	deliver(config.Defaults(), next)
	if len(onLoop) != 1 {
		t.Fatalf("a config change queued %d functions on the loop, want 1", len(onLoop))
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	onLoop[0]()
	runtime.ReadMemStats(&after)
	if got := after.Mallocs - before.Mallocs; testbuild.AllocBudgetsHold && got > applyBudget {
		t.Errorf("applying the config change allocated %d times on the loop, budget %d: its bundle compiled there", got, applyBudget)
	}
	if got := widget.Current().Accent; got != render.RGB(0xff, 0x88, 0x00) {
		t.Errorf("the widgets' accent is %v after the change, want #ff8800", got)
	}
	stop()
	if !stopped {
		t.Error("stopping the follow left the subscription")
	}
}
