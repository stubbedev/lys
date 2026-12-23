package viewer

import (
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
	started := config.Defaults()
	theme := apptheme.New(started)
	t.Cleanup(func() { widget.SetTheme(nil) })
	var deliver func(*config.Config)
	var onLoop []func()
	stopped := false
	stop := theme.Follow(func(seen *config.Config, fn func(*config.Config)) func() {
		if seen != started {
			t.Error("the follow does not start from the config the theme was made with")
		}
		deliver = fn
		return func() { stopped = true }
	}, func(fn func()) { onLoop = append(onLoop, fn) })
	next := config.Defaults()
	next.Styling.Palette.Primary, _ = config.ParseHexColor("#ff8800")
	deliver(next)
	if len(onLoop) != 1 {
		t.Fatalf("a config change queued %d functions on the loop, want 1", len(onLoop))
	}
	if got := testbuild.Mallocs(onLoop[0]); testbuild.AllocBudgetsHold && got > applyBudget {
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
