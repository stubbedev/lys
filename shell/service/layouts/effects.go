package layouts

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/lib/wmipc"
)

// LysWM is the running lys-wm, over its IPC socket.
type LysWM struct{}

// Outputs implements Recorder and Placer.
func (LysWM) Outputs() ([]wmipc.Output, error) { return lyswm.Outputs() }

// Windows implements Recorder and Placer.
func (LysWM) Windows() ([]wmipc.Window, error) { return lyswm.Windows() }

// WorkspaceLayouts implements Recorder.
func (LysWM) WorkspaceLayouts() ([]wmipc.WorkspaceLayout, error) { return lyswm.WorkspaceLayouts() }

// SetWorkspaceLayout implements Placer.
func (LysWM) SetWorkspaceLayout(l wmipc.WorkspaceLayout) error { return lyswm.SetWorkspaceLayout(l) }

// WatchOpened implements Placer.
func (LysWM) WatchOpened() (Opened, error) { return lyswm.WatchOpened() }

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
