package bar

import (
	"log"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/layouts"
)

// launcherLayouts is where the launcher's Save Layout keeps lys-wm's
// layout, and the clock Restore Layout waits for the apps it launches
// on.
type launcherLayouts struct {
	path  string
	clock timeclock.Clock
}

// newLauncherLayouts keeps the layout in the state directory env names;
// nil on any compositor but lys-wm, and without a state directory,
// which is logged.
func newLauncherLayouts(k compositor.Kind, env xdg.Env, clock timeclock.Clock) *launcherLayouts {
	if k != compositor.LysWM {
		return nil
	}
	path, err := layouts.StatePath(env)
	if err != nil {
		log.Printf("launcher: %v: Save Layout is unavailable", err)
		return nil
	}
	return &launcherLayouts{path: path, clock: clock}
}

// keeper is the layouts service over the running lys-wm, launching the
// apps a restore misses with launch.
func (l *launcherLayouts) keeper(wm *wmclient.Client, launch layouts.DesktopLauncher) search.LayoutKeeper {
	return layouts.New(layouts.LysWM{Client: wm}, layouts.NewFileStore(l.path), launch, l.clock, layouts.DefaultWait)
}
