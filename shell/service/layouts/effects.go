package layouts

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// LysWM is the lys-wm WM asks, following the windows it opens.
type LysWM struct{ *wmclient.Client }

// WatchOpened implements Placer.
func (l LysWM) WatchOpened(ctx context.Context) (Opened, error) {
	return lyswm.WatchOpened(ctx, l.Client)
}

// ErrNoDesktopEntry is an app id no installed desktop entry has.
var ErrNoDesktopEntry = errors.New("no installed desktop entry")

// DesktopLauncher launches an app by the desktop entry its app id names,
// looked up in Dirs with its names read for Locales, as the launcher
// starts an app with Context.
type DesktopLauncher struct {
	Dirs    []string
	Locales []string
	Context desktopentry.LaunchContext
}

// Launch implements Launcher.
func (d DesktopLauncher) Launch(appID string) error {
	apps := desktopentry.FindApps(d.Dirs, desktopentry.FileIDsOf(appID), d.Locales)
	if len(apps) == 0 {
		return fmt.Errorf("%w for %s", ErrNoDesktopEntry, appID)
	}
	return apps[0].Launch(d.Context)
}
