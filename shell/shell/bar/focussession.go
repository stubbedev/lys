package bar

import (
	"log"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"

	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/focus"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// appWindows is the application's own foreign-toplevel list as Focus
// hides windows on it.
type appWindows struct{ app *app.Application }

func (w appWindows) List() []focus.Window {
	listed := w.app.Toplevels()
	out := make([]focus.Window, len(listed))
	for i, t := range listed {
		out[i] = t
	}
	return out
}

func (w appWindows) OnChanged(fn func()) func() { return w.app.OnToplevelsChanged(fn) }

// newFocus runs the Focus sessions for the shell's lifetime: do not
// disturb through notifs, windows hidden on application's window list,
// the session kept in the state directory env names (none past the
// shell's lifetime without one). Nil without a notification service to
// hold do not disturb through.
func newFocus(application *app.Application, notifs *notifications.Service, clock timeclock.Clock, env xdg.Env) *focus.Service {
	if notifs == nil {
		return nil
	}
	d := focus.Deps{Clock: clock, DND: notifs, Blocker: focus.NewHider(appWindows{app: application}, application.Invoke)}
	if dir, ok := env.StateDir(identity.Name); ok {
		d.Store = focus.NewFileStore(filepath.Join(dir, focus.SessionFileName))
	} else {
		log.Print("focus: no state directory: a session ends with the shell")
	}
	return focus.New(d)
}
