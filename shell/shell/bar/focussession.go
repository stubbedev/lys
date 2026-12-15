package bar

import (
	"log"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"

	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/focus"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/shellipc"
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

// focusIPC is the Focus sessions as Shell1 answers for them, timed by
// now.
type focusIPC struct {
	sessions *focus.Service
	now      func() time.Time
}

// shellFocus is sessions for Shell1, nil while the shell runs none.
func shellFocus(sessions *focus.Service, now func() time.Time) shellipc.FocusSessions {
	if sessions == nil {
		return nil
	}
	return focusIPC{sessions: sessions, now: now}
}

func (f focusIPC) End() bool { return f.sessions.End() }

func (f focusIPC) Status() (shellipc.FocusStatus, bool) {
	sess, running := f.sessions.Current()
	if !running {
		return shellipc.FocusStatus{}, false
	}
	return shellipc.FocusStatus{Profile: sess.Profile.Name, Ends: sess.Ends, MinutesLeft: sess.MinutesLeft(f.now())}, true
}
